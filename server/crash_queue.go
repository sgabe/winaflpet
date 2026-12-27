package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mattn/go-sqlite3"
	"github.com/rs/xid"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"time"
)

var errAnalysisChanged = errors.New("Crash analysis changed while verification was running; retry manually")

func enqueueTask(kind string, jid, cid int, manual bool) error {
	key := fmt.Sprintf("%s:%d:%d", kind, jid, cid)
	if kind == "verify" {
		c := newCrash()
		c.ID = cid
		if err := c.Load(); err != nil {
			return err
		}
		if c.JobID != jid || !validDigest(c.SHA256) {
			return errors.New("invalid verification identity")
		}
		if c.Verified {
			return nil
		}
		var completed bool
		if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM crashes WHERE jid=? AND sha256=? AND verified=1)`, jid, c.SHA256).Scan(&completed); err != nil {
			return err
		}
		if completed {
			return nil
		}

		key = fmt.Sprintf("verify:%d:%s", jid, c.SHA256)
	}
	if kind == "verify" {
		// Restore missing verified analysis using the saved operation, even if its original annotation survives.
		result, err := db.Exec(`UPDATE crash_tasks SET cid=?,state='queued',attempts=0,error='',due=0 WHERE task_key=? AND state='done'`, cid, key)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 1 {
			return nil
		}
	}
	reset := 0
	if manual {
		reset = 1
	}
	_, err := db.Exec(`INSERT INTO crash_tasks(task_key,kind,jid,cid,operation,state) VALUES(?,?,?,?,?,'queued') ON CONFLICT(task_key) DO UPDATE SET cid=excluded.cid,state='queued',attempts=0,error=CASE WHEN excluded.kind='collect' THEN '' ELSE crash_tasks.error END,operation=excluded.operation,due=0 WHERE excluded.kind='collect' AND crash_tasks.state IN ('done','failed') AND crash_tasks.due<=strftime('%s','now') OR crash_tasks.state='failed' AND ?=1`, key, kind, jid, cid, xid.New().String(), reset)
	return err
}
func scheduleCatalog() error {
	rows, err := db.Query(`SELECT id FROM jobs`)
	if err != nil {
		return err
	}
	var ids []int
	for rows.Next() {
		var id int
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = enqueueTask("collect", id, 0, false); err != nil {
			return err
		}
	}
	crashes, err := allCrashes()
	if err != nil {
		return err
	}
	for _, crash := range crashes {
		if !crash.Verified {
			if err = enqueueTask("verify", crash.JobID, crash.ID, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// State transitions are idempotent and only SQLite lock contention is retried.
func persistQueueUpdate(query string, args ...any) error {
	for attempt := 0; attempt < 3; attempt++ {
		_, err := db.Exec(query, args...)
		if err == nil {
			return nil
		}
		var sqliteErr sqlite3.Error
		if !errors.As(err, &sqliteErr) || (sqliteErr.Code != sqlite3.ErrBusy && sqliteErr.Code != sqlite3.ErrLocked) || attempt == 2 {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}

// A single server process owns the durable queue. Claims are atomic across its workers.
func startCatalogWorkers() func() {
	ctx, cancel := context.WithCancel(context.Background())
	var workers sync.WaitGroup
	if err := persistQueueUpdate(`UPDATE crash_tasks SET state='queued' WHERE state='running'`); err != nil {
		cancel()
		panic(fmt.Errorf("recover crash queue: %w", err))
	}
	if err := scheduleCatalog(); err != nil {
		log.Printf("Schedule crash collection/verification: %v", err)
	}
	workers.Add(1)
	go func() {
		defer workers.Done()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := scheduleCatalog(); err != nil {
					log.Printf("Schedule crash collection/verification: %v", err)
				}
			}
		}
	}()
	for i := 0; i < 2; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				if ctx.Err() != nil {
					return
				}
				if runCatalogTask(ctx) {
					continue
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	}
	return func() { cancel(); workers.Wait() }
}
func runCatalogTask(ctx context.Context) bool {
	var key, kind, operation string
	var jid, cid, attempts int
	err := db.QueryRow(`UPDATE crash_tasks SET state='running',attempts=attempts+1 WHERE task_key=(SELECT task_key FROM crash_tasks WHERE state='queued' AND due<=? ORDER BY due,task_key LIMIT 1) AND state='queued' RETURNING task_key,kind,jid,cid,operation,attempts`, time.Now().Unix()).Scan(&key, &kind, &jid, &cid, &operation, &attempts)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("Claim crash task: %v", err)
		}
		return false
	}
	if kind == "verify" {
		hash := strings.TrimPrefix(key, fmt.Sprintf("verify:%d:", jid))
		current := newCrash()
		current.ID = cid
		err = current.Load()
		if !validDigest(hash) {
			err = errors.New("invalid verification task identity")
		} else if err == nil && (current.JobID != jid || current.SHA256 != hash) {
			err = errors.New("verification annotation identity mismatch")
		}
		if errors.Is(err, sql.ErrNoRows) {
			if validDigest(hash) {
				err = db.QueryRow(`SELECT id FROM crashes WHERE jid=? AND sha256=? ORDER BY id LIMIT 1`, jid, hash).Scan(&cid)
				if err == nil {
					err = persistQueueUpdate(`UPDATE crash_tasks SET cid=? WHERE task_key=? AND operation=?`, cid, key, operation)
					current = newCrash()
					current.ID = cid
					if err == nil {
						err = current.Load()
					}
				}
			}
		}
	}
	if err == nil {

		if kind == "collect" {
			j := newJob()
			j.ID = jid
			err = j.Load()
			if err == nil {
				_, err = j.collectCrashes(ctx)
			}
			if err == nil {
				var all []*Crash
				all, err = allCrashes()
				for _, c := range all {
					if c.JobID == jid && !c.Verified {
						if enqueueErr := enqueueTask("verify", jid, c.ID, false); enqueueErr != nil {
							err = enqueueErr
							break
						}
					}
				}
			}
		} else {
			c := newCrash()
			c.ID = cid
			err = c.Load()
			if err == nil {
				var completed bool
				if checkErr := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM crashes WHERE jid=? AND sha256=? AND verified=1)`, c.JobID, c.SHA256).Scan(&completed); checkErr != nil {
					err = checkErr
				} else if completed {
					c.Verified = true
				}
			}
			if err == nil && !c.Verified {
				c.OperationID = operation
				before := *c
				var body []byte
				body, err = c.requestAgent(ctx, "verify", verificationTimeout)
				if err == nil {
					var result struct {
						Crash
						BugID *string `json:"bugid"`
						Error string  `json:"error"`
					}
					err = json.Unmarshal(body, &result)
					if err == nil && result.Error != "" {
						err = errors.New(result.Error)
					}
					if err == nil && result.BugID == nil {
						err = errors.New("The agent returned a verification result without a non-null string bugid field.")
					}
					if err == nil {
						var updated sql.Result
						if before.BugID != "" || before.Module != "" || before.Function != "" || before.Description != "" || before.Impact != "" {
							updated, err = db.Exec(`INSERT INTO crashes(jid,guid,label,fuzzerid,bugid,mod,func,desc,imp,args,verified,sha256) SELECT jid,?,label,fuzzerid,?,?,?,?,?,args,1,sha256 FROM crashes WHERE id=? AND verified=0 AND bugid=? AND mod=? AND func=? AND desc=? AND imp=? AND args=? AND sha256=? AND EXISTS(SELECT 1 FROM crash_tasks WHERE task_key=? AND operation=? AND state='running')`, xid.New().String(), strings.TrimSpace(*result.BugID), result.Module, result.Function, result.Description, result.Impact, cid, before.BugID, before.Module, before.Function, before.Description, before.Impact, before.Args, before.SHA256, key, operation)
						} else {
							updated, err = db.Exec(`UPDATE crashes SET bugid=?,mod=?,func=?,desc=?,imp=?,verified=1 WHERE id=? AND verified=0 AND bugid=? AND mod=? AND func=? AND desc=? AND imp=? AND args=? AND sha256=? AND EXISTS(SELECT 1 FROM crash_tasks WHERE task_key=? AND operation=? AND state='running')`, strings.TrimSpace(*result.BugID), result.Module, result.Function, result.Description, result.Impact, cid, before.BugID, before.Module, before.Function, before.Description, before.Impact, before.Args, before.SHA256, key, operation)
						}
						if err == nil {
							affected, checkErr := updated.RowsAffected()
							if checkErr != nil {
								err = checkErr
							} else if affected != 1 {
								err = errAnalysisChanged
							}
						}
					}
				}
			}
		}
	}

	busy := false
	state, message := "done", ""
	due := int64(0)
	if err != nil {
		state, message = "failed", err.Error()
		due = time.Now().Add(time.Minute).Unix()
		var remote *agentHTTPError
		remoteError := errors.As(err, &remote)
		busy = remoteError && remote.Code == 409
		var networkError net.Error
		uncertain := errors.As(err, &networkError) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF)
		retry := busy || (kind == "verify" && uncertain && attempts < 3) || (kind == "collect" && !errors.Is(err, errAnalysisChanged) && (!remoteError || remote.Code == 408 || remote.Code == 429 || remote.Code >= 500) && attempts < 3)
		if retry {
			state = "queued"
			due = time.Now().Add(time.Duration(attempts) * 10 * time.Second).Unix()
		}
	}

	if persistErr := persistQueueUpdate(`UPDATE crash_tasks SET state=?,error=CASE WHEN ?='queued' THEN error ELSE ? END,due=?,attempts=attempts-?,operation=? WHERE task_key=? AND operation=? AND state='running'`, state, state, message, due, busy, operation, key, operation); persistErr != nil {
		log.Printf("Persist crash task %s outcome; restart server to recover claim: %v", key, persistErr)
	}
	return true
}
