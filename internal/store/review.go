package store

import (
	"database/sql"
	"encoding/json"
	"github.com/YUKIKEDA/askbox/internal/investigation"
)

const reviewSchema = `
CREATE TABLE IF NOT EXISTS evidence(guide INTEGER REFERENCES guides ON DELETE CASCADE,name TEXT,sha TEXT,PRIMARY KEY(guide,name));
CREATE TABLE IF NOT EXISTS review(guide INTEGER PRIMARY KEY REFERENCES guides ON DELETE CASCADE,reason TEXT);
`

func track(tx *sql.Tx, g Guide) error {
	if _, err := tx.Exec("DELETE FROM evidence WHERE guide=?", g.ID); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM review WHERE guide=?", g.ID); err != nil {
		return err
	}
	var report struct {
		Code []investigation.Report `json:"code"`
	}
	var raw string
	err := tx.QueryRow("SELECT report FROM jobs WHERE question=? ORDER BY id DESC LIMIT 1", g.Source).Scan(&raw)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal([]byte(raw), &report); err != nil {
		return err
	}
	for _, repo := range report.Code {
		if len(repo.Hits) == 0 || repo.SHA == "" {
			continue
		}
		if _, err = tx.Exec("INSERT OR REPLACE INTO evidence VALUES(?,?,?)", g.ID, repo.Name, repo.SHA); err != nil {
			return err
		}
	}
	return nil
}
func (d DB) ReviewVersions(versions map[string]string) (bool, error) {
	changed := false
	err := d.transaction(func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT guide,name,sha FROM evidence WHERE guide NOT IN (SELECT guide FROM review)")
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		var ids []int64
		for rows.Next() {
			var id int64
			var name, sha string
			if err = rows.Scan(&id, &name, &sha); err != nil {
				return err
			}
			if versions[name] != sha {
				ids = append(ids, id)
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if _, err = tx.Exec("INSERT OR IGNORE INTO review VALUES(?,'根拠の版が変わったか取得できません')", id); err != nil {
				return err
			}
		}
		res, err := tx.Exec("INSERT OR IGNORE INTO review SELECT id,'確認期限を過ぎました' FROM guides WHERE julianday('now')-julianday(updated)>=90")
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		changed = len(ids) > 0 || n > 0
		return err
	})
	return changed, err
}
