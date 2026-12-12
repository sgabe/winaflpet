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
	"mime/multipart"
	"net/http"
	"net/mail"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Masterminds/squirrel"
	jwt "github.com/appleboy/gin-jwt/v2"
	"github.com/gin-gonic/gin"
	"github.com/parnurzeal/gorequest"
	"github.com/rs/xid"
	"github.com/sgabe/structable"
)

const (
	TB_NAME_JOBS   = "jobs"
	TB_SCHEMA_JOBS = `CREATE TABLE jobs (
		"id" INTEGER PRIMARY KEY AUTOINCREMENT,
		"aid" INTEGER,
		"guid" TEXT NOT NULL UNIQUE,
		"name" TEXT,
		"desc" TEXT,
		"banner" TEXT NOT NULL,
		"cores" INTEGER NOT NULL,
		"input" TEXT NOT NULL,
		"output" TEXT NOT NULL,
		"timeout" INTEGER NOT NULL,
		"inst_mode" TEXT NOT NULL,
		"deliv_mode" TEXT,
		"cov_type" TEXT NOT NULL,
		"cov_module" TEXT NOT NULL,
		"fuzz_iter" INTEGER NOT NULL,
		"target_module" TEXT NOT NULL,
		"target_method" TEXT,
		"target_offset" TEXT,
		"target_nargs" INTEGER,
		"target_app" TEXT NOT NULL,
		"target_arch" TEXT NOT NULL,
		"afl_dir" TEXT NOT NULL,
		"drio_dir" TEXT NOT NULL,
		"py_dir" TEXT NOT NULL,
		"bugid_dir" TEXT NOT NULL,
		"extras_dir" TEXT,
		"attach_lib" TEXT,
		"custom_lib" TEXT,
		"post_lib" TEXT,
		"post_lib_args" TEXT,
		"memory_limit" TEXT,
		"persist_cache" INTEGER,
		"dirty_mode" INTEGER,
		"dumb_mode" INTEGER,
		"crash_mode" INTEGER,
		"bug_bucket" INTEGER,
		"expert_mode" INTEGER,
		"variable_mode" INTEGER,
		"sequential_mode" INTEGER,
		"skip_crashes" INTEGER,
		"autoresume" INTEGER,
		"shuffle_queue" INTEGER,
		"no_affinity" INTEGER,
		"status" INTEGER,
		FOREIGN KEY (aid) REFERENCES agents(id)
	  );`
)

type Job struct {
	structable.Recorder `json:"-"`

	ID             int    `stbl:"id, PRIMARY_KEY, AUTO_INCREMENT"`
	AgentID        int    `json:"aid" form:"aid" stbl:"aid"`
	GUID           xid.ID `json:"guid" stbl:"guid"`
	Name           string `json:"name" form:"name" stbl:"name"`
	Desc           string `json:"desc" form:"desc" stbl:"desc"`
	Banner         string `json:"banner" form:"banner" stbl:"banner"`
	Cores          int    `json:"cores" form:"cores" stbl:"cores"`
	Input          string `json:"input" form:"input" stbl:"input"`
	Output         string `json:"output" form:"output" stbl:"output"`
	Timeout        int    `json:"timeout" form:"timeout" stbl:"timeout"`
	InstMode       string `json:"inst_mode" form:"inst_mode" stbl:"inst_mode"`
	DelivMode      string `json:"deliv_mode" form:"deliv_mode" stbl:"deliv_mode"`
	CoverageType   string `json:"cov_type" form:"cov_type" stbl:"cov_type"`
	CoverageModule string `json:"cov_module" form:"cov_module" stbl:"cov_module"`
	FuzzIter       int    `json:"fuzz_iter" form:"fuzz_iter" stbl:"fuzz_iter"`
	TargetModule   string `json:"target_module" form:"target_module" stbl:"target_module"`
	TargetMethod   string `json:"target_method" form:"target_method" stbl:"target_method"`
	TargetOffset   string `json:"target_offset" form:"target_offset" stbl:"target_offset"`
	TargetNArgs    int    `json:"target_nargs" form:"target_nargs" stbl:"target_nargs"`
	TargetApp      string `json:"target_app" form:"target_app" stbl:"target_app"`
	TargetArch     string `json:"target_arch" form:"target_arch" stbl:"target_arch"`
	AFLDir         string `json:"afl_dir" form:"afl_dir" stbl:"afl_dir"`
	DrioDir        string `json:"drio_dir" form:"drio_dir" stbl:"drio_dir"`
	PyDir          string `json:"py_dir" form:"py_dir" stbl:"py_dir"`
	BugIdDir       string `json:"bugid_dir" form:"bugid_dir" stbl:"bugid_dir"`
	ExtrasDir      string `json:"extras_dir" form:"extras_dir" stbl:"extras_dir"`
	AttachLib      string `json:"attach_lib" form:"attach_lib" stbl:"attach_lib"`
	CustomLib      string `json:"custom_lib" form:"custom_lib" stbl:"custom_lib"`
	PostLib        string `json:"post_lib" form:"post_lib" stbl:"post_lib"`
	PostLibArgs    string `json:"post_lib_args" form:"post_lib_args" stbl:"post_lib_args"`
	MemoryLimit    string `json:"memory_limit" form:"memory_limit" stbl:"memory_limit"`
	PersistCache   int    `json:"persist_cache" form:"persist_cache" stbl:"persist_cache"`
	DirtyMode      int    `json:"dirty_mode" form:"dirty_mode" stbl:"dirty_mode"`
	DumbMode       int    `json:"dumb_mode" form:"dumb_mode" stbl:"dumb_mode"`
	CrashMode      int    `json:"crash_mode" form:"crash_mode" stbl:"crash_mode"`
	BugBucket      int    `json:"bug_bucket" form:"bug_bucket" stbl:"bug_bucket"`
	ExpertMode     int    `json:"expert_mode" form:"expert_mode" stbl:"expert_mode"`
	VariableMode   int    `json:"variable_mode" form:"variable_mode" stbl:"variable_mode"`
	SequentialMode int    `json:"sequential_mode" form:"sequential_mode" stbl:"sequential_mode"`
	NoAffinity     int    `json:"no_affinity" form:"no_affinity" stbl:"no_affinity"`
	SkipCrashes    int    `json:"skip_crashes" form:"skip_crashes" stbl:"skip_crashes"`
	ShuffleQueue   int    `json:"shuffle_queue" form:"shuffle_queue" stbl:"shuffle_queue"`
	Autoresume     int    `json:"autoresume" form:"autoresume" stbl:"autoresume"`
	Status         status `json:"status" form:"status" stbl:"status"`
}

