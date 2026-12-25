package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"strings"
)

const knowledgeSchema = reviewSchema + `
CREATE TABLE IF NOT EXISTS membership(team TEXT,member TEXT REFERENCES users(name) ON DELETE CASCADE,PRIMARY KEY(team,member));
CREATE VIEW IF NOT EXISTS scoped AS SELECT question,developer FROM assignments UNION SELECT a.question,b.member FROM assignments a JOIN membership m ON a.developer=m.member JOIN membership b ON m.team=b.team;
CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS guide_history(id INTEGER PRIMARY KEY,guide INTEGER REFERENCES guides ON DELETE CASCADE,flow TEXT,title TEXT,updated TEXT);
CREATE TABLE IF NOT EXISTS retired(guide INTEGER PRIMARY KEY REFERENCES guides ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS read_receipts(who BLOB NOT NULL,question INTEGER REFERENCES questions ON DELETE CASCADE,seen INTEGER NOT NULL,PRIMARY KEY(who,question));
`

type Settings struct {
	ShareFiles   bool          `json:"shareFiles"`
	Groups       string        `json:"groups,omitempty"`
	Limits       []SystemLimit `json:"limits,omitempty"`
	Response     string        `json:"response"`
	Muted        []string      `json:"muted"`
	GroupSeconds int           `json:"groupSeconds"`
	Retention    Retention     `json:"retention"`
	Name         string        `json:"name"`
	Dept         string        `json:"dept"`
	Public       string        `json:"public"`
	Reuse        bool          `json:"reuse"`
	Level        int           `json:"level"`
	Rules        string        `json:"rules,omitempty"`
	Restricted   bool          `json:"restricted"`
}

func (d DB) Settings() (Settings, error) {
	s := Settings{Retention: Retention{Images: 365, Videos: 90, Documents: 180, Reports: 365, Audit: 365}, Level: 1, Name: "required", Dept: "optional", Public: "choice"}
	var raw string
	err := d.QueryRow("SELECT value FROM settings WHERE key='policy'").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal([]byte(raw), &s)
	}
	if err != nil {
		return s, err
	}
	err = d.QueryRow("SELECT coalesce(group_concat(line,char(10)),'') FROM (SELECT team||'|'||group_concat(member,'|' ORDER BY member) line FROM membership GROUP BY team ORDER BY team)").Scan(&s.Groups)
	return s, err
}
func (d DB) SaveSettings(s Settings, actor string) error {
	if s.GroupSeconds < 0 || s.GroupSeconds > 3600 || !s.Retention.Valid() || s.Level < 0 || s.Level > 4 {
		return ErrConflict
	}
	if len(s.Limits) > 100 || len(s.Response) > 360 {
		return ErrConflict
	}
	for i, rule := range s.Limits {
		keyword := strings.TrimSpace(rule.Keyword)
		if keyword == "" || rule.Level < 0 || rule.Level > 4 {
			return ErrConflict
		}
		s.Limits[i].Keyword = keyword
	}
	s.Reuse = s.Level >= 2
	for _, v := range []string{s.Name, s.Dept} {
		if v != "required" && v != "optional" && v != "hidden" {
			return ErrConflict
		}
	}
	if s.Public != "choice" && s.Public != "private" {
		return ErrConflict
	}
	groups := strings.TrimSpace(s.Groups)
	s.Groups = ""
	raw, _ := json.Marshal(s)
	return d.transaction(func(tx *sql.Tx) error {
		if !s.ShareFiles || s.Public == "private" {
			if _, e := tx.Exec("DELETE FROM published_files"); e != nil {
				return e
			}
		}
		if _, e := tx.Exec("DELETE FROM membership"); e != nil {
			return e
		}
		if groups != "" {
			for _, line := range strings.Split(groups, "\n") {
				fields := strings.Split(strings.TrimSpace(line), "|")
				if len(fields) < 2 || fields[0] == "" {
					return ErrConflict
				}
				for _, member := range fields[1:] {
					if _, e := tx.Exec("INSERT INTO membership VALUES(?,?)", fields[0], strings.TrimSpace(member)); e != nil {
						return ErrConflict
					}
				}
			}
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO settings VALUES('policy',?)", string(raw)); err != nil {
			return err
		}
		if s.Restricted {
			if _, err := tx.Exec(suppressShared); err != nil {
				return err
			}
		}
		return audit(tx, 0, actor, "policy")
	})
}

type Guide struct {
	Review  string             `json:"review,omitempty"`
	ID      int64              `json:"id"`
	Title   string             `json:"title"`
	Flow    investigation.Flow `json:"flow"`
	Updated string             `json:"updated"`
	Retired bool               `json:"retired"`
	Source  int64              `json:"source,omitempty"`
}

