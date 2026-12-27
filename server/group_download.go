package main

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
	"os"
	"strings"
)

const maxGroupEntries = 1000
const maxGroupBytes int64 = 256 << 20

func groupDownload(c *gin.Context) {
	x := newCrash()
	x.GUID, _ = xid.FromString(c.Param("guid"))
	if err := x.LoadByGUID(); err != nil {
		c.AbortWithStatus(404)
		return
	}
	cards, _, _, err := catalog(CatalogQuery{})
	if err != nil {
		c.AbortWithStatus(500)
		return
	}
	var group *CatalogCard
	for i := range cards {
		v := &cards[i]
		if v.Group && v.Representative.JobID == x.JobID && strings.TrimSpace(v.Representative.BugID) == strings.TrimSpace(x.BugID) {
			group = v
			break
		}
	}
	if group == nil {
		c.JSON(409, gin.H{"error": "Crash has no verified group"})
		return
	}
	all, err := allCrashes()
	if err != nil {
		c.AbortWithStatus(500)
		return
	}
	unique := map[string]*Crash{}
	candidateBugs := map[string]string{}
	conflicts := map[string]bool{}
	for _, a := range all {
		if a.JobID == x.JobID && a.Verified {
			bug := strings.TrimSpace(a.BugID)
			if previous, ok := candidateBugs[a.SHA256]; ok && previous != bug {
				conflicts[a.SHA256] = true
			}
			candidateBugs[a.SHA256] = bug
		}
	}
	for _, a := range all {
		if a.JobID == x.JobID && !conflicts[a.SHA256] && candidateBugs[a.SHA256] == strings.TrimSpace(x.BugID) {
			unique[a.SHA256] = a
		}
	}

	if unique[x.SHA256] == nil {
		c.JSON(409, gin.H{"error": "Selected sample is no longer in this group"})
		return
	}
	file, err := buildGroupArchive(c.Request.Context(), unique, maxGroupEntries, maxGroupBytes, "")
	if err != nil {
		status := 502
		if errors.Is(err, errArchiveLimit) {
			status = 413
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		c.AbortWithStatus(500)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="crashes.zip"`)
	c.DataFromReader(200, stat.Size(), "application/zip", file, nil)
}

var errArchiveLimit = errors.New("group archive exceeds allowed limits")

func buildGroupArchive(ctx context.Context, samples map[string]*Crash, entryLimit int, byteLimit int64, tempDirectory string) (*os.File, error) {
	if len(samples) > entryLimit {
		return nil, errArchiveLimit
	}
	file, err := os.CreateTemp(tempDirectory, "winaflpet-group-*.zip")
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			file.Close()
			os.Remove(file.Name())
		}
	}()
	archive := zip.NewWriter(file)
	defer archive.Close()
	var total int64
	for hash, sample := range samples {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		body, readErr := sample.requestAgentLimit(ctx, "download", sampleDownloadTimeout, byteLimit-total)
		if readErr != nil {
			return nil, readErr
		}
		if digest(body) != hash {
			return nil, fmt.Errorf("sample %s digest mismatch", hash)
		}
		total += int64(len(body))
		if total > byteLimit {
			return nil, errArchiveLimit
		}
		entry, writeErr := archive.Create(hash)
		if writeErr != nil {
			return nil, writeErr
		}
		if _, writeErr = entry.Write(body); writeErr != nil {
			return nil, writeErr
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = archive.Close(); err != nil {
		return nil, err
	}
	if _, err = file.Seek(0, 0); err != nil {
		return nil, err
	}
	success = true
	return file, nil
}