func newJob() *Job {
	j := new(Job)
	j.GUID = xid.New()
	j.Cores = 1
	j.InstMode = "DynamoRIO"
	j.CrashMode = 0
	j.DirtyMode = 0
	j.DumbMode = 0
	j.PersistCache = 0
	j.BugBucket = 0
	j.ExpertMode = 0
	j.VariableMode = 0
	j.SequentialMode = 0
	j.NoAffinity = 0
	j.SkipCrashes = 0
	j.ShuffleQueue = 0
	j.Autoresume = 0
	j.Recorder = structable.New(db, DB_FLAVOR).Bind(TB_NAME_JOBS, j)
	return j
}

func (j *Job) LoadByGUID() error {
	return j.Recorder.LoadWhere("guid = ?", j.GUID)
}

func (j *Job) GetProcessIDs(fID int) ([]int, error) {
	var processIDs []int

	if fID != 0 {
		s := newStat()
		s.JobID = j.ID
		s.AFLBanner = fmt.Sprintf("%s%d", j.Banner, fID)
		if err := s.LoadJobIDFuzzerID(); err != nil {
			return processIDs, err
		}
		return []int{s.FuzzerProcessID}, nil
	}

	for c := 1; c <= j.Cores; c++ {
		s := newStat()
		s.JobID = j.ID
		s.AFLBanner = fmt.Sprintf("%s%d", j.Banner, c)
		if err := s.LoadJobIDFuzzerID(); err != nil {
			return processIDs, err
		}
		processIDs = append(processIDs, s.FuzzerProcessID)
	}

	return processIDs, nil
}

func (j *Job) Cleanup(fID int) error {
	fuzzerID := fmt.Sprintf("%s%d", j.Banner, fID)
	crashes := squirrel.Select("id").From(TB_NAME_CRASHES).Where(squirrel.Eq{"jid": j.ID}, squirrel.Eq{"fuzzerid": fuzzerID})
	rows, err := crashes.RunWith(db).Query()
	if err != nil {
		return err
	}

	defer rows.Close()

	for rows.Next() {
		c := newCrash()
		if err := rows.Scan(&c.ID); err != nil {
			return err
		}
		if err := c.Load(); err != nil {
			return err
		}
		if strings.Contains(c.Args, "\\crashes\\") {
			c.Delete()
		}
	}

	return nil
}

func (j *Job) GetAgent() (*Agent, error) {
	a := newAgent()
	a.ID = j.AgentID
	if err := a.Load(); err != nil {
		return a, err
	}
	return a, nil
}

func (j *Job) displayAgent() *Agent {
	a, err := j.GetAgent()
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("Load agent %d for job %d: %v", j.AgentID, j.ID, err)
		}
		return nil
	}
	return a
}

func (j *Job) HasAlert() bool {
	if ok, _ := alert.FindJob(j.GUID); ok {
		return true
	}
	return false
}

const jobPageSize = 10