func (d DB) Guides(dev bool) ([]Guide, error) {
	rows, err := d.Query(`SELECT id,title,flow,updated,source,id IN(SELECT guide FROM retired),coalesce((SELECT reason FROM review WHERE guide=guides.id),'') FROM guides WHERE ? OR id NOT IN (SELECT guide FROM retired) ORDER BY updated DESC`, dev)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	guides := []Guide{}
	for rows.Next() {
		var g Guide
		var raw string
		if err = rows.Scan(&g.ID, &g.Title, &raw, &g.Updated, &g.Source, &g.Retired, &g.Review); err != nil {
			return nil, err
		}
		if !dev {
			g.Source = 0
		}
		if err = json.Unmarshal([]byte(raw), &g.Flow); err != nil {
			return nil, err
		}
		guides = append(guides, g)
	}
	return guides, rows.Err()
}
func (d DB) PublishGuide(g Guide, actor string) error {
	g.Title = strings.TrimSpace(g.Title)
	if g.Title == "" || g.Flow.Validate() != nil {
		return investigation.ErrFlow
	}
	raw, _ := json.Marshal(g.Flow)
	return d.transaction(func(tx *sql.Tx) error {
		var solved bool
		if err := tx.QueryRow("SELECT solved FROM questions WHERE id=?", g.Source).Scan(&solved); err != nil {
			return err
		}
		if !solved && !g.Retired {
			return ErrConflict
		}
		if g.ID == 0 {
			res, err := tx.Exec("INSERT INTO guides(title,flow,updated,source) VALUES(?,?,?,?)", g.Title, string(raw), now(), g.Source)
			if err != nil {
				return err
			}
			g.ID, err = res.LastInsertId()
			if err != nil {
				return err
			}
		} else {
			r, err := tx.Exec("INSERT INTO guide_history(guide,flow,title,updated) SELECT id,flow,title,updated FROM guides WHERE id=? AND updated=?", g.ID, g.Updated)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return ErrConflict
			}
			if _, err = tx.Exec("UPDATE guides SET title=?,flow=?,updated=?,source=? WHERE id=?", g.Title, string(raw), now(), g.Source, g.ID); err != nil {
				return err
			}
		}
		if g.Retired {
			if _, err := tx.Exec("INSERT OR IGNORE INTO retired VALUES(?)", g.ID); err != nil {
				return err
			}
		} else if _, err := tx.Exec("DELETE FROM retired WHERE guide=?", g.ID); err != nil {
			return err
		}
		if !g.Retired {
			if err := track(tx, g); err != nil {
				return err
			}
		}
		return audit(tx, g.Source, actor, "guide.publish")
	})
}
func (d DB) Reuse(j Job, body string) (bool, error) {
	if body == "" || j.Instruction != "" {
		return false, nil
	}
	s, err := d.Settings()
	if err != nil || s.AllowedLevel(body) < 2 || !s.Reuse {
		return false, err
	}
	used := false
	err = d.transaction(func(tx *sql.Tx) error {
		// Exact match only: never publish a model's free-form draft by similarity.
		var raw string
		err := tx.QueryRow(`SELECT flow FROM guides WHERE title=? AND id NOT IN(SELECT guide FROM review) AND source IN (SELECT id FROM questions WHERE solved=1) AND id NOT IN (SELECT guide FROM retired)
 AND julianday('now')-julianday(updated)<90 AND NOT EXISTS(SELECT 1 FROM attachments WHERE question=?)
 AND NOT EXISTS(SELECT 1 FROM guidance WHERE question=?) ORDER BY updated DESC LIMIT 1`, body, j.Question, j.Question).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		r, err := tx.Exec("UPDATE jobs SET status='approve',stage='承認済みの案内を再利用' WHERE id=? AND status='running' AND lease=?", j.ID, j.Lease)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return ErrConflict
		}
		if _, err = tx.Exec("INSERT INTO guidance(question,flow,revision,approved) VALUES(?,?,?,?)", j.Question, raw, j.Lease, "登録済みの操作ガイド"); err != nil {
			return err
		}
		used = true
		return event(tx, j.Question, "guidance.published")
	})
	return used, err
}
func (d DB) Terms() (map[string]string, error) {
	rows, err := d.Query("SELECT term,meaning FROM glossary")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err = rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}
func (d DB) Expand(text string) string {
	terms, _ := d.Terms()
	expanded := text
	for k, v := range terms {
		if strings.Contains(text, k) {
			expanded += " " + v
		}
	}
	return expanded
}
