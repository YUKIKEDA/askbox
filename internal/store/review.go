package store

import (
	"database/sql"
	"encoding/json"
	"github.com/YUKIKEDA/askbox/internal/investigation"
)

const reviewSchema = `
CREATE TABLE IF NOT EXISTS evidence(guide INTEGER REFERENCES guides ON DELETE CASCADE,name TEXT,sha TEXT,PRIMARY KEY(guide,name));
CREATE TABLE IF NOT EXISTS reference_paths(guide INTEGER REFERENCES guides ON DELETE CASCADE,name TEXT,path TEXT,PRIMARY KEY(guide,name,path));
CREATE TABLE IF NOT EXISTS review(guide INTEGER PRIMARY KEY REFERENCES guides ON DELETE CASCADE,reason TEXT);
`

func track(tx *sql.Tx, g Guide) error {
	if _, err := tx.Exec("DELETE FROM reference_paths WHERE guide=?", g.ID); err != nil {
		return err
	}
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
		for _, hit := range repo.Hits {
			if hit.Line > 0 {
				if _, err = tx.Exec("INSERT OR IGNORE INTO reference_paths VALUES(?,?,?)", g.ID, repo.Name, hit.Path); err != nil {
					return err
				}
			}
		}
		if _, err = tx.Exec("INSERT OR REPLACE INTO evidence VALUES(?,?,?)", g.ID, repo.Name, repo.SHA); err != nil {
			return err
		}
	}
	return nil
}
func (d DB) ReviewVersions(versions map[string]string) (bool, error) {
	return d.ReviewImpact(versions, nil)
}

type EvidenceKey struct {
	Guide     int64
	Name, SHA string
}

func (d DB) References() (map[EvidenceKey][]string, error) {
	refs := map[EvidenceKey][]string{}
	rows, e := d.Query("SELECT guide,name,sha,path FROM evidence JOIN reference_paths USING(guide,name) WHERE guide NOT IN(SELECT guide FROM review)")
	if e != nil {
		return nil, e
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k EvidenceKey
		var path string
		if e = rows.Scan(&k.Guide, &k.Name, &k.SHA, &path); e != nil {
			return nil, e
		}
		refs[k] = append(refs[k], path)
	}
	return refs, rows.Err()
}
func (d DB) ReviewImpact(versions map[string]string, reasons map[EvidenceKey]string) (bool, error) {
	changed := false
	err := d.transaction(func(tx *sql.Tx) error {
		rows, err := tx.Query("SELECT guide,name,sha FROM evidence WHERE guide NOT IN (SELECT guide FROM review)")
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		ids := map[int64]string{}
		for rows.Next() {
			var id int64
			var name, sha string
			if err = rows.Scan(&id, &name, &sha); err != nil {
				return err
			}
			if versions[name] != sha {
				reason := reasons[EvidenceKey{id, name, sha}]
				if reason == "" {
					reason = "根拠の版が変わったか取得できません"
				}
				if ids[id] != "" {
					reason = "複数の根拠の版が変わりました"
				}
				ids[id] = reason
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		for id, reason := range ids {
			if _, err = tx.Exec("INSERT OR IGNORE INTO review VALUES(?,?)", id, reason); err != nil {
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
