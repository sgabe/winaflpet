package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"github.com/rs/xid"
	"strings"
	"time"
)

func digest(b []byte) string { hash := sha256.Sum256(b); return hex.EncodeToString(hash[:]) }
func validDigest(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && s == strings.ToLower(s)
}

const catalogSchema = `CREATE TABLE samples(jid INTEGER NOT NULL,hash TEXT NOT NULL,size INTEGER NOT NULL CHECK(size>=0),occurrences_unknown INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(jid,hash));
CREATE TABLE occurrences(jid INTEGER NOT NULL,source_id TEXT NOT NULL,hash TEXT NOT NULL,fuzzerid TEXT NOT NULL,path TEXT,observed TEXT,PRIMARY KEY(jid,source_id));
CREATE TABLE crash_tasks(task_key TEXT PRIMARY KEY,kind TEXT NOT NULL,jid INTEGER NOT NULL,cid INTEGER NOT NULL,operation TEXT NOT NULL,state TEXT NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,error TEXT NOT NULL DEFAULT '',due INTEGER NOT NULL DEFAULT 0);`

func checkCatalogVersion(con *sql.DB) error {
	var version int
	if err := con.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version != 1 {
		return errors.New("unsupported database version; start with a new data directory")
	}
	return nil
}
func (source *Job) recordCrashes(in []Crash) ([]Crash, error) {
	unlock := lockJob("catalog-write")
	defer unlock()
	j := newJob()
	j.GUID = source.GUID
	if err := j.LoadByGUID(); err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var added []Crash
	resolved := map[string]bool{}
	sizes := map[string]*int64{}
	for _, c := range in {
		hash := c.SHA256
		if !validDigest(hash) || c.Size == nil || *c.Size < 0 {
			return nil, errors.New("invalid sample metadata: lowercase SHA-256 and nonnegative size_bytes are required")
		}
		if previous, ok := sizes[hash]; ok && *previous != *c.Size {
			return nil, errors.New("conflicting batch sizes")
		}
		sizes[hash] = c.Size
		if !resolved[hash] {
			var size int64
			err = tx.QueryRow(`SELECT size FROM samples WHERE jid=? AND hash=?`, j.ID, hash).Scan(&size)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
			if err == nil && size != *c.Size {
				return nil, errors.New("conflicting sample sizes")
			}
			if _, err = tx.Exec(`INSERT INTO samples(jid,hash,size,occurrences_unknown) VALUES(?,?,?,?) ON CONFLICT(jid,hash) DO UPDATE SET occurrences_unknown=MAX(samples.occurrences_unknown,excluded.occurrences_unknown)`, j.ID, hash, *c.Size, c.SourceID == ""); err != nil {
				return nil, err
			}
			var id int
			err = tx.QueryRow(`SELECT id FROM crashes WHERE jid=? AND sha256=? ORDER BY id LIMIT 1`, j.ID, hash).Scan(&id)
			if err == sql.ErrNoRows {
				c.GUID = xid.New()
				r, err := tx.Exec(`INSERT INTO crashes(jid,guid,label,fuzzerid,bugid,mod,func,desc,imp,args,verified,sha256) VALUES(?,?,'',?,'','','','','',?,0,?)`, j.ID, c.GUID, c.FuzzerID, c.Args, hash)
				if err != nil {
					return nil, err
				}
				n, _ := r.LastInsertId()
				c.ID = int(n)
				c.JobID = j.ID
				added = append(added, c)
			} else if err != nil {
				return nil, err
			} else if _, err = tx.Exec(`UPDATE crashes SET args=? WHERE jid=? AND sha256=? AND args!=?`, c.Args, j.ID, hash, c.Args); err != nil {
				return nil, err
			}
			resolved[hash] = true
		} else if c.SourceID == "" {
			if _, err = tx.Exec(`UPDATE samples SET occurrences_unknown=1 WHERE jid=? AND hash=?`, j.ID, hash); err != nil {
				return nil, err
			}
		}

		if c.SourceID != "" {
			var old string
			err = tx.QueryRow(`SELECT hash FROM occurrences WHERE jid=? AND source_id=?`, j.ID, c.SourceID).Scan(&old)
			if err != nil && err != sql.ErrNoRows {
				return nil, err
			}
			if old != "" && old != hash {
				return nil, errors.New("source identity changed digest")
			}
			var observed any
			if c.ObservedAt != nil {
				observed = c.ObservedAt.UTC().Format(time.RFC3339Nano)
			}
			_, err = tx.Exec(`INSERT INTO occurrences(jid,source_id,hash,fuzzerid,path,observed) VALUES(?,?,?,?,?,?) ON CONFLICT(jid,source_id) DO UPDATE SET path=CASE WHEN excluded.path!='' THEN excluded.path ELSE occurrences.path END,observed=COALESCE(occurrences.observed,excluded.observed) WHERE (excluded.path!='' AND excluded.path IS NOT occurrences.path) OR (occurrences.observed IS NULL AND excluded.observed IS NOT NULL)`, j.ID, c.SourceID, hash, c.FuzzerID, c.SourcePath, observed)
			if err != nil {
				return nil, err
			}
		}
	}
	return added, tx.Commit()
}