func loadJobs(page uint64) ([]*Job, error) {
	j := &Job{}
	sj := structable.New(db, DB_FLAVOR).Bind(TB_NAME_JOBS, j)

	fn := func(d structable.Describer, q squirrel.SelectBuilder) (squirrel.SelectBuilder, error) {
		return q.OrderBy("id ASC").Limit(jobPageSize).Offset(page * jobPageSize), nil
	}

	items, err := listWhere(sj, fn)
	if err != nil {
		return []*Job{}, err
	}

	// Because we get back a []Recorder, we need to get the original data
	// back out. We have to manually convert it back to its real type.
	jobs := make([]*Job, len(items))
	for i, item := range items {
		jobs[i] = item.Interface().(*Job)
	}

	return jobs, err
}

const maxInputZIPBytes int64 = 256 << 20

type inputUploadResult struct {
	Files     int    `json:"files"`
	Bytes     int64  `json:"bytes"`
	Directory string `json:"directory"`
}

// Stream the stored upload with server-loaded job settings. No destination from
// the browser or the ZIP is trusted, and uploads are never automatically retried.
func sendInputZIP(ctx context.Context, url, key string, job interface{}, archive io.Reader, size int64) (result inputUploadResult, err error) {
	if size <= 0 || size > maxInputZIPBytes {
		return result, errors.New("ZIP must be between 1 byte and 256 MiB")
	}
	config, err := json.Marshal(job)
	if err != nil {
		return result, err
	}
	var framing bytes.Buffer
	writer := multipart.NewWriter(&framing)
	if err = writer.WriteField("job", string(config)); err != nil {
		return result, err
	}
	if _, err = writer.CreateFormFile("input", "input.zip"); err != nil {
		return result, err
	}
	prefix := append([]byte(nil), framing.Bytes()...)
	framing.Reset()
	if err = writer.Close(); err != nil {
		return result, err
	}
	body := io.MultiReader(bytes.NewReader(prefix), io.LimitReader(archive, size), bytes.NewReader(framing.Bytes()))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, body)
	if err != nil {
		return result, err
	}
	req.ContentLength = int64(len(prefix)) + size + int64(framing.Len())
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-Auth-Key", key)
	client := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return result, fmt.Errorf("Input upload unconfirmed: %w. Check the agent's Input directory before retrying", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&failure)
		if resp.StatusCode == http.StatusNotImplemented || resp.StatusCode == http.StatusNotFound {
			return result, errors.New("This agent does not support input uploads; update the agent")
		}
		return result, fmt.Errorf("Agent rejected input upload (HTTP %d): %s", resp.StatusCode, failure.Error)
	}
	if err = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&result); err != nil || result.Files <= 0 || result.Directory == "" {
		return result, errors.New("Input upload unconfirmed: invalid agent response. Check the agent's Input directory before retrying")
	}
	return result, nil
}

var errInvalidInputDirectory = errors.New("Set and save an Input directory before uploading. '-' is a resume marker, not a directory.")

func (j *Job) confirmInputUpload() error {
	if strings.TrimSpace(j.Input) == "" || j.Input == "-" {
		return errInvalidInputDirectory
	}
	if err := j.allowConfigChange(); err != nil {
		return fmt.Errorf("Cannot upload while the job is running or its state is unconfirmed: %w", err)
	}
	return nil
}

func startJob(c *gin.Context) {
	unlock := lockJob(c.Param("guid"))
	defer unlock()
	j := newJob()
	var err error
	j.GUID, err = xid.FromString(c.Param("guid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err = j.LoadByGUID(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	fid, err := strconv.Atoi(c.DefaultQuery("fid", "0"))
	if err != nil || fid < 0 || fid > j.Cores || j.Cores < 1 || j.Cores > 40 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid instance selection"})
		return
	}
	// Refuse delivery to an older agent; it cannot safely deduplicate retries.
	var capability JobSnapshot
	if err = agentRequest(j, "check", nil, &capability); err != nil || capability.Protocol != 2 {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Start not submitted: a reachable lifecycle protocol 2 agent is required"})
		return
	}
	if !capability.Known {
		if err = j.allowUnknownRun(); err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
	}
	requestID, payload, err := j.pendingStart(fid)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	var snapshot JobSnapshot
	err = agentRequest(j, fmt.Sprintf("start?fid=%d&request_id=%s", fid, requestID), payload, &snapshot)
	if err != nil {
		var responseError *agentHTTPError
		if errors.As(err, &responseError) && responseError.Code >= 400 && responseError.Code < 500 {
			_ = j.clearPendingStart(fid)
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "Start unconfirmed: " + err.Error()})
		return
	}
	if err = validateSnapshot(snapshot, payload.Cores); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Start unconfirmed: " + err.Error()})
		return
	}
	snapshot.ObservedAt = time.Now().Unix()
	if err = j.saveSnapshot(snapshot); err == nil {
		err = j.clearPendingStart(fid)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"alert": snapshot.Msg, "snapshot": snapshot, "request_id": requestID, "context": "success"})
}

