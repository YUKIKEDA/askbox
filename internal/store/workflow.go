package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/google/uuid"
)

const workflowSchema = `
CREATE TABLE IF NOT EXISTS jobs(
 id INTEGER PRIMARY KEY AUTOINCREMENT, question INTEGER NOT NULL REFERENCES questions ON DELETE CASCADE,
 instruction TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'queued',stage TEXT NOT NULL DEFAULT '',
 lease TEXT NOT NULL DEFAULT '',deadline INTEGER NOT NULL DEFAULT 0,created TEXT NOT NULL,
 report TEXT NOT NULL DEFAULT '{}',attempts INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS detailed(job INTEGER PRIMARY KEY REFERENCES jobs ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS verdict(job INTEGER PRIMARY KEY REFERENCES jobs ON DELETE CASCADE, result TEXT NOT NULL,reason TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS jobs_question ON jobs(question,id);
CREATE UNIQUE INDEX IF NOT EXISTS pending_job ON jobs(question) WHERE status IN ('queued','running');
CREATE TABLE IF NOT EXISTS guidance(
 question INTEGER PRIMARY KEY REFERENCES questions ON DELETE CASCADE,
 revision TEXT NOT NULL,flow TEXT NOT NULL,path TEXT NOT NULL DEFAULT '[]',handoff INTEGER NOT NULL DEFAULT 0,approved TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS audit(id INTEGER PRIMARY KEY,question INTEGER,actor TEXT NOT NULL,action TEXT NOT NULL,created TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS assignments(question INTEGER PRIMARY KEY REFERENCES questions ON DELETE CASCADE,developer TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS notes(id INTEGER PRIMARY KEY,question INTEGER REFERENCES questions ON DELETE CASCADE,actor TEXT,body TEXT,created TEXT);
CREATE TABLE IF NOT EXISTS accepted(question INTEGER PRIMARY KEY REFERENCES questions ON DELETE CASCADE,answer INTEGER REFERENCES answers ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS guides(id INTEGER PRIMARY KEY,title TEXT NOT NULL,flow TEXT NOT NULL,updated TEXT NOT NULL,source INTEGER REFERENCES questions ON DELETE CASCADE);
CREATE TABLE IF NOT EXISTS transfers(token BLOB PRIMARY KEY,question INTEGER UNIQUE REFERENCES questions ON DELETE CASCADE,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS glossary(term TEXT PRIMARY KEY,meaning TEXT NOT NULL);
`

type Job struct {
	Detailed    bool            `json:"detailed,omitempty"`
	Estimate    int             `json:"estimate,omitempty"`
	ID          int64           `json:"id"`
	Question    int64           `json:"question"`
	Lease       string          `json:"-"`
	Status      string          `json:"status"`
	Stage       string          `json:"stage"`
	Created     string          `json:"created"`
	Instruction string          `json:"instruction,omitempty"`
	Report      json.RawMessage `json:"report,omitempty"`
}
type Guidance struct {
	Revision string             `json:"revision"`
	Flow     investigation.Flow `json:"flow"`
	Path     []int              `json:"path"`
	Handoff  bool               `json:"handoff"`
	Approved string             `json:"approved"`
}

var ErrConflict = errors.New("状態が変わりました。再読み込みしてください")

