package store

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Schedule struct {
	IncludeConfig bool     `yaml:"include_config"`
	Keys          []string `yaml:"environment"`
	Sealed        []byte   `yaml:"-"`
	Directory     string   `yaml:"directory"`
	Hours         int      `yaml:"hours"`
	Keep          int      `yaml:"keep"`
}

func (s Schedule) Valid() bool {
	return (s.Directory == "" && s.Hours == 0 && s.Keep == 0 && !s.IncludeConfig && len(s.Keys) == 0) || s.Directory != "" && s.Keep >= 2 && s.Keep <= 365 && s.Hours >= 1 && s.Hours <= 8760
}

const stamp = "20060102T150405.000000000Z"

var installationID = regexp.MustCompile("^[a-f0-9]{32}$")

// Rotate only our own completed snapshots. Unrelated entries are never candidates.
func (d DB) Rotate(dir string, keep int) (string, error) { return d.rotate(dir, keep, nil) }
func (d DB) rotate(dir string, keep int, sealed []byte) (string, error) {
	var installation string
	if keep < 2 || keep > 365 || d.QueryRow("SELECT value FROM settings WHERE key='installation'").Scan(&installation) != nil || !installationID.MatchString(installation) {
		return "", errors.New("invalid backup policy")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", e
	}
	prefix := "askbox-" + installation + "-"
	target := filepath.Join(dir, prefix+time.Now().UTC().Format(stamp))
	if e := d.BackupWithConfig(target, sealed); e != nil {
		return "", e
	}
	entries, e := os.ReadDir(dir)
	if e != nil {
		return target, e
	}
	var previous []string
	for _, item := range entries {
		suffix, ok := strings.CutPrefix(item.Name(), prefix)
		if !item.IsDir() || !ok {
			continue
		}
		if _, e = time.Parse(stamp, suffix); e != nil {
			continue
		}
		name := filepath.Join(dir, item.Name())
		if name >= target {
			continue
		}
		if st, err := os.Lstat(filepath.Join(name, "manifest.json")); err == nil && st.Mode().IsRegular() {
			previous = append(previous, name)
		}
	}
	for len(previous) >= keep {
		if e = os.RemoveAll(previous[0]); e != nil {
			return target, e
		}
		previous = previous[1:]
	}
	return target, nil
}
func (d DB) ScheduleBackups(ctx context.Context, s Schedule) {
	if !s.Valid() || s.Directory == "" {
		return
	}
	interval := time.Duration(s.Hours) * time.Hour
	for ctx.Err() == nil {
		var last string
		_ = d.QueryRow("SELECT created FROM audit WHERE action='backup.ok' ORDER BY id DESC LIMIT 1").Scan(&last)
		at, _ := time.Parse(time.RFC3339Nano, last)
		delay := time.Until(at.Add(interval))
		if delay <= 0 || delay > interval {
			status := "backup.ok"
			delay = interval
			if _, e := d.rotate(s.Directory, s.Keep, s.Sealed); e != nil {
				status = "backup.failed"
				delay = 15 * time.Minute
				log.Print("scheduled backup failed")
			}
			if _, e := d.Exec("INSERT INTO audit(question,actor,action,created) VALUES(0,'Askbox',?,?)", status, now()); e != nil {
				log.Print("backup audit failed")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}