func stopJob(c *gin.Context) {
	unlock := lockJob(c.Param("guid"))
	defer unlock()
	j := newJob()
	var err error
	j.GUID, err = xid.FromString(c.Param("guid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err = j.LoadByGUID(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	var snapshot JobSnapshot
	ids, err := j.pendingStartIDs()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if err = agentRequest(j, "stop", gin.H{"job": j, "request_ids": ids}, &snapshot); err == nil {
		err = validateSnapshot(snapshot, j.Cores)
	}
	if err != nil {
		previous, _ := j.snapshot()
		c.JSON(http.StatusBadGateway, gin.H{"error": "Stop unconfirmed: " + err.Error(), "snapshot": previous, "stale": true})
		return
	}
	snapshot.ObservedAt = time.Now().Unix()
	if err = j.saveSnapshot(snapshot); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Stop response could not be saved: " + err.Error()})
		return
	}
	if _, err = db.Exec("DELETE FROM job_start_requests WHERE guid=?", j.GUID.String()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Stop accepted, but pending request cancellation could not be saved: " + err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"alert": snapshot.Msg, "snapshot": snapshot, "context": "info"})
}

func deleteJob(c *gin.Context) {
	unlock := lockJob(c.Param("guid"))
	defer unlock()
	j := newJob()
	j.GUID, _ = xid.FromString(c.Param("guid"))
	if err := j.LoadByGUID(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	if err := j.allowConfigChange(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}
	if err := j.deleteConfiguration(); err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"alert":   fmt.Sprintf("Job %s has been successfully deleted!", j.Name),
		"context": "success",
	})
}

func viewJob(c *gin.Context) {
	j := newJob()
	j.GUID, _ = xid.FromString(c.Param("guid"))
	if err := j.LoadByGUID(); err != nil {
		otherError(c, map[string]string{
			"alert":    err.Error(),
			"template": "job_view",
		})
		return
	}

	state := j.observePageState()
	data := gin.H{
		"title":    fmt.Sprintf("Job %s", j.Name),
		"job":      j,
		"jobState": state,
		"path":     c.Request.URL.Path,
	}
	render := func(statsState string) {
		data["statsState"] = statsState
		renderPage(c, http.StatusOK, "job_view", data)
	}
	a, err := j.GetAgent()
	if err != nil {
		render("unavailable")
		return
	}
	data["agentName"] = strings.TrimSpace(a.Name)
	if state.Known && !state.Active {
		render("idle")
		return
	}
	request := gorequest.New().Timeout(agentRequestTimeout)
	request.Debug = false

	var response struct {
		Stats   []Stat   `json:"stats"`
		Missing []string `json:"missing"`
	}
	targetURL := fmt.Sprintf("http://%s:%d/job/%s/view", a.Host, a.Port, j.GUID)
	resp, _, errs := request.Post(targetURL).Set("X-Auth-Key", a.Key).EndStruct(&response)
	if errs != nil || resp == nil || resp.StatusCode != http.StatusOK {
		render("unavailable")
		return
	}

	var stats []Stat
	for _, stat := range response.Stats {
		s := newStat()
		s.JobID = j.ID
		s.AFLBanner = stat.AFLBanner
		if ok, _ := s.ExistsWhere("jid = ? and afl_banner = ?", s.JobID, s.AFLBanner); ok {
			s.LoadJobIDFuzzerID()
			s.CopyStat(stat)
			s.Update()
		} else {
			s.CopyStat(stat)
			s.Insert()
		}
		stats = append(stats, *s)
	}

	data["stats"] = stats
	if len(response.Missing) > 0 {
		data["alert"] = strings.Join(response.Missing, ", ")
		data["context"] = "warning"
	}
	if !state.Known && len(stats) == 0 {
		render("unavailable")
		return
	}
	render("waiting")
}

func plotJob(c *gin.Context) {
	j := newJob()
	j.GUID, _ = xid.FromString(c.Param("guid"))
	if err := j.LoadByGUID(); err != nil {
		renderPage(c, http.StatusOK, "job_plot", gin.H{
			"alert":     err.Error(),
			"context":   "danger",
			"plotState": "unavailable",
			"title":     "Plots",
		})
		return
	}

	fID, err := strconv.Atoi(c.Query("fid"))
	if err != nil {
		renderPage(c, http.StatusOK, "job_plot", gin.H{
			"alert":     err.Error(),
			"context":   "danger",
			"plotState": "unavailable",
			"title":     "Plots",
		})
		return
	}

	jobGUID := j.GUID.String()
	fuzzerID := fmt.Sprintf("%s%d", j.Banner, fID)
	title := fmt.Sprintf("Stats for fuzzer instance #%d in job %s", fID, j.Name)

	result := func(state, context, message string) {
		c.JSON(http.StatusOK, gin.H{"state": state, "context": context, "alert": message})
	}
	switch c.Request.Method {
	case http.MethodGet:
		plots, err := collectPlots(jobGUID, fuzzerID)
		state := ""
		if err != nil && !errors.Is(err, errPlotDataPending) {
			log.Printf("Read plots for job %s instance %d: %v", jobGUID, fID, err)
			state = "unavailable"
		}
		renderPage(c, http.StatusOK, "job_plot", gin.H{
			"title":     title,
			"plots":     plots,
			"plotState": state,
			"path":      c.Request.URL.Path,
		})
	case http.MethodPost:
		a, err := j.GetAgent()
		if err != nil {
			result("agent_unavailable", "danger", "The job's agent is unavailable.")
			return
		}
		request := gorequest.New().Timeout(agentRequestTimeout)
		request.Debug = false

		targetURL := fmt.Sprintf("http://%s:%d/job/%s/plot?fid=%d", a.Host, a.Port, jobGUID, fID)
		resp, bodyBytes, errs := request.Post(targetURL).Set("X-Auth-Key", a.Key).EndBytes()
		if errs != nil || resp == nil {
			result("agent_unavailable", "danger", "The agent could not be reached to refresh plot data.")
			return
		}
		if resp.StatusCode != http.StatusOK {
			result("agent_unavailable", "danger", "The agent could not provide plot data for this instance.")
			return
		}
		if len(bodyBytes) == 0 {
			result("no_data", "info", "No plot data yet for this instance.")
			return
		}

		saveFailed := func(err error) {
			log.Printf("Save plot data for job %s instance %d: %v", jobGUID, fID, err)
			if errors.Is(err, os.ErrPermission) {
				result("save_failed", "danger", "The server needs write permission for the plot data directory. An administrator can update it before you retry.")
			} else {
				result("save_failed", "danger", "The server received the data but could not save it. Check the server before retrying.")
			}
		}
		staged, err := stagePlotData(jobGUID, fuzzerID, bodyBytes)
		if err != nil {
			saveFailed(err)
			return
		}
		defer os.RemoveAll(staged)

		if err := createPlots(c.Request.Context(), staged); err != nil {
			log.Printf("Generate plots for job %s instance %d: %v", jobGUID, fID, err)
			result("render_failed", "danger", "The server received the data but could not generate charts. Check the server before retrying.")
			return
		}

		unlock := lockJob("plots:" + jobGUID)
		defer unlock()
		if err := publishPlots(staged); err != nil {
			saveFailed(err)
			return
		}

		result("ready", "success", fmt.Sprintf("Plot data available for fuzzer instance #%d in job %s.", fID, j.Name))
	default:
		c.JSON(http.StatusInternalServerError, gin.H{})
	}
}

func checkJob(c *gin.Context) {
	unlock := lockJob(c.Param("guid"))
	defer unlock()
	j := newJob()
	var err error
	j.GUID, err = xid.FromString(c.Param("guid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err = j.LoadByGUID(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	if ids, selected := c.GetQueryArray("fid"); selected {
		if len(ids) != 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Select one instance to check."})
			return
		}
		fid, err := strconv.Atoi(ids[0])
		if err != nil || fid < 1 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid instance ID."})
			return
		}
		checkInstance(c, j, fid)
		return
	}
	var snapshot JobSnapshot
	if err = agentRequest(j, "check", nil, &snapshot); err != nil {
		previous, _ := j.snapshot()
		kind := "status_unavailable"
		var agentErr *agentHTTPError
		if errors.As(err, &agentErr) && agentErr.Code == http.StatusNotFound && agentErr.Message == "Job not found" {
			kind = "job_missing"
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "error_kind": kind, "snapshot": previous, "stale": true, "can_edit": j.CanChangeConfig()})
		return
	}
	if snapshot.Protocol == 2 && !snapshot.Known {
		if err = j.allowUnknownRun(); err != nil {
			previous, _ := j.snapshot()
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "error_kind": "run_unrecognized", "snapshot": previous, "stale": true, "can_edit": j.CanChangeConfig()})
			return
		}
		snapshot.Msg = "Ready to start"
		for id := 1; id <= j.Cores; id++ {
			snapshot.Instances = append(snapshot.Instances, InstanceState{FID: id, Status: "stopped"})
		}
		c.JSON(http.StatusOK, gin.H{"snapshot": snapshot, "alert": snapshot.Msg, "stale": false, "can_edit": j.CanChangeConfig()})
		return
	}
	if snapshot, err = resizeIdleSnapshot(snapshot, j.Cores); err != nil {
		previous, _ := j.snapshot()
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "snapshot": previous, "stale": true, "can_edit": j.CanChangeConfig()})
		return
	}
	snapshot.ObservedAt = time.Now().Unix()
	if err = j.saveSnapshot(snapshot); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshot": snapshot, "alert": snapshot.Msg, "context": "info", "stale": false, "can_edit": j.CanChangeConfig()})
}

