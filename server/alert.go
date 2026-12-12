package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"
)

type Alert struct {
	jobs sync.Map
}

func monitoredJob(guid xid.ID) (*Job, error) {
	j := newJob()
	j.GUID = guid
	if err := j.LoadByGUID(); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	// The status bits count running instances only. A start or stop may still be in progress.
	if j.Status == 0 {
		snapshot, err := j.snapshot()
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if snapshotStopped(snapshot) {
			pending, err := j.pendingStartIDs()
			if err != nil {
				return nil, err
			}
			if len(pending) == 0 {
				return nil, nil
			}
		}
	}
	return j, nil
}

func (a *Alert) enable(j *Job, m *mail.Address) error {
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	if _, active := a.jobs.LoadOrStore(j.GUID, true); active {
		return fmt.Errorf("Alerts are already enabled for job %s", j.Name)
	}
	go a.monitor(j.GUID, m, settings)
	return nil
}

func (a *Alert) monitor(guid xid.ID, m *mail.Address, settings Settings) {
	defer a.jobs.Delete(guid)
	ticker := time.NewTicker(time.Duration(settings.Interval) * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		updated, err := loadSettings()
		if err != nil {
			log.Println("Unable to refresh alert settings:", err)
		} else {
			settings = updated
		}
		ticker.Reset(time.Duration(settings.Interval) * time.Minute)
		j, err := monitoredJob(guid)
		if err != nil {
			log.Printf("Check alert for job %s: %v", guid, err)
			continue
		}
		if j == nil {
			return
		}
		crashes, err := j.collectCrashes(context.Background())
		if err != nil {
			log.Printf("Collect crashes for job %s: %v", guid, err)
		}

		if len(crashes) > 0 {
			host := settings.Host
			port := settings.Port
			username := settings.Username
			password := settings.Password

			addr := net.JoinHostPort(host, strconv.Itoa(port))
			auth := smtp.PlainAuth("", username, password, host)
			to := []string{m.Address}

			message := []byte(fmt.Sprintf("From: %s\r\n", username) +
				fmt.Sprintf("To: %s\r\n", m.Address) +
				fmt.Sprintf("Subject: WinAFL Pet found %d new crashes for job %s\r\n", len(crashes), j.Name) +
				"\r\n" +
				"WinAFL Pet has found the following crashes since the last check:\r\n\r\n")

			for _, crash := range crashes {
				filePath := strings.Split(crash.Args, "\\")
				fileName := filePath[len(filePath)-1]
				message = append(message, fmt.Sprintf("%s\r\n", fileName)...)
			}

			err := smtp.SendMail(addr, auth, username, to, message)
			if err != nil {
				log.Println(err)
			}
		}
	}
}
