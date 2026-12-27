//go:build windows

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const analysisTimeout = 30 * time.Minute

var errAnalysisBusy = errors.New("agent analysis busy; retry this operation later")

type analysisReceipt struct {
	Crash     Crash  `json:"crash"`
	Error     string `json:"error,omitempty"`
	ErrorKind string `json:"error_kind,omitempty"`
	Identity  string `json:"identity"`
}

func analysisErrorKind(err error) string {
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "deadline"
	}
	return ""
}

func (r analysisReceipt) analysisError() error {
	switch r.ErrorKind {
	case "canceled":
		return context.Canceled
	case "deadline":
		return context.DeadlineExceeded
	default:
		return errors.New(r.Error)
	}
}

type analysisManager struct {
	mu           sync.Mutex
	busy         bool
	flights      map[string]chan struct{}
	failedWrites map[string]analysisReceipt
}

var analyses analysisManager

func (m *analysisManager) run(ctx context.Context, j Job, c Crash, report string, execute func(context.Context, Crash, string) (Crash, error)) (Crash, error) {
	if err := c.validateRequest(report == ""); err != nil {
		return c, err
	}
	ctx, cancel := context.WithTimeout(ctx, analysisTimeout)
	defer cancel()
	key := j.GUID.String() + ":" + c.OperationID
	identity := c.SHA256
	sum := sha256.Sum256([]byte(key))
	filename := joinPath(j.AFLDir, j.Output, ".winaflpet-analysis", hex.EncodeToString(sum[:])+".json")
	for {
		m.mu.Lock()
		if report == "" {
			if receipt, ok := m.failedWrites[key]; ok {
				m.mu.Unlock()
				if receipt.Identity != identity {
					return c, errors.New("operation identity mismatch")
				}
				return receipt.Crash, receipt.analysisError()
			}
			data, e := os.ReadFile(filename)
			if e == nil {
				var r analysisReceipt
				e = json.Unmarshal(data, &r)
				m.mu.Unlock()
				if e != nil {
					return c, e
				}
				if r.Identity != identity {
					return c, errors.New("operation identity mismatch")
				}
				if r.Error != "" {
					return r.Crash, r.analysisError()
				}
				return r.Crash, nil
			}
			if !os.IsNotExist(e) {
				m.mu.Unlock()
				return c, e
			}
			if done := m.flights[key]; done != nil {
				m.mu.Unlock()
				select {
				case <-ctx.Done():
					return c, errors.New("request interrupted while operation outcome is pending")
				case <-done:
					continue
				}
			}
		}
		if m.busy {
			m.mu.Unlock()
			return c, errAnalysisBusy
		}
		m.busy = true
		if m.flights == nil {
			m.flights = make(map[string]chan struct{})
		}
		done := make(chan struct{})
		m.flights[key] = done
		m.mu.Unlock()
		result, e := c, ctx.Err()
		if e == nil {
			result.Args, e = c.resolvePathContext(ctx)
			if e == nil {
				e = ctx.Err()
			}
			if e == nil {
				result, e = execute(ctx, result, report)
			}
		}
		if report == "" {
			r := analysisReceipt{Crash: result, Identity: identity}
			if e != nil {
				r.Error = e.Error()
				r.ErrorKind = analysisErrorKind(e)
			}
			if pe := writeReceipt(filename, r); pe != nil {
				e = errors.Join(e, pe)
				m.mu.Lock()
				if m.failedWrites == nil {
					m.failedWrites = make(map[string]analysisReceipt)
				}
				r.Error = e.Error()
				r.ErrorKind = analysisErrorKind(e)
				m.failedWrites[key] = r
				m.mu.Unlock()
			}
		}
		m.mu.Lock()
		delete(m.flights, key)
		m.busy = false
		close(done)
		m.mu.Unlock()
		return result, e
	}
}
func writeReceipt(filename string, r analysisReceipt) error {
	if e := os.MkdirAll(filepath.Dir(filename), 0755); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(filename), ".receipt-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = json.NewEncoder(f).Encode(r)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		e = os.Rename(f.Name(), filename)
	}
	return e
}