func checkInstance(c *gin.Context, job *Job, fid int) {
	label := fmt.Sprintf("fuzzer instance #%d", fid)
	if job.Banner != "" {
		label += fmt.Sprintf(" (%s%d)", job.Banner, fid)
	}

	var snapshot JobSnapshot
	if err := agentRequest(job, "check", nil, &snapshot); err != nil || validateSnapshot(snapshot, len(snapshot.Instances)) != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("Could not confirm the state of %s. The agent did not provide a current status.", label)})
		return
	}

	for _, instance := range snapshot.Instances {
		if instance.FID == fid {
			state := "is " + instance.Status
			switch instance.Status {
			case "running":
				if instance.PID > 0 {
					state = fmt.Sprintf("is running with PID %d", instance.PID)
				}
			case "bootstrapping":
				state = "is initializing"
			case "failed":
				state = "has failed"
			case "stop_failed":
				state = "could not be stopped"
			}
			c.JSON(http.StatusOK, gin.H{"instance": instance, "alert": fmt.Sprintf("The agent reports that %s %s.", label, state), "context": "info"})
			return
		}
	}
	c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("Could not confirm the state of %s. The agent did not report this instance.", label)})
}

func collectJob(c *gin.Context) {
	j := newJob()
	j.GUID, _ = xid.FromString(c.Param("guid"))
	if err := j.LoadByGUID(); err != nil {
		otherError(c, map[string]string{
			"alert": err.Error(),
		})
		return
	}

	// TODO: Handle errors.
	a, _ := j.GetAgent()

	request := gorequest.New()
	request.Debug = false

	var crashesTemp []Crash
	targetURL := fmt.Sprintf("http://%s:%d/job/%s/collect", a.Host, a.Port, j.GUID)
	resp, _, errs := request.Post(targetURL).Set("X-Auth-Key", a.Key).EndStruct(&crashesTemp)
	if errs != nil {
		otherError(c, map[string]string{
			"alert": errs[0].Error(),
		})
		return
	}

	if resp.StatusCode != http.StatusOK {
		otherError(c, map[string]string{
			"alert": fmt.Sprintf("Job %s is not found on the remote host!", j.Name),
		})
		return
	}

	resumedJob := false
	if j.Input == "-" {
		resumedJob = true
	}

	var crashes []Crash
	for _, crash := range crashesTemp {
		c := newCrash()
		c.JobID = j.ID
		c.FuzzerID = crash.FuzzerID

		recentCrash := false
		for _, i := range crashesTemp {
			if i.FuzzerID == c.FuzzerID && strings.Contains(i.Args, "\\crashes\\") {
				recentCrash = true
				break
			}
		}

		re := regexp.MustCompile(c.FuzzerID + `\\crashes_\d{14}\\`)
		backedUpCrash := re.MatchString(crash.Args)

		// Avoid duplicate crash records when resuming aborted jobs.
		if resumedJob && !recentCrash && backedUpCrash {
			c.Args = re.ReplaceAllString(crash.Args, c.FuzzerID+"\\crashes\\")
			if err := c.LoadByJobIDArgs(); err == nil {
				c.Args = crash.Args
				if err := c.Update(); err != nil {
					log.Println(err)
				}
				continue
			}
		}

		c.Args = crash.Args
		if err := c.LoadByJobIDArgs(); err != nil {
			if err := c.Insert(); err != nil {
				log.Println(err)
				break
			}
			crashes = append(crashes, *c)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"alert":   fmt.Sprintf("Found %d new crashes for job %s", len(crashes), j.Name),
		"context": "info",
	})
}

