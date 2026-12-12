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
	"path/filepath"
	"regexp"
	"strings"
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
			"jid" INTEGER,
			"guid" TEXT UNIQUE,
			"label" TEXT NOT NULL,
			"fuzzerid" TEXT,
			"bugid" TEXT,
			"mod" TEXT,
			"func" TEXT,
			"desc" TEXT,
			"imp" TEXT,
			"args" TEXT,
			"verified" INTEGER,
			FOREIGN KEY (jid) REFERENCES jobs(id)
		);`
)

const crashPageSize = 50

type Crash struct {
	structable.Recorder `json:"-"`
	ID                  int    `stbl:"id, PRIMARY_KEY, AUTO_INCREMENT"`
	JobID               int    `json:"jid" stbl:"jid"`
	GUID                xid.ID `json:"guid" stbl:"guid"`
	JobGUID             xid.ID `json:"jguid"`
	Label               string `json:"label" form:"label" stbl:"label"`
	FuzzerID            string `json:"fuzzerid" form:"fuzzerid" stbl:"fuzzerid"`
	BugID               string `json:"bugid" form:"bugid" stbl:"bugid"`
	Module              string `json:"mod" form:"mod" stbl:"mod"`
	Function            string `json:"func" form:"func" stbl:"func"`
	Description         string `json:"desc" form:"desc" stbl:"desc"`
	Impact              string `json:"imp" form:"imp" stbl:"imp"`
	Args                string `json:"args" form:"args" stbl:"args"`
	Verified            bool   `stbl:"verified" form:"verified"`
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

func (c *Crash) LoadByJobIDArgs() error {
	return c.Recorder.LoadWhere("jid = ? and args = ?", c.JobID, c.Args)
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

func loadCrashes(page uint64) ([]*Crash, error) {
	c := &Crash{}
	sc := structable.New(db, DB_FLAVOR).Bind(TB_NAME_CRASHES, c)

	fn := func(d structable.Describer, q sq.SelectBuilder) (sq.SelectBuilder, error) {
		return q.OrderBy("id DESC").Limit(crashPageSize).Offset(page * crashPageSize), nil
	}

	items, err := listWhere(sc, fn)
	if err != nil {
		return []*Crash{}, err
	}

	// Because we get back a []Recorder, we need to get the original data
	// back out. We have to manually convert it back to its real type.
	crashes := make([]*Crash, len(items))
	for i, item := range items {
		crashes[i] = item.Interface().(*Crash)
	}

	return crashes, err
}

func viewCrashes(c *gin.Context) {
	title := "Crashes"

	page, pages, err := listPage(TB_NAME_CRASHES, crashPageSize, c.Query("p"))
	var crashes []*Crash
	if err == nil {
		crashes, err = loadCrashes(uint64(page - 1))
	}
	if err != nil {
		otherError(c, map[string]string{
			"title":    title,
			"alert":    err.Error(),
			"template": "crashes_view",
		})
		return
	}

	jobs := make(map[int]*Job)
	for _, crash := range crashes {
		if _, loaded := jobs[crash.JobID]; !loaded {
			jobs[crash.JobID] = crash.displayJob()
		}
	}
	renderPage(c, http.StatusOK, "crashes_view", gin.H{
		"title":    title,
		"crashes":  crashes,
		"jobsByID": jobs,
		"page":     page,
		"pages":    pages,
		"pageSize": crashPageSize,
		"path":     c.Request.URL.Path,
	})
}

func deleteCrashes(c *gin.Context) {
	b := sq.Delete("").From(TB_NAME_CRASHES).RunWith(db)

	_, err := b.Exec()
	if err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	b = sq.Delete("sqlite_sequence").Where(sq.Eq{"name": TB_NAME_CRASHES}).RunWith(db)

	_, err = b.Exec()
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
	verificationTimeout   = 30 * time.Minute
)

func (j *Job) requestCrashData(ctx context.Context, path string, body io.Reader, timeout time.Duration) ([]byte, error) {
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
	return io.ReadAll(resp.Body)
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

func (j *Job) recordCrashes(samples []Crash) ([]Crash, error) {
	// Manual and scheduled collections can finish together. Serialize the lookup and insert per job.
	unlock := lockJob(j.GUID.String())
	defer unlock()
	if err := j.LoadByGUID(); err != nil {
		return nil, err
	}

	var added []Crash
	for _, sample := range samples {
		c := newCrash()
		c.JobID = j.ID
		c.FuzzerID = sample.FuzzerID
		if j.Input == "-" {
			// A resumed job may have moved an existing crash into a backup directory.
			re := regexp.MustCompile(regexp.QuoteMeta(c.FuzzerID) + `\\crashes_\d{14}\\`)
			if re.MatchString(sample.Args) && !hasRecentCrash(samples, c.FuzzerID) {
				c.Args = re.ReplaceAllLiteralString(sample.Args, c.FuzzerID+`\crashes\`)
				err := c.LoadByJobIDArgs()
				if err == nil {
					c.Args = sample.Args
					if err := c.Update(); err != nil {
						return added, err
					}
					continue
				}
				if !errors.Is(err, sql.ErrNoRows) {
					return added, err
				}
			}
		}
		c.Args = sample.Args
		if err := c.LoadByJobIDArgs(); err == nil {
			continue
		} else if !errors.Is(err, sql.ErrNoRows) {
			return added, err
		}
		if err := c.Insert(); err != nil {
			return added, err
		}
		added = append(added, *c)
	}
	return added, nil
}

func hasRecentCrash(samples []Crash, fuzzerID string) bool {
	for _, sample := range samples {
		if sample.FuzzerID == fuzzerID && strings.Contains(sample.Args, `\crashes\`) {
			return true
		}
	}
	return false
}

func (crash *Crash) requestAgent(ctx context.Context, action string, timeout time.Duration) ([]byte, error) {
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
	return j.requestCrashData(ctx, path, bytes.NewReader(body), timeout)
}

func verifyCrash(c *gin.Context) {
	crash := newCrash()
	crash.GUID, _ = xid.FromString(c.Param("guid"))
	if err := crash.LoadByGUID(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	body, err := crash.requestAgent(c.Request.Context(), "verify", verificationTimeout)
	if err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	var result struct {
		Crash
		Error string `json:"error"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		otherError(c, map[string]string{"alert": "The agent returned an invalid verification result."})
		return
	}
	if result.Error != "" {
		otherError(c, map[string]string{"alert": result.Error})
		return
	}
	if strings.TrimSpace(result.BugID) == "" {
		otherError(c, map[string]string{"alert": "The agent did not confirm a crash."})
		return
	}

	crash.BugID = result.BugID
	crash.Module = result.Module
	crash.Function = result.Function
	crash.Description = result.Description
	crash.Impact = result.Impact
	crash.Verified = true
	if err := crash.Update(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"alert":   fmt.Sprintf("A(n) %s bug was detected in %s at %s!", crash.BugID, crash.Module, crash.Function),
		"context": "success",
	})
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
		job := crash.displayJob()
		var agent *Agent
		if job != nil {
			agent = job.displayAgent()
		}
		renderPage(c, http.StatusOK, "crash_edit", gin.H{
			"title": title,
			"crash": crash,
			"job":   job,
			"agent": agent,
			"path":  c.Request.URL.Path,
		})
	case http.MethodPost:
		if err := crash.LoadByGUID(); err != nil {
			otherError(c, map[string]string{"alert": err.Error()})
			return
		}
		if err := c.ShouldBind(&crash); err != nil {
			otherError(c, map[string]string{
				"title":    title,
				"alert":    err.Error(),
				"template": "job_edit",
			})
			return
		}
		if err := crash.Update(); err != nil {
			otherError(c, map[string]string{
				"title":    title,
				"alert":    err.Error(),
				"template": "crash_edit",
			})
			return
		}
		c.Redirect(http.StatusFound, "/crashes/view")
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

	c.Header("Content-Transfer-Encoding", "binary")
	c.Header("Content-Disposition", "attachment; filename="+filepath.Base(strings.Replace(crash.Args, "\\", "/", -1)))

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
	client := &http.Client{Timeout: 30 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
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
	filename := filepath.Base(strings.ReplaceAll(crash.Args, "\\", "/")) + ".html"
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	c.DataFromReader(http.StatusOK, resp.ContentLength, "text/html; charset=utf-8", resp.Body, nil)
}
