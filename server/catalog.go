package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

type CatalogCard struct {
	Key                   string
	Representative        *Crash
	Job                   *Job
	State, Hash           string
	VerificationState     string
	Size                  int64
	Distinct, Occurrences int
	OccurrencesUnknown    bool
	Error                 string
	Group                 bool
}
type CatalogQuery struct {
	Q, Job, Status, Risk, Function string
	MissingFunction                bool
}

func (q CatalogQuery) FunctionSelector() string {
	if q.MissingFunction {
		return "missing"
	}
	if q.Function != "" {
		return "fn:" + q.Function
	}
	return ""
}

type CatalogJobOption struct{ ID, Label string }
type CatalogOptions struct {
	Jobs            []CatalogJobOption
	Functions       []string
	MissingFunction bool
}

type catalogReader interface {
	Query(string, ...any) (*sql.Rows, error)
}

func allCrashes() ([]*Crash, error) { return readCrashes(db) }
func readCrashes(reader catalogReader) ([]*Crash, error) {
	rows, err := reader.Query(`SELECT id,jid,guid,label,fuzzerid,bugid,mod,func,desc,imp,args,verified,sha256 FROM crashes ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var crashes []*Crash
	for rows.Next() {
		crash := newCrash()
		var guid string
		if err = rows.Scan(&crash.ID, &crash.JobID, &guid, &crash.Label, &crash.FuzzerID, &crash.BugID, &crash.Module, &crash.Function, &crash.Description, &crash.Impact, &crash.Args, &crash.Verified, &crash.SHA256); err != nil {
			return nil, err
		}
		crash.GUID, err = xid.FromString(guid)
		if err != nil {
			return nil, err
		}
		crashes = append(crashes, crash)
	}
	return crashes, rows.Err()
}
func crashHistory(crash *Crash) []*Crash {
	annotations, err := allCrashes()
	if err != nil {
		return nil
	}
	bugs := map[string]string{}
	conflicts := map[string]bool{}
	for _, annotation := range annotations {
		if annotation.JobID == crash.JobID && annotation.Verified {
			bug := strings.TrimSpace(annotation.BugID)
			if previous, known := bugs[annotation.SHA256]; known && previous != bug {
				conflicts[annotation.SHA256] = true
			}
			bugs[annotation.SHA256] = bug
		}
	}
	groupBug := bugs[crash.SHA256]
	grouped := groupBug != "" && !conflicts[crash.SHA256]
	var history []*Crash
	for _, annotation := range annotations {
		sameSample := annotation.SHA256 == crash.SHA256
		sameGroup := grouped && bugs[annotation.SHA256] == groupBug && !conflicts[annotation.SHA256]
		if annotation.JobID == crash.JobID && (annotation.ID == crash.ID || sameSample || sameGroup) {
			history = append(history, annotation)
		}
	}
	return history
}
func safeReturn(s string) string {
	u, err := url.Parse(s)
	if err == nil && u.Scheme == "" && u.Host == "" && u.Path == "/crashes/view" && u.Fragment == "" {
		return u.String()
	}
	return "/crashes/view"
}
func catalog(q CatalogQuery) ([]CatalogCard, CatalogOptions, string, error) {

	transaction, err := db.Begin()
	if err != nil {
		return nil, CatalogOptions{}, "", err
	}
	defer transaction.Rollback()
	all, err := readCrashes(transaction)
	if err != nil {
		return nil, CatalogOptions{}, "", err
	}
	encoded, _ := json.Marshal(all)
	opts := CatalogOptions{}
	functions := map[string]bool{}
	jobs := map[string]bool{}
	members := map[string][]*Crash{}
	conflicts := map[string]bool{}
	bugs := map[string]string{}
	for _, c := range all {
		if c.Verified {
			k := fmt.Sprintf("%d:%s", c.JobID, c.SHA256)
			b := strings.TrimSpace(c.BugID)
			if prev, ok := bugs[k]; ok && prev != b {
				conflicts[k] = true
			}
			bugs[k] = b
		}
	}
	for _, c := range all {
		jobs[strconv.Itoa(c.JobID)] = true
		if c.Function == "" {
			opts.MissingFunction = true
		} else {
			functions[c.Function] = true
		}
		sample := fmt.Sprintf("%d:%s", c.JobID, c.SHA256)
		k := "sample:" + sample
		if bug, known := bugs[sample]; known && bug != "" && !conflicts[sample] {
			k = fmt.Sprintf("group:%d:%s", c.JobID, bug)

		}
		members[k] = append(members[k], c)
	}
	type sampleMetadata struct {
		size        int64
		unknown     bool
		occurrences int
		search      strings.Builder
	}
	samples := map[string]*sampleMetadata{}
	type taskMetadata struct{ state, message string }
	tasks := map[string]taskMetadata{}
	jobRecords := map[int]*Job{}
	var metadata strings.Builder
	rows, err := transaction.Query(`SELECT jid,hash,size,occurrences_unknown FROM samples ORDER BY jid,hash`)
	if err != nil {
		return nil, opts, "", err
	}
	for rows.Next() {
		var jid, unknown int
		var hash string
		var size int64
		if err = rows.Scan(&jid, &hash, &size, &unknown); err != nil {
			rows.Close()
			return nil, opts, "", err
		}
		info := &sampleMetadata{size: size, unknown: unknown != 0}
		samples[fmt.Sprintf("%d:%s", jid, hash)] = info
		fmt.Fprint(&metadata, jid, hash, size, unknown)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, opts, "", err
	}
	rows.Close()
	rows, err = transaction.Query(`SELECT jid,source_id,hash,fuzzerid,COALESCE(path,''),COALESCE(observed,'') FROM occurrences ORDER BY jid,source_id`)
	if err != nil {
		return nil, opts, "", err
	}
	for rows.Next() {
		var jid int
		var source, hash, fuzzer, path, observed string
		if err = rows.Scan(&jid, &source, &hash, &fuzzer, &path, &observed); err != nil {
			rows.Close()
			return nil, opts, "", err
		}
		if info := samples[fmt.Sprintf("%d:%s", jid, hash)]; info != nil {
			info.occurrences++
			if q.Q != "" {
				info.search.WriteString(" " + fuzzer + " " + path)
			}
		}
		fmt.Fprint(&metadata, jid, source, hash, fuzzer, path, observed)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, opts, "", err
	}
	rows.Close()
	rows, err = transaction.Query(`SELECT task_key,state,error,cid,jid FROM crash_tasks ORDER BY task_key`)
	if err != nil {
		return nil, opts, "", err
	}
	for rows.Next() {
		var key, state, message string
		var cid, jid int
		if err = rows.Scan(&key, &state, &message, &cid, &jid); err != nil {
			rows.Close()
			return nil, opts, "", err
		}
		hash := strings.TrimPrefix(key, fmt.Sprintf("verify:%d:", jid))
		taskIdentity := fmt.Sprintf("%d:%s", jid, hash)
		if strings.HasPrefix(key, "verify:") {
			tasks[taskIdentity] = taskMetadata{state, message}
		}
		metadata.WriteString(key + state + message)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, opts, "", err
	}
	rows.Close()
	rows, err = transaction.Query(`SELECT id,guid,COALESCE(name,'') FROM jobs ORDER BY id`)
	if err != nil {
		return nil, opts, "", err
	}
	for rows.Next() {
		job := &Job{}
		var guid string
		if err = rows.Scan(&job.ID, &guid, &job.Name); err != nil {
			rows.Close()
			return nil, opts, "", err
		}
		job.GUID, err = xid.FromString(guid)
		if err != nil {
			rows.Close()
			return nil, opts, "", err
		}
		jobRecords[job.ID] = job
		fmt.Fprint(&metadata, job.ID, guid, job.Name)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, opts, "", err
	}
	rows.Close()
	var cards []CatalogCard
	for k, ms := range members {
		card := CatalogCard{Key: k, State: "unverified", Group: strings.HasPrefix(k, "group:"), OccurrencesUnknown: false}
		seen := map[string]bool{}
		var search strings.Builder
		matchFn := q.Function == "" && !q.MissingFunction
		var best *Crash
		for _, c := range ms {
			info := samples[fmt.Sprintf("%d:%s", c.JobID, c.SHA256)]
			if info == nil {
				return nil, opts, "", fmt.Errorf("missing canonical sample metadata")
			}
			size := info.size
			if !seen[c.SHA256] {
				card.Occurrences += info.occurrences
				card.Distinct++
				seen[c.SHA256] = true
				if q.Q != "" {
					search.WriteString(info.search.String())
				}
			}
			card.OccurrencesUnknown = card.OccurrencesUnknown || info.unknown
			c.Size = &size
			if best == nil || (c.SHA256 == best.SHA256 && c.Verified && !best.Verified) || size < *best.Size || (size == *best.Size && c.SHA256 < best.SHA256) {
				best = c
			}

			if q.Q != "" {
				search.WriteString(" " + c.Label + " " + c.Description + " " + c.BugID + " " + c.Function + " " + c.Module + " " + c.Args + " " + c.FuzzerID + " " + c.SHA256)
			}
			matchFn = matchFn || (q.MissingFunction && c.Function == "") || (!q.MissingFunction && q.Function == c.Function)
		}
		card.Representative = best
		card.Hash = best.SHA256
		card.Size = *best.Size
		card.Job = jobRecords[best.JobID]
		if card.Job != nil && q.Q != "" {
			search.WriteString(" " + card.Job.Name)
		}
		if best.Verified {
			card.State = "verified"
			if strings.TrimSpace(best.BugID) == "" {
				card.State = "no-bugid"
			}
		}
		if conflicts[fmt.Sprintf("%d:%s", best.JobID, best.SHA256)] {
			card.State = "conflict"
			card.Group = false
		}
		taskIdentity := fmt.Sprintf("%d:%s", best.JobID, best.SHA256)
		task, exists := tasks[taskIdentity]
		if !best.Verified && card.State != "conflict" && exists && (task.state == "queued" || task.state == "running" || task.state == "failed") {
			card.VerificationState = task.state
			card.Error = task.message
		}

		matchRisk := q.Risk == "" || (q.Risk == "na" && (card.State == "unverified" || card.State == "conflict")) || (q.Risk == best.GetRisk() && (card.State == "verified" || card.State == "no-bugid"))
		if (q.Job == "" || q.Job == strconv.Itoa(best.JobID)) && (q.Status == "" || q.Status == card.State) && matchFn && matchRisk && (q.Q == "" || strings.Contains(strings.ToLower(search.String()), strings.ToLower(q.Q))) {
			cards = append(cards, card)
		}
	}
	if q.Job != "" {
		jobs[q.Job] = true
	}
	for id := range jobs {
		label := "Job #" + id + " unavailable"
		jobID, _ := strconv.Atoi(id)
		if job := jobRecords[jobID]; job != nil {
			label = "Job #" + id
			if name := strings.TrimSpace(job.Name); name != "" {
				label = fmt.Sprintf("%s (#%s)", name, id)
			}
		}
		opts.Jobs = append(opts.Jobs, CatalogJobOption{ID: id, Label: label})
	}
	for f := range functions {
		opts.Functions = append(opts.Functions, f)
	}
	if q.Function != "" && !q.MissingFunction && !functions[q.Function] {
		opts.Functions = append(opts.Functions, q.Function)
	}
	sort.Slice(opts.Jobs, func(i, j int) bool { return opts.Jobs[i].Label < opts.Jobs[j].Label })
	sort.Strings(opts.Functions)
	sort.Slice(cards, func(i, j int) bool { return cards[i].Representative.ID > cards[j].Representative.ID })

	return cards, opts, digest(append(encoded, []byte(metadata.String())...)), nil
}
func viewCrashes(c *gin.Context) {
	// fn is a literal function name; dropdown selectors use a separate parameter.
	q := CatalogQuery{Q: c.Query("q"), Job: c.Query("job"), Status: c.Query("status"), Risk: c.Query("risk"), Function: c.Query("fn")}
	if params := c.Request.URL.Query(); params.Has("function") {
		selector := params.Get("function")
		q.MissingFunction = selector == "missing"
		q.Function = ""
		if !q.MissingFunction {
			q.Function = strings.TrimPrefix(selector, "fn:")
		}
	}
	cards, opts, rev, err := catalog(q)
	if err != nil {
		otherError(c, map[string]string{"alert": err.Error()})
		return
	}
	p, _ := strconv.Atoi(c.Query("p"))
	if p < 1 {
		p = 1
	}
	notice := ""
	if r := c.Query("rev"); r != "" && r != rev {
		p = 1
		notice = "Results changed. Showing the first page."
	}
	pages := (len(cards) + crashPageSize - 1) / crashPageSize
	if pages < 1 {
		pages = 1
	}
	if p > pages {
		p = pages
	}
	start := (p - 1) * crashPageSize
	end := start + crashPageSize
	if end > len(cards) {
		end = len(cards)
	}
	renderPage(c, http.StatusOK, "crashes_view", gin.H{"title": "Crashes", "cards": cards[start:end], "query": q, "options": opts, "revision": rev, "page": p, "pages": pages, "pageSize": crashPageSize, "notice": notice, "path": c.Request.URL.Path, "returnURL": c.Request.URL.RequestURI()})
}

type VerificationStatus struct{ State, Error string }

func loadVerificationStatus(crash *Crash) (VerificationStatus, error) {
	var complete bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM crashes WHERE jid=? AND sha256=? AND verified=1)`, crash.JobID, crash.SHA256).Scan(&complete); err != nil {
		return VerificationStatus{}, err
	}
	if complete {
		return VerificationStatus{State: "done"}, nil
	}
	key := fmt.Sprintf("verify:%d:%s", crash.JobID, crash.SHA256)
	var status VerificationStatus
	err := db.QueryRow(`SELECT state,error FROM crash_tasks WHERE task_key=? AND kind='verify'`, key).Scan(&status.State, &status.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return VerificationStatus{}, nil
	}
	if err != nil {
		return VerificationStatus{}, err
	}
	if status.State != "queued" && status.State != "running" && status.State != "failed" {
		return VerificationStatus{}, nil
	}
	return status, nil
}
