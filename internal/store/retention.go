package store

import (
	"context"
	"database/sql"
	"log"
	"path/filepath"
	"strings"
	"time"
)

type Retention struct {
	Enabled   bool `json:"enabled"`
	Images    int  `json:"images"`
	Videos    int  `json:"videos"`
	Documents int  `json:"documents"`
	Reports   int  `json:"reports"`
	Audit     int  `json:"audit"`
}

func (r Retention) Valid() bool {
	for _, days := range []int{r.Images, r.Videos, r.Documents, r.Reports, r.Audit} {
		if days < 0 || days > 36500 {
			return false
		}
	}
	return true
}
func (d DB) Expire() error {
	return d.transaction(func(tx *sql.Tx) error {
		for _, table := range []string{"sessions", "transfers", "subscriptions"} {
			if _, err := tx.Exec("DELETE FROM " + table + " WHERE expires<=unixepoch()"); err != nil {
				return err
			}
		}
		var enabled bool
		var reports, audits, images, videos, docs int
		err := tx.QueryRow(`SELECT coalesce(json_extract(value,'$.retention.enabled'),0),coalesce(json_extract(value,'$.retention.reports'),0),coalesce(json_extract(value,'$.retention.audit'),0),coalesce(json_extract(value,'$.retention.images'),0),coalesce(json_extract(value,'$.retention.videos'),0),coalesce(json_extract(value,'$.retention.documents'),0) FROM settings WHERE key='policy'`).Scan(&enabled, &reports, &audits, &images, &videos, &docs)
		if err == sql.ErrNoRows || !enabled && err == nil {
			return nil
		}
		if err != nil {
			return err
		}
		if audits > 0 {
			if _, err = tx.Exec("DELETE FROM audit WHERE julianday(created)<julianday('now')-?", audits); err != nil {
				return err
			}
		}
		const age = `(SELECT julianday('now')-max(julianday(created)) FROM events WHERE question=q.id AND kind='question.resolved')`
		if reports > 0 {
			if _, err = tx.Exec("DELETE FROM jobs WHERE question IN(SELECT q.id FROM questions q WHERE solved AND "+age+">=?)", reports); err != nil {
				return err
			}
		}
		rows, err := tx.Query("SELECT a.id,a.name,a.question,coalesce(" + age + ",0) FROM attachments a JOIN questions q ON q.id=a.question WHERE q.solved")
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		targets := map[string]int64{}
		for rows.Next() {
			var id, name string
			var q int64
			var days float64
			if err = rows.Scan(&id, &name, &q, &days); err != nil {
				return err
			}
			limit := docs
			switch strings.ToLower(filepath.Ext(name)) {
			case ".png", ".jpg", ".jpeg", ".webp":
				limit = images
			case ".webm", ".mov", ".mp4":
				limit = videos
			}
			if limit > 0 && days >= float64(limit) {
				targets[id] = q
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		for id, q := range targets {
			if _, err = tx.Exec("INSERT OR IGNORE INTO purge VALUES(?)", id); err != nil {
				return err
			}
			if _, err = tx.Exec("DELETE FROM attachments WHERE id=?", id); err != nil {
				return err
			}
			if _, err = tx.Exec("DELETE FROM jobs WHERE question=?", q); err != nil {
				return err
			}
			if err = audit(tx, q, "Askbox", "retention.file"); err != nil {
				return err
			}
		}
		return nil
	})
}
func (d DB) Maintain(ctx context.Context) {
	for ctx.Err() == nil {
		if err := d.Expire(); err != nil {
			log.Printf("retention: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
