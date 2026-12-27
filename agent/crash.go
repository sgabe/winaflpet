//go:build windows
// +build windows

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
	"golang.org/x/sys/windows"
)

const BUGID_BUG_NOT_DETECTED = "The application terminated without a bug being detected"

type Crash struct {
	SHA256      string     `json:"sha256"`
	SizeBytes   *int64     `json:"size_bytes"`
	SourceID    string     `json:"source_id"`
	SourcePath  string     `json:"source_path"`
	ObservedAt  *time.Time `json:"observed_at"`
	OperationID string     `json:"operation_id"`
	JobGUID     xid.ID     `json:"jguid"`
	FuzzerID    string     `json:"fuzzerid"`
	BugID       string     `json:"bugid"`
	Module      string     `json:"mod"`
	Function    string     `json:"func"`
	Description string     `json:"desc"`
	Impact      string     `json:"imp"`
	Args        string     `json:"args"`
}

func newCrash(jobGUID xid.ID, fuzzerID string, function string, args string) Crash {
	c := new(Crash)
	c.JobGUID = jobGUID
	c.FuzzerID = fuzzerID
	c.Function = function
	c.Args = args
	return *c
}

func (c Crash) validateRequest(verification bool) error {
	if !validDigest(c.SHA256) {
		return errors.New("invalid SHA-256")
	}
	if c.JobGUID == (xid.ID{}) {
		return errors.New("missing job GUID")
	}
	if verification && strings.TrimSpace(c.OperationID) == "" {
		return errors.New("missing verification operation ID")
	}
	return nil
}

func (c Crash) verifyContext(ctx context.Context, reportDir string) (Crash, error) {
	if err := c.validateRequest(reportDir == ""); err != nil {
		return c, err
	}
	job, _, err := project.GetJob(c.JobGUID.String())
	if err != nil {
		return c, err
	}
	return analyses.run(ctx, job, c, reportDir, executeAnalysis)
}

