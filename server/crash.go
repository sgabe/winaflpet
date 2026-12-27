package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
	"github.com/sgabe/structable"
)

const (
	TB_NAME_CRASHES   = "crashes"
	TB_SCHEMA_CRASHES = `
		CREATE TABLE crashes (
			"id" INTEGER PRIMARY KEY AUTOINCREMENT,
			"jid" INTEGER NOT NULL,
			"guid" TEXT UNIQUE,
			"label" TEXT NOT NULL,
			"fuzzerid" TEXT NOT NULL DEFAULT '',
			"bugid" TEXT NOT NULL DEFAULT '',
			"mod" TEXT NOT NULL DEFAULT '',
			"func" TEXT NOT NULL DEFAULT '',
			"desc" TEXT NOT NULL DEFAULT '',
			"imp" TEXT NOT NULL DEFAULT '',
			"args" TEXT NOT NULL DEFAULT '',
			"verified" INTEGER NOT NULL DEFAULT 0,
            "sha256" TEXT NOT NULL,
			FOREIGN KEY (jid) REFERENCES jobs(id)
		);`
)

const crashPageSize = 50

type Crash struct {
	structable.Recorder `json:"-"`
	ID                  int        `stbl:"id, PRIMARY_KEY, AUTO_INCREMENT"`
	JobID               int        `json:"jid" stbl:"jid"`
	GUID                xid.ID     `json:"guid" stbl:"guid"`
	JobGUID             xid.ID     `json:"jguid"`
	Label               string     `json:"label" form:"label" stbl:"label"`
	FuzzerID            string     `json:"fuzzerid" form:"fuzzerid" stbl:"fuzzerid"`
	BugID               string     `json:"bugid" form:"bugid" stbl:"bugid"`
	Module              string     `json:"mod" form:"mod" stbl:"mod"`
	Function            string     `json:"func" form:"func" stbl:"func"`
	Description         string     `json:"desc" form:"desc" stbl:"desc"`
	Impact              string     `json:"imp" form:"imp" stbl:"imp"`
	Args                string     `json:"args" form:"args" stbl:"args"`
	SHA256              string     `json:"sha256" stbl:"sha256"`
	Size                *int64     `json:"size_bytes"`
	SourceID            string     `json:"source_id"`
	SourcePath          string     `json:"source_path"`
	ObservedAt          *time.Time `json:"observed_at"`
	OperationID         string     `json:"operation_id"`
	Verified            bool       `stbl:"verified" form:"verified"`
}

func newCrash() *Crash {
	c := new(Crash)
	c.GUID = xid.New()
	c.Recorder = structable.New(db, DB_FLAVOR).Bind(TB_NAME_CRASHES, c)
	return c
}

func (c *Crash) LoadByGUID() error {
	return c.Recorder.LoadWhere("guid = ?", c.GUID)
}

func (c *Crash) GetJob() (*Job, error) {
	j := newJob()
	j.ID = c.JobID
	if err := j.Load(); err != nil {
		return j, err
	}
	return j, nil
}

func (c *Crash) displayJob() *Job {
	j, err := c.GetJob()
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("Load job %d for crash %d: %v", c.JobID, c.ID, err)
		}
		return nil
	}
	return j
}

func (c *Crash) GetRisk() string {
	risk := "none"

	re := regexp.MustCompile(`\w{2,3}(R|W|E)\W?`)
	matches := re.FindStringSubmatch(c.BugID)
	if matches == nil {
		return risk
	}

	switch matches[1] {
	case "R":
		risk = "low"
	case "W":
		risk = "medium"
	case "E":
		risk = "high"
	}

	return risk
}

func deleteCrashes(c *gin.Context) {
	b := sq.Delete("").From(TB_NAME_CRASHES).RunWith(db)

	_, err := b.Exec()
	if err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"alert":   "All crash records have been successfully deleted!",
		"context": "success",
	})
}

const (
	collectionTimeout     = time.Minute
	sampleDownloadTimeout = 5 * time.Minute
	verificationTimeout   = 31 * time.Minute
)

func (j *Job) requestCrashData(ctx context.Context, path string, body io.Reader, timeout time.Duration) ([]byte, error) {
	return j.requestCrashDataLimit(ctx, path, body, timeout, maxGroupBytes)
}
func (j *Job) requestCrashDataLimit(ctx context.Context, path string, body io.Reader, timeout time.Duration, limit int64) ([]byte, error) {
	a, err := j.GetAgent()
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("The job’s agent is no longer available.")
	}
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("http://%s:%d%s", a.Host, a.Port, path), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Auth-Key", a.Key)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("Could not reach the agent: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var failure APIResponse
		_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&failure)
		if failure.Err == "" {
			failure.Err = http.StatusText(resp.StatusCode)
		}
		return nil, &agentHTTPError{Code: resp.StatusCode, Message: failure.Err}
	}
	if resp.ContentLength > limit {
		return nil, errors.New("Agent response exceeds allowed byte limit")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("Agent response exceeds 256 MiB limit")
	}
	return data, nil
}

func (j *Job) collectCrashes(ctx context.Context) ([]Crash, error) {
	body, err := j.requestCrashData(ctx, fmt.Sprintf("/job/%s/collect", j.GUID), nil, collectionTimeout)
	if err != nil {
		return nil, err
	}
	var crashes []Crash
	if err := json.Unmarshal(body, &crashes); err != nil {
		return nil, errors.New("The agent returned an invalid crash list.")
	}
	for _, crash := range crashes {
		if crash.Args == "" || crash.FuzzerID == "" {
			return nil, errors.New("The agent returned an incomplete crash record.")
		}
	}
	return j.recordCrashes(crashes)
}

