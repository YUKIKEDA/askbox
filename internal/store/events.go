package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"log"
	"os"
	"path/filepath"
	"time"
)

type Event struct {
	Version  int    `json:"schema_version"`
	ID       string `json:"event_id"`
	Kind     string `json:"event"`
	Question int64  `json:"question_id"`
	Created  string `json:"created_at"`
}

// Only developer-directed events may cross the shared folder boundary.
const pending = " FROM events WHERE exported=0 AND kind IN " + developerKinds

func (d DB) Pending() (int, error) {
	var n int
	err := d.QueryRow("SELECT count(*)" + pending).Scan(&n)
	return n, err
}
func (d DB) ExportOne(dir string) (bool, error) {
	e := Event{Version: 1}
	err := d.QueryRow("SELECT id,kind,question,created"+pending+" ORDER BY rowid LIMIT 1").Scan(&e.ID, &e.Kind, &e.Question, &e.Created)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = writeEvent(dir, e); err != nil {
		_, _ = d.Exec("INSERT INTO output_failures VALUES(?,1,?) ON CONFLICT(event) DO UPDATE SET attempts=attempts+1,last=excluded.last", e.ID, now())
		return false, err
	}
	if _, err = d.Exec("DELETE FROM output_failures WHERE event=?", e.ID); err != nil {
		return false, err
	}
	_, err = d.Exec("UPDATE events SET exported=1 WHERE id=?", e.ID)
	return err == nil, err
}
func writeEvent(dir string, e Event) error {
	if dir == "" || uuid.Validate(e.ID) != nil {
		return errors.New("invalid notification destination or ID")
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	target := filepath.Join(dir, e.ID+".json")
	if old, err := os.ReadFile(target); err == nil {
		if bytes.Equal(data, old) {
			return nil
		}
		return fmt.Errorf("notification ID conflict: %s", e.ID)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// A missing sync root must not silently become a local directory.
	f, err := os.CreateTemp(dir, ".askbox-*.part")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), target)
}
func (d DB) Export(ctx context.Context, dir string) {
	var nextCheck time.Time
	delay := time.Second
	for ctx.Err() == nil {
		if time.Now().After(nextCheck) {
			if _, err := d.Receive(dir); err != nil {
				log.Print("notification receipts unavailable")
			}
			nextCheck = time.Now().Add(time.Minute)
		}
		ok, err := d.ExportOne(dir)
		if err != nil {
			log.Printf("notification output: %v", err)
			delay = min(delay*2, time.Minute)
		} else {
			delay = time.Second
		}
		if ok {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