func executeAnalysis(ctx context.Context, c Crash, reportDir string) (result Crash, resultErr error) {
	c.BugID, c.Module, c.Description, c.Impact = "", "", "", ""
	GUID := c.JobGUID.String()

	job, _, err := project.GetJob(GUID)
	if err != nil {
		logger.Error(err)
		return c, err
	}

	python, err := exec.LookPath(path.Join(job.PyDir, "python.exe"))
	if err != nil {
		logger.Error(err)
		return c, err
	}

	bugid, err := exec.LookPath(path.Join(job.BugIdDir, "BugId.cmd"))
	if err != nil {
		logger.Error(err)
		return c, err
	}

	targetCmd, targetArgs := splitCmdLine(job.TargetApp)

	dir := filepath.Dir(targetCmd)
	base := filepath.Base(targetCmd)
	ext := filepath.Ext(base)
	name := base[:len(base)-len(ext)]

	phPath := filepath.Join(dir, name+".ph"+ext)
	if err := copyFile(targetCmd, phPath); err == nil {
		targetCmd = phPath
	} else if _, err := os.Stat(phPath); err == nil {
		targetCmd = phPath
	}

	reportOptions := " --bGenerateReportHTML=false"
	if reportDir != "" {
		reportOptions = " --bGenerateReportHTML=true --reports=" + windows.EscapeArg(reportDir)
	}
	args := fmt.Sprintf("-q"+
		" --collateral=1"+
		" --bShowLicenseAndDonationInfo=false"+
		"%s"+
		" --cBugId.bEnsurePageHeap=false"+
		" --isa=%s"+
		" %s --"+
		" %s"+
		" -f %s", // Sample delivery via file.
		reportOptions, job.TargetArch, targetCmd, targetArgs, c.Args)
	cmd := exec.Command(bugid, args)
	cmd.Dir = job.BugIdDir
	cmd.Env = append(
		os.Environ(),
		fmt.Sprintf("PYTHON=%s", python),
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
	cmd.SysProcAttr.CmdLine = strings.Join(cmd.Args, ` `)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return c, err
	}
	proc, err := launchProcess(cmd)
	if err != nil {
		return c, err
	}
	completed := false
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = proc.Stop()
		case <-done:
		}
	}()
	defer close(done)
	defer func() {
		if reportDir == "" || resultErr != nil {
			_ = proc.Stop()
		}
		waitErr := proc.Wait()
		var cleanup *cleanupError
		if errors.As(waitErr, &cleanup) {
			resultErr = errors.Join(resultErr, waitErr)
		}
		if ctx.Err() != nil && !completed {
			resultErr = ctx.Err()
		}
	}()

	detected := false
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	for scanner.Scan() {
		s := scanner.Text()
		if strings.Contains(s, BUGID_BUG_NOT_DETECTED) {
			completed = true
			return c, errors.New("no bug detected")
		}
		if m := regexp.MustCompile(`Id @ Location: +(.*) @ (.*)`).FindStringSubmatch(s); len(m) > 0 {
			c.BugID = m[1]
			re := regexp.MustCompile(`[!+]`)
			parts := re.Split(m[2], -1)
			if len(parts) > 1 {
				c.Module = parts[1]
			}
			if len(parts) > 2 {
				c.Function = parts[2]
			}
		}
		if m := regexp.MustCompile(`Description: +(.*)`).FindStringSubmatch(s); len(m) > 0 {
			c.Description = m[1]
		}
		if m := regexp.MustCompile(`Security impact: +(.*)`).FindStringSubmatch(s); len(m) > 0 {
			c.Impact = m[1]
			detected = true
			completed = reportDir == ""
			if reportDir == "" {
				_ = proc.Stop()
				return c, nil
			}
		}
	}

	if reportDir != "" {
		if err := scanner.Err(); err != nil {
			_ = proc.Stop()
			return c, err
		}
		// Drain stdout before waiting: the HTML is saved after the bug summary.
	}
	if ctx.Err() != nil {
		return c, ctx.Err()
	}
	if scanner.Err() != nil {
		return c, scanner.Err()
	}
	if detected {
		return c, nil
	}
	return c, errors.New("BugId ended without a completed analysis")
}

func verifyCrash(c *gin.Context) {
	var crash Crash
	if err := c.ShouldBindJSON(&crash); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	if err := crash.validateRequest(true); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	crash, err := crash.verifyContext(c.Request.Context(), "")
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errAnalysisBusy) {
			status = http.StatusConflict
		} else if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			status = http.StatusRequestTimeout
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, crash)
}

func downloadCrash(c *gin.Context) {
	var crash Crash
	if err := c.ShouldBindJSON(&crash); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": err.Error(),
		})
		return
	}

	if err := crash.validateRequest(false); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctx := c.Request.Context()
	filePath, err := crash.resolvePathContext(ctx)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	file, err := os.Open(filePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = errors.New("crash is not a regular file")
	}
	if err == nil {
		hash := sha256.New()
		_, err = io.Copy(hash, contextReader{ctx: ctx, reader: file})
		if err == nil && hex.EncodeToString(hash.Sum(nil)) != crash.SHA256 {
			err = errors.New("managed crash digest mismatch")
		}
		if err == nil {
			_, err = file.Seek(0, io.SeekStart)
		}
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Content-Disposition", "attachment; filename="+filepath.Base(filePath))
	c.DataFromReader(http.StatusOK, info.Size(), "application/octet-stream", file, nil)

}

func reportCrash(c *gin.Context) {
	var crash Crash
	if err := c.ShouldBindJSON(&crash); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := crash.validateRequest(false); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	directory, err := os.MkdirTemp("", "winaflpet-report-")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	defer os.RemoveAll(directory)
	if _, err = crash.verifyContext(c.Request.Context(), directory); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.EqualFold(filepath.Ext(entry.Name()), ".html") {
			c.Header("Content-Type", "text/html; charset=utf-8")
			c.FileAttachment(filepath.Join(directory, entry.Name()), crash.SHA256+".html")
			return
		}
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": "BugId did not generate an HTML report."})
}