func (crash *Crash) requestAgent(ctx context.Context, action string, timeout time.Duration) ([]byte, error) {
	return crash.requestAgentLimit(ctx, action, timeout, maxGroupBytes)
}
func (crash *Crash) requestAgentLimit(ctx context.Context, action string, timeout time.Duration, limit int64) ([]byte, error) {
	if !validDigest(crash.SHA256) {
		return nil, errors.New("invalid sample SHA-256")
	}
	j, err := crash.GetJob()
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("The job for this crash no longer exists.")
	}
	if err != nil {
		return nil, err
	}
	crash.JobGUID = j.GUID
	body, err := json.Marshal(crash)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/crash/%s/%s", crash.GUID, action)
	return j.requestCrashDataLimit(ctx, path, bytes.NewReader(body), timeout, limit)
}

func verifyCrash(c *gin.Context) {
	crash := newCrash()
	crash.GUID, _ = xid.FromString(c.Param("guid"))
	if err := crash.LoadByGUID(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	if err := enqueueTask("verify", crash.JobID, crash.ID, true); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"alert": "Verification queued", "context": "info"})
}

func deleteCrash(c *gin.Context) {
	crash := newCrash()
	crash.GUID, _ = xid.FromString(c.Param("guid"))
	if err := crash.LoadByGUID(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	if err := crash.Delete(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"alert":   "Crash successfully deleted!",
		"context": "success",
	})
}

func editCrash(c *gin.Context) {
	title := "Edit crash"

	crash := newCrash()
	crash.GUID, _ = xid.FromString(c.Param("guid"))

	switch c.Request.Method {
	case http.MethodGet:
		if err := crash.LoadByGUID(); err != nil {
			otherError(c, map[string]string{
				"alert":    err.Error(),
				"template": "crash_edit",
			})
			return
		}
		verification, err := loadVerificationStatus(crash)
		if err != nil {
			otherError(c, map[string]string{"alert": err.Error(), "template": "crash_edit"})
			return
		}
		job := crash.displayJob()
		var agent *Agent
		if job != nil {
			agent = job.displayAgent()
		}
		renderPage(c, http.StatusOK, "crash_edit", gin.H{
			"title":     title,
			"crash":     crash,
			"job":       job,
			"agent":     agent,
			"path":      c.Request.URL.Path,
			"returnURL": safeReturn(c.Query("return")), "history": crashHistory(crash), "verification": verification,
		})
	case http.MethodPost:
		if err := crash.LoadByGUID(); err != nil {
			otherError(c, map[string]string{"alert": err.Error()})
			return
		}
		var edit struct {
			Label       string `form:"label"`
			FuzzerID    string `form:"fuzzerid"`
			BugID       string `form:"bugid"`
			Module      string `form:"mod"`
			Function    string `form:"func"`
			Description string `form:"desc"`
			Args        string `form:"args"`
		}
		if err := c.ShouldBind(&edit); err != nil {
			otherError(c, map[string]string{
				"title":    title,
				"alert":    err.Error(),
				"template": "job_edit",
			})
			return
		}
		crash.Label, crash.FuzzerID, crash.BugID, crash.Module, crash.Function, crash.Description = edit.Label, edit.FuzzerID, edit.BugID, edit.Module, edit.Function, edit.Description
		if err := crash.Update(); err != nil {
			otherError(c, map[string]string{
				"title":    title,
				"alert":    err.Error(),
				"template": "crash_edit",
			})
			return
		}
		c.Redirect(http.StatusFound, safeReturn(c.PostForm("return")))
	default:
		c.JSON(http.StatusInternalServerError, gin.H{})
	}
}

func downloadCrash(c *gin.Context) {
	crash := newCrash()
	crash.GUID, _ = xid.FromString(c.Param("guid"))
	if err := crash.LoadByGUID(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	bodyBytes, err := crash.requestAgent(c.Request.Context(), "download", sampleDownloadTimeout)
	if err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	if digest(bodyBytes) != crash.SHA256 {
		otherError(c, map[string]string{"alert": "Sample digest mismatch"})
		return
	}
	c.Header("Content-Transfer-Encoding", "binary")
	c.Header("Content-Disposition", "attachment; filename="+crash.SHA256)

	c.Data(http.StatusOK, "application/octet-stream", bodyBytes)
}

func reportCrash(c *gin.Context) {
	crash := newCrash()
	guid, err := xid.FromString(c.Param("guid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid crash ID"})
		return
	}
	crash.GUID = guid
	if err = crash.LoadByGUID(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	j := newJob()
	j.ID = crash.JobID
	if err = j.Load(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	a, err := j.GetAgent()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	crash.JobGUID = j.GUID
	payload, err := json.Marshal(crash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, fmt.Sprintf("http://%s:%d/crash/%s/report", a.Host, a.Port, crash.GUID), bytes.NewReader(payload))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	req.Header.Set("X-Auth-Key", a.Key)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 31 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&failure)
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("Report generation failed (HTTP %d): %s", resp.StatusCode, failure.Error)})
		return
	}
	filename := crash.SHA256 + ".html"
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.DataFromReader(http.StatusOK, resp.ContentLength, "text/html; charset=utf-8", resp.Body, nil)
}

func verificationStatus(c *gin.Context) {
	guid, err := xid.FromString(c.Param("guid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid crash ID"})
		return
	}
	crash := newCrash()
	crash.GUID = guid
	if err = crash.LoadByGUID(); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, sql.ErrNoRows) {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	status, err := loadVerificationStatus(crash)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"state": status.State, "error": status.Error})
}