func audit(tx *sql.Tx, id int64, user, action string) error {
	_, err := tx.Exec("INSERT INTO audit(question,actor,action,created) VALUES(?,?,?,?)", id, user, action, now())
	return err
}
func enqueue(tx *sql.Tx, id int64, instruction string) error {
	r, err := tx.Exec("INSERT OR IGNORE INTO jobs(question,instruction,created) VALUES(?,?,?)", id, instruction, now())
	if err == nil {
		if n, _ := r.RowsAffected(); n == 0 {
			return ErrConflict
		}
	}
	return err
}
func (d DB) Claim() (Job, error) {
	j := Job{Lease: uuid.NewString()}
	t := time.Now().Unix()
	err := d.transaction(func(tx *sql.Tx) error {
		rows, err := tx.Query("UPDATE jobs SET status='failed',stage='中断回数の上限' WHERE status='running' AND deadline<=? AND attempts>=3 RETURNING question", t)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		var ids []int64
		for rows.Next() {
			var id int64
			if err = rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if err = event(tx, id, "investigation.failed"); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return j, err
	}
	err = d.QueryRow(`UPDATE jobs SET status='running',stage='過去の質問を検索',attempts=attempts+1,lease=?,deadline=?+900*(id IN (SELECT job FROM detailed))
 WHERE id=(SELECT id FROM jobs WHERE status='queued' OR (status='running' AND deadline<=?) ORDER BY EXISTS(SELECT 1 FROM assignments WHERE question=jobs.question) DESC,id LIMIT 1)
 RETURNING id,question,instruction,created,id IN (SELECT job FROM detailed)`, j.Lease, t+330, t).Scan(&j.ID, &j.Question, &j.Instruction, &j.Created, &j.Detailed)
	return j, err
}
func (d DB) Progress(j Job, stage string) bool {
	r, err := d.Exec("UPDATE jobs SET stage=? WHERE id=? AND lease=? AND status='running'", stage, j.ID, j.Lease)
	if err != nil {
		return false
	}
	n, _ := r.RowsAffected()
	return n == 1
}
func (d DB) Finish(j Job, report any, failed bool) error {
	raw, err := json.Marshal(report)
	if err != nil {
		return err
	}
	state, stage := "review", "担当者の確認待ち"
	if failed {
		state = "failed"
		stage = "担当者による調査が必要です"
	}
	return d.transaction(func(tx *sql.Tx) error {
		r, err := tx.Exec("UPDATE jobs SET status=?,stage=?,report=? WHERE id=? AND lease=? AND status='running'", state, stage, string(raw), j.ID, j.Lease)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return ErrConflict
		}
		if !failed {
			if used, e := publishCheck(tx, j, raw); used || e != nil {
				return e
			}
		}
		return event(tx, j.Question, "investigation."+state)
	})
}
func (d DB) Jobs(id int64, dev bool) ([]Job, error) {
	var estimate int
	if !dev {
		_ = d.QueryRow(`SELECT CASE WHEN count(*)>=5 THEN max(1,cast(avg(ms)/1000 as integer)) ELSE 0 END FROM (SELECT json_extract(report,'$.millis') ms FROM jobs WHERE status IN ('approve','review','reject') AND id NOT IN (SELECT job FROM detailed) AND json_extract(report,'$.millis')>0 ORDER BY id DESC LIMIT 50)`).Scan(&estimate)
	}
	query := "SELECT id,question,status,stage,created,id IN (SELECT job FROM detailed),instruction,report FROM jobs WHERE question=? ORDER BY id DESC LIMIT 10"
	if !dev {
		query = "SELECT id,question,status,stage,created,id IN (SELECT job FROM detailed),'','{}' FROM jobs WHERE question=? ORDER BY id DESC LIMIT 1"
	}
	rows, err := d.Query(query, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	jobs := []Job{}
	for rows.Next() {
		var j Job
		var raw string
		if err = rows.Scan(&j.ID, &j.Question, &j.Status, &j.Stage, &j.Created, &j.Detailed, &j.Instruction, &raw); err != nil {
			return nil, err
		}
		if dev {
			j.Report = json.RawMessage(raw)
		}
		if !j.Detailed {
			j.Estimate = estimate
		}
		jobs = append(jobs, j)
	}
	return jobs, rows.Err()
}

func cancelInvestigations(tx *sql.Tx, id int64) error {
	_, err := tx.Exec("UPDATE jobs SET status='cancelled' WHERE question=? AND status IN ('queued','running','review')", id)
	return err
}

type Action struct {
	Detailed bool               `json:"detailed,omitempty"`
	Flow     investigation.Flow `json:"flow"`
	Revision string             `json:"revision"`
	Path     []int              `json:"path"`
	Body     string             `json:"body"`
	Answer   int64              `json:"answer"`
	Job      int64              `json:"job"`
}

func (d DB) Apply(id int64, actor, owner, action string, in Action) error {
	return d.transaction(func(tx *sql.Tx) error {
		var mine, solved bool
		if err := tx.QueryRow("SELECT owner=?,solved FROM questions JOIN grants ON question=id WHERE id=?", Hash(owner), id).Scan(&mine, &solved); err != nil {
			return err
		}
		if actor == "" && (!mine || (action != "step" && action != "handoff" && action != "accept")) {
			return sql.ErrNoRows
		}
		if solved && action != "accept" {
			return ErrConflict
		}
		var err error
		switch action {
		case "retry":
			err = enqueue(tx, id, in.Body)
			if err == nil && in.Detailed {
				_, err = tx.Exec("INSERT INTO detailed SELECT id FROM jobs WHERE question=? AND status='queued'", id)
			}
		case "cancel":
			_, err = tx.Exec("UPDATE jobs SET status='cancelled',stage='担当者が確認します' WHERE question=? AND status IN ('queued','running')", id)
		case "assign":
			_, err = tx.Exec("INSERT OR REPLACE INTO assignments VALUES(?,?)", id, actor)
		case "note":
			if in.Body == "" {
				return ErrConflict
			}
			_, err = tx.Exec("INSERT INTO notes(question,actor,body,created) VALUES(?,?,?,?)", id, actor, in.Body, now())
		case "approve", "reject":
			r, e := tx.Exec("UPDATE jobs SET status=?,stage=? WHERE question=? AND id=? AND status IN ('review','failed') AND id=(SELECT max(id) FROM jobs WHERE question=?)", action, "担当者が確認しました", id, in.Job, id)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return ErrConflict
			}
			result := "reject"
			reason := ""
			if action == "approve" {
				var source string
				if e = tx.QueryRow("SELECT coalesce(json_extract(report,'$.draft.flow'),'null') FROM jobs WHERE id=?", in.Job).Scan(&source); e != nil {
					return e
				}
				result = "edited"
				var original investigation.Flow
				if json.Unmarshal([]byte(source), &original) == nil && sameFlow(original, in.Flow) {
					result = "unchanged"
				}
			} else {
				switch in.Body {
				case "根拠不足", "誤った手順", "対象違い", "公開不可", "その他":
					reason = in.Body
				default:
					reason = "未分類"
				}
			}
			if _, e = tx.Exec("INSERT INTO verdict VALUES(?,?,?)", in.Job, result, reason); e != nil {
				return e
			}
			if action == "reject" {
				break
			}
			if e = in.Flow.Validate(); e != nil {
				return e
			}
			flow, _ := json.Marshal(in.Flow)
			// Preserve the active snapshot until the owner has explicitly handed it off.
			r, e = tx.Exec(`INSERT INTO guidance(question,revision,flow,approved) VALUES(?,?,?,?)
 ON CONFLICT(question) DO UPDATE SET revision=excluded.revision,flow=excluded.flow,path='[]',approved=excluded.approved,handoff=0
 WHERE guidance.handoff=1 OR guidance.path='[]'`, id, uuid.NewString(), string(flow), actor)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n == 0 {
				return ErrConflict
			}
			err = event(tx, id, "guidance.published")
		case "step", "handoff":
			if !mine {
				return sql.ErrNoRows
			}
			var raw string
			if err = tx.QueryRow("SELECT flow FROM guidance WHERE question=? AND revision=? AND handoff=0", id, in.Revision).Scan(&raw); err != nil {
				return err
			}
			var f investigation.Flow
			if err = json.Unmarshal([]byte(raw), &f); err != nil {
				return err
			}
			if _, err = f.Trace(in.Path); err != nil {
				return err
			}
			if in.Path == nil {
				in.Path = []int{}
			}
			path, _ := json.Marshal(in.Path)
			_, err = tx.Exec("UPDATE guidance SET path=?,handoff=? WHERE question=?", string(path), action == "handoff", id)
			if err == nil && action == "handoff" {
				err = event(tx, id, "question.handoff")
			}
		case "accept":
			if in.Answer == 0 {
				_, err = tx.Exec("DELETE FROM accepted WHERE question=?", id)
				break
			}
			r, e := tx.Exec("INSERT OR REPLACE INTO accepted SELECT question,id FROM answers WHERE question=? AND id=?", id, in.Answer)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return ErrConflict
			}
			_, err = tx.Exec("UPDATE questions SET solved=1 WHERE id=?", id)
			if err == nil {
				err = cancelInvestigations(tx, id)
			}
			if err == nil && !solved {
				err = event(tx, id, "question.resolved")
			}
		default:
			return sql.ErrNoRows
		}
		if err != nil {
			return err
		}
		if actor == "" {
			actor = "質問者"
		}
		return audit(tx, id, actor, action)
	})
}
func (d DB) workflow(q *Question, dev bool) error {
	var err error
	if q.Mine || dev {
		q.Jobs, err = d.Jobs(q.ID, dev)
		if err != nil {
			return err
		}
		var g Guidance
		var flow, path string
		err = d.QueryRow("SELECT revision,flow,path,handoff,approved FROM guidance WHERE question=?", q.ID).Scan(&g.Revision, &flow, &path, &g.Handoff, &g.Approved)
		if err == nil {
			if err = json.Unmarshal([]byte(flow), &g.Flow); err != nil {
				return err
			}
			if err = json.Unmarshal([]byte(path), &g.Path); err != nil {
				return err
			}
			q.Guidance = &g
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if dev {
		if err = d.QueryRow("SELECT coalesce((SELECT developer FROM assignments WHERE question=?),'')", q.ID).Scan(&q.Assignee); err != nil {
			return err
		}
		rows, e := d.Query("SELECT actor||'　'||body FROM notes WHERE question=? ORDER BY id", q.ID)
		if e != nil {
			return e
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var n string
			if e = rows.Scan(&n); e != nil {
				return e
			}
			q.Notes = append(q.Notes, n)
		}
		return rows.Err()
	}
	return nil
}