func createJobs(c *gin.Context) {
	switch c.Request.Method {
	case http.MethodGet:
		// TODO: Handle errors.
		agents, _ := loadAgents()
		renderPage(c, http.StatusOK, "jobs_create", gin.H{
			"title":  "Create job",
			"agents": agents,
			"path":   c.Request.URL.Path,
		})
		return
	case http.MethodPut:
		j := newJob()
		if err := c.ShouldBind(&j); err != nil {
			otherError(c, map[string]string{
				"alert": err.Error(),
			})
			return
		}
		if err := j.Insert(); err != nil {
			otherError(c, map[string]string{
				"alert": err.Error(),
			})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"alert":   fmt.Sprintf("Job %s has been successfully created!", j.Name),
			"context": "success",
		})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{})
	}
}

func uploadJobs(c *gin.Context) {
	var err error
	var f []byte
	var r io.Reader
	var fh *multipart.FileHeader

	j := newJob()
	title := "Upload job"

	switch c.Request.Method {
	case http.MethodGet:
		renderPage(c, http.StatusOK, "jobs_upload", gin.H{
			"title": title,
			"path":  c.Request.URL.Path,
		})
		return
	case http.MethodPost:
		fh, err = c.FormFile("job")
		if err != nil {
			break
		}

		r, err = fh.Open()
		if err != nil {
			break
		}

		f, err = io.ReadAll(r)
		if err != nil {
			break
		}

		if err = json.Unmarshal([]byte(f), &j); err != nil {
			break
		}

		if err = j.Insert(); err != nil {
			break
		}
	}

	if err != nil {
		renderPage(c, http.StatusOK, "jobs_upload", gin.H{
			"title":   title,
			"alert":   err.Error(),
			"context": "danger",
			"path":    c.Request.URL.Path,
		})
	} else {
		renderPage(c, http.StatusOK, "jobs_upload", gin.H{
			"title":   title,
			"alert":   fmt.Sprintf("Job %s has been successfully uploaded!", j.Name),
			"context": "success",
			"path":    c.Request.URL.Path,
		})
	}
}

func editJob(c *gin.Context) {
	title := "Edit job"

	j := newJob()
	j.GUID, _ = xid.FromString(c.Param("guid"))

	renderEdit := func(code int, state jobPageState, conflict string) {
		agents, _ := loadAgents()
		draftAgentMissing := conflict != ""
		for _, agent := range agents {
			if agent.ID == j.AgentID {
				draftAgentMissing = false
				break
			}
		}
		renderPage(c, code, "job_edit", gin.H{
			"title":             title,
			"job":               j,
			"agents":            agents,
			"jobState":          state,
			"saveConflict":      conflict,
			"draftAgentMissing": draftAgentMissing,
			"path":              c.Request.URL.Path,
		})
	}

	switch c.Request.Method {
	case http.MethodGet:
		if err := j.LoadByGUID(); err != nil {
			otherError(c, map[string]string{
				"alert":    err.Error(),
				"template": "job_edit",
			})
			return
		}
		renderEdit(http.StatusOK, j.observePageState(), "")
	case http.MethodPost:
		unlock := lockJob(c.Param("guid"))
		defer unlock()
		if err := j.LoadByGUID(); err != nil {
			otherError(c, map[string]string{
				"alert": err.Error(),
			})
			return
		}
		// Check the saved job before applying any submitted configuration, including its agent.
		stateErr := j.allowConfigChange()
		if stateErr != nil && (c.ContentType() == gin.MIMEJSON ||
			c.NegotiateFormat(gin.MIMEHTML, gin.MIMEJSON) != gin.MIMEHTML) {
			otherError(c, map[string]string{"alert": stateErr.Error()})
			return
		}
		// Set default values for empty checkboxes.
		j.CrashMode = 0
		j.DirtyMode = 0
		j.DumbMode = 0
		j.PersistCache = 0
		j.BugBucket = 0
		j.ExpertMode = 0
		j.VariableMode = 0
		j.SequentialMode = 0
		j.NoAffinity = 0
		j.SkipCrashes = 0
		j.ShuffleQueue = 0
		j.Autoresume = 0
		bindErr := c.ShouldBind(j)
		if stateErr != nil {
			conflict := stateErr.Error()
			if bindErr != nil {
				conflict += ". Some submitted values could not be read: " + bindErr.Error()
			}
			renderEdit(http.StatusConflict, jobPageState{}, conflict)
			return
		}
		if bindErr != nil {
			otherError(c, map[string]string{
				"title": title,
				"alert": bindErr.Error(),
			})
			return
		}
		if err := j.Update(); err != nil {
			otherError(c, map[string]string{
				"title": title,
				"alert": err.Error(),
			})
			return
		}
		c.Redirect(http.StatusFound, "/jobs/view")
	default:
		c.JSON(http.StatusInternalServerError, gin.H{})
	}
}

func viewJobs(c *gin.Context) {
	title := "Jobs"

	page, pages, err := listPage(TB_NAME_JOBS, jobPageSize, c.Query("p"))
	var jobs []*Job
	if err == nil {
		jobs, err = loadJobs(uint64(page - 1))
	}
	if err != nil {
		otherError(c, map[string]string{
			"title":    title,
			"alert":    err.Error(),
			"template": "jobs_view",
		})
		return
	}

	agents := make(map[int]*Agent)
	for _, job := range jobs {
		if _, loaded := agents[job.AgentID]; !loaded {
			agents[job.AgentID] = job.displayAgent()
		}
	}
	renderPage(c, http.StatusOK, "jobs_view", gin.H{
		"title":      title,
		"jobs":       jobs,
		"agentsByID": agents,
		"page":       page,
		"pages":      pages,
		"pageSize":   jobPageSize,
		"path":       c.Request.URL.Path,
	})
}

func exportJob(c *gin.Context) {
	j := newJob()
	j.GUID, _ = xid.FromString(c.Param("guid"))
	if err := j.LoadByGUID(); err != nil {
		otherError(c, map[string]string{
			"alert": err.Error(),
		})
		return
	}

	t := time.Now()
	date := fmt.Sprintf("%d%02d%02d", t.Year(), t.Month(), t.Day())
	filename := fmt.Sprintf("winaflpet_%s_%s.json", j.Name, date)

	c.Header("Content-Disposition", "attachment; filename="+filename)
	c.IndentedJSON(http.StatusOK, j)
}

func alertJob(c *gin.Context) {
	j := newJob()
	j.GUID, _ = xid.FromString(c.Param("guid"))
	if err := j.LoadByGUID(); err != nil {
		otherError(c, map[string]string{
			"alert": err.Error(),
		})
		return
	}

	claims := jwt.ExtractClaims(c)
	user := newUser()
	user.UserName = claims[identityKey].(string)
	user.LoadByUsername()

	m, err := mail.ParseAddress(user.Email)
	if err != nil {
		otherError(c, map[string]string{
			"alert": err.Error(),
		})
		return
	}

	if ok, _ := alert.FindJob(j.GUID); !ok {
		alert.AddJob(*j)

		go alert.Monitor(*j, m)

		c.JSON(http.StatusOK, gin.H{
			"alert":   fmt.Sprintf("Alerts have been enabled for job %s", j.Name),
			"context": "info",
		})
	} else {
		otherError(c, map[string]string{
			"alert": fmt.Sprintf("Alerts are already enabled for job %s", j.Name),
		})
	}
}

func inputJob(c *gin.Context) {
	unlock := lockJob(c.Param("guid"))
	defer unlock()
	j := newJob()
	guid, err := xid.FromString(c.Param("guid"))
	if err != nil {
		c.AbortWithStatus(http.StatusBadRequest)
		return
	}
	j.GUID = guid
	if err = j.LoadByGUID(); err != nil {
		c.AbortWithStatus(http.StatusNotFound)
		return
	}
	a := j.displayAgent()
	uploadState := "ready"
	render := func(code int, message, context string) {
		renderPage(c, code, "job_input", gin.H{
			"job":         j,
			"agent":       a,
			"can_upload":  uploadState == "ready",
			"uploadState": uploadState,
			"title":       "Upload input files",
			"path":        c.Request.URL.Path,
			"alert":       message,
			"context":     context,
		})
	}
	if a == nil {
		uploadState = "agent_unavailable"
		render(http.StatusConflict, "", "empty")
		return
	}
	if err = j.confirmInputUpload(); err != nil {
		switch {
		case errors.Is(err, errInvalidInputDirectory):
			uploadState = "invalid_directory"
		case errors.Is(err, errJobActive):
			uploadState = "active"
		default:
			uploadState = "unconfirmed"
		}
		render(http.StatusConflict, "", "empty")
		return
	}
	if c.Request.Method == http.MethodGet {
		render(http.StatusOK, "", "empty")
		return
	}
	if strings.TrimSpace(j.Input) == "" || j.Input == "-" {
		render(http.StatusBadRequest, "Set and save an Input directory before uploading. '-' is a resume marker, not a directory.", "danger")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxInputZIPBytes+(1<<20))
	defer func() {
		if c.Request.MultipartForm != nil {
			_ = c.Request.MultipartForm.RemoveAll()
		}
	}()
	if err = c.Request.ParseMultipartForm(1 << 20); err != nil {
		render(http.StatusBadRequest, "Invalid upload or ZIP exceeds 256 MiB.", "danger")
		return
	}
	header, err := c.FormFile("input")
	if err != nil {
		render(http.StatusBadRequest, "Select a ZIP file.", "danger")
		return
	}
	if header.Size <= 0 || header.Size > maxInputZIPBytes {
		render(http.StatusBadRequest, "ZIP must be between 1 byte and 256 MiB.", "danger")
		return
	}
	file, err := header.Open()
	if err != nil {
		render(http.StatusBadRequest, err.Error(), "danger")
		return
	}
	defer file.Close()
	// Recheck the destination after receiving a potentially large upload.
	a = j.displayAgent()
	if a == nil {
		uploadState = "agent_unavailable"
		render(http.StatusConflict, "", "empty")
		return
	}
	result, err := sendInputZIP(c.Request.Context(), fmt.Sprintf("http://%s:%d/job/%s/input", a.Host, a.Port, j.GUID), a.Key, j, file, header.Size)
	if err != nil {
		render(http.StatusBadGateway, err.Error(), "danger")
		return
	}
	render(http.StatusOK, fmt.Sprintf("Uploaded %d input files (%d bytes) to %s.", result.Files, result.Bytes, result.Directory), "success")
}

func downloadJob(c *gin.Context) {
	j := newJob()
	guid, err := xid.FromString(c.Param("guid"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid job ID"})
		return
	}
	j.GUID = guid
	if err = j.LoadByGUID(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	a, err := j.GetAgent()
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, fmt.Sprintf("http://%s:%d/job/%s/download", a.Host, a.Port, j.GUID), nil)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	req.Header.Set("X-Auth-Key", a.Key)
	client := &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		c.JSON(http.StatusOK, gin.H{"context": "info", "alert": "No crash samples yet."})
		return
	}
	if resp.StatusCode != http.StatusOK {
		var failure struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&failure)
		c.JSON(http.StatusBadGateway, gin.H{"error": fmt.Sprintf("Agent could not download crash samples (HTTP %d): %s", resp.StatusCode, failure.Error)})
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "winaflpet_"+j.Name+"_crashes.zip"))
	c.DataFromReader(http.StatusOK, resp.ContentLength, "application/zip", resp.Body, nil)
}
