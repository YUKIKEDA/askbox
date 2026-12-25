package store

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type DB struct {
	*sql.DB
	Dir string
}
type File struct {
	Shared bool   `json:"shared,omitempty"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	Type   string `json:"type"`
}
type Question struct {
	JobStatus     string    `json:"jobStatus,omitempty"`
	Stage         string    `json:"stage,omitempty"`
	HasDraft      bool      `json:"hasDraft,omitempty"`
	WaitingReply  bool      `json:"waitingReply,omitempty"`
	AnswerCount   int       `json:"answerCount"`
	Review        bool      `json:"review,omitempty"`
	Status        string    `json:"status,omitempty"`
	Clarification string    `json:"clarification,omitempty"`
	Jobs          []Job     `json:"jobs,omitempty"`
	Guidance      *Guidance `json:"guidance,omitempty"`
	Assignee      string    `json:"assignee,omitempty"`
	Notes         []string  `json:"notes,omitempty"`
	ID            int64     `json:"id"`
	Title         string    `json:"title"`
	Body          string    `json:"body"`
	Name          string    `json:"name"`
	Department    string    `json:"department"`
	Created       string    `json:"created"`
	Public        bool      `json:"public"`
	Mine          bool      `json:"mine"`
	Solved        bool      `json:"solved"`
	Answers       []Answer  `json:"answers"`
	Files         []File    `json:"files"`
}
type Answer struct {
	ID       int64  `json:"id"`
	Accepted bool   `json:"accepted"`
	Name     string `json:"name"`
	Body     string `json:"body"`
	Created  string `json:"created"`
}

const schema = `
PRAGMA foreign_keys=ON;
PRAGMA busy_timeout=5000;
PRAGMA journal_mode=WAL;
CREATE TABLE IF NOT EXISTS users(name TEXT PRIMARY KEY,password BLOB NOT NULL,admin INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS sessions(token BLOB PRIMARY KEY,name TEXT NOT NULL REFERENCES users,expires INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS questions(id INTEGER PRIMARY KEY AUTOINCREMENT,title TEXT NOT NULL,body TEXT NOT NULL,name TEXT NOT NULL,department TEXT NOT NULL,created TEXT NOT NULL,public INTEGER NOT NULL,solved INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS grants(question INTEGER PRIMARY KEY REFERENCES questions ON DELETE CASCADE,owner BLOB NOT NULL);
CREATE INDEX IF NOT EXISTS by_owner ON grants(owner);
CREATE TABLE IF NOT EXISTS attachments(id TEXT PRIMARY KEY,question INTEGER NOT NULL REFERENCES questions ON DELETE CASCADE,name TEXT NOT NULL,size INTEGER NOT NULL,type TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS file_question ON attachments(question);
CREATE TABLE IF NOT EXISTS answers(id INTEGER PRIMARY KEY,question INTEGER NOT NULL REFERENCES questions ON DELETE CASCADE,name TEXT NOT NULL,body TEXT NOT NULL,created TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS published_files(file TEXT PRIMARY KEY REFERENCES attachments ON DELETE CASCADE);
CREATE VIEW IF NOT EXISTS public_files AS SELECT file FROM published_files JOIN attachments a ON a.id=file JOIN questions q ON q.id=a.question WHERE q.public=1 AND EXISTS(SELECT 1 FROM settings WHERE key='policy' AND json_extract(value,'$.shareFiles')=1 AND json_extract(value,'$.public')='choice');
CREATE INDEX IF NOT EXISTS by_question ON answers(question);
CREATE VIRTUAL TABLE IF NOT EXISTS search USING fts5(content,tokenize='trigram');
CREATE TABLE IF NOT EXISTS events(id TEXT PRIMARY KEY,kind TEXT NOT NULL,question INTEGER NOT NULL REFERENCES questions ON DELETE CASCADE,created TEXT NOT NULL,exported INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS pending ON events(exported,created);
 ` + workflowSchema + knowledgeSchema + deliverySchema + manageSchema + deletionSchema + alertSchema + `PRAGMA user_version=3;`

func Open(dir string) (DB, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return DB{}, err
	}
	d, err := sql.Open("sqlite", filepath.Join(dir, "askbox.db"))
	if err != nil {
		return DB{}, err
	}
	d.SetMaxOpenConns(1)
	if _, err = d.Exec(schema); err != nil {
		_ = d.Close()
		return DB{}, err
	}
	return DB{d, filepath.Join(dir, "attachments")}, nil
}
func Hash(s string) []byte { sum := sha256.Sum256([]byte(s)); return sum[:] }
func now() string          { return time.Now().UTC().Format(time.RFC3339Nano) }
func (d DB) transaction(fn func(*sql.Tx) error) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}
func (d DB) Create(q Question, owner string) (int64, error) {
	var id int64
	err := d.transaction(func(tx *sql.Tx) error {
		title := []rune(strings.SplitN(q.Body, "\n", 2)[0])
		if len(title) == 0 {
			title = []rune("添付資料についての問い合わせ")
		}
		if len(title) > 44 {
			title = append(title[:44], '…')
		}
		r, err := tx.Exec("INSERT INTO questions(title,body,name,department,created,public) VALUES(?,?,?,?,?,?)", string(title), q.Body, q.Name, q.Department, now(), q.Public)
		if err != nil {
			return err
		}
		id, err = r.LastInsertId()
		if err != nil {
			return err
		}
		for _, f := range q.Files {
			if _, err = tx.Exec("INSERT INTO attachments VALUES(?,?,?,?,?)", f.ID, id, f.Name, f.Size, f.Type); err != nil {
				return err
			}
			if q.Public && f.Shared {
				if _, err = tx.Exec("INSERT INTO published_files SELECT ? FROM settings WHERE key='policy' AND json_extract(value,'$.shareFiles')=1 AND json_extract(value,'$.public')='choice'", f.ID); err != nil {
					return err
				}
			}
		}
		if _, err = tx.Exec("INSERT INTO grants VALUES(?,?)", id, Hash(owner)); err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO search(rowid,content) VALUES(?,?)", id, strings.Join([]string{q.Body, q.Name, q.Department}, "\n")); err != nil {
			return err
		}
		if err = enqueue(tx, id, ""); err != nil {
			return err
		}
		return event(tx, id, "question.created")
	})
	return id, err
}
func (d DB) List(owner string, dev bool, term string, id int64) ([]Question, error) {
	return d.ReadQuestions(owner, dev, term, id, false, "")
}
func (d DB) ReadQuestions(owner string, dev bool, term string, id int64, overview bool, assigned string) ([]Question, error) {
	cond := ""
	args := []any{overview, dev, dev, dev, dev, dev, dev, dev, dev, dev, Hash(owner), dev, id, id}
	if assigned != "" {
		cond = " AND q.id IN (SELECT question FROM scoped WHERE developer=?)"
		args = append(args, assigned)
	}
	if term != "" {
		terms, _ := d.Terms()
		if alias := terms[term]; alias != "" {
			cond += " AND q.id IN (SELECT rowid FROM search WHERE instr(lower(content),lower(?))>0 OR instr(lower(content),lower(?))>0)"
			args = append(args, term, alias)
		} else if len([]rune(term)) >= 3 {
			cond += " AND q.id IN (SELECT rowid FROM search WHERE search MATCH ?)"
			args = append(args, `"`+strings.ReplaceAll(term, `"`, `""`)+`"`)
		} else {
			cond += " AND q.id IN (SELECT rowid FROM search WHERE instr(lower(content),lower(?))>0)"
			args = append(args, term)
		}
	}
	rows, err := d.Query(`SELECT q.id,title,CASE WHEN ? THEN substr(body,1,180) ELSE body END,name,department,q.created,public,solved,g.owner IS NOT NULL,
 (SELECT count(*) FROM answers WHERE question=q.id),
 CASE WHEN ? OR g.owner IS NOT NULL THEN
 CASE WHEN EXISTS(SELECT 1 FROM guidance WHERE question=q.id AND handoff) THEN 'handoff'
 WHEN EXISTS(SELECT 1 FROM guidance WHERE question=q.id) THEN 'guide'
 WHEN ? AND EXISTS(SELECT 1 FROM assignments WHERE question=q.id) THEN 'assigned'
 WHEN ? THEN coalesce(j.status,'') ELSE '' END
 ELSE '' END,CASE WHEN ? THEN coalesce((SELECT developer FROM assignments WHERE question=q.id),'') ELSE '' END,
 ? AND coalesce(j.status='review',0),
 CASE WHEN ? THEN coalesce(j.status,'') ELSE '' END,
 CASE WHEN ? AND j.status='running' THEN j.stage ELSE '' END,
 CASE WHEN ? AND j.status='review' THEN coalesce(json_array_length(j.report,'$.draft.flow'),0)>0 ELSE 0 END,
 ? AND EXISTS(SELECT 1 FROM clarifications WHERE question=q.id AND reply IS NULL)
 FROM questions q LEFT JOIN jobs j ON j.id=(SELECT max(id) FROM jobs WHERE question=q.id)
 LEFT JOIN grants g ON g.question=q.id AND g.owner=? WHERE (? OR public OR g.owner IS NOT NULL) AND (?=0 OR q.id=?)`+cond+" ORDER BY q.id DESC", args...)
	if err != nil {
		return nil, err
	}
	list := []Question{}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var q Question
		if err = rows.Scan(&q.ID, &q.Title, &q.Body, &q.Name, &q.Department, &q.Created, &q.Public, &q.Solved, &q.Mine, &q.AnswerCount, &q.Status, &q.Assignee, &q.Review, &q.JobStatus, &q.Stage, &q.HasDraft, &q.WaitingReply); err != nil {
			return nil, err
		}
		q.Answers = []Answer{}
		q.Files = []File{}
		list = append(list, q)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if overview {
		return list, nil
	}
	for i := range list {
		if err = d.workflow(&list[i], dev); err != nil {
			return nil, err
		}
		if dev || list[i].Mine {
			if e := d.QueryRow("SELECT request FROM clarifications WHERE question=? AND reply IS NULL", list[i].ID).Scan(&list[i].Clarification); e != nil && !errors.Is(e, sql.ErrNoRows) {
				return nil, e
			}
		}
		if err = d.readFiles(&list[i], dev || list[i].Mine); err != nil {
			return nil, err
		}
		if err = d.answers(&list[i]); err != nil {
			return nil, err
		}
	}
	return list, nil
}
func (d DB) files(q *Question) error {
	return d.readFiles(q, true)
}
func (d DB) readFiles(q *Question, all bool) error {
	rows, err := d.Query("SELECT id,name,size,type,id IN(SELECT file FROM public_files) FROM attachments WHERE question=? AND (? OR id IN(SELECT file FROM public_files)) ORDER BY rowid", q.ID, all)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.Name, &f.Size, &f.Type, &f.Shared); err != nil {
			return err
		}
		q.Files = append(q.Files, f)
	}
	return rows.Err()
}
func (d DB) answers(q *Question) error {
	rows, err := d.Query("SELECT id,name,body,created,EXISTS(SELECT 1 FROM accepted WHERE answer=answers.id) AS chosen FROM answers WHERE question=? ORDER BY chosen DESC,id DESC", q.ID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var a Answer
		if err = rows.Scan(&a.ID, &a.Name, &a.Body, &a.Created, &a.Accepted); err != nil {
			return err
		}
		q.Answers = append(q.Answers, a)
	}
	return rows.Err()
}

var ErrSolved = errors.New("already resolved")

func (d DB) Answer(id int64, name, body string) error {
	return d.transaction(func(tx *sql.Tx) error {
		var solved bool
		if err := tx.QueryRow("SELECT solved FROM questions WHERE id=?", id).Scan(&solved); err != nil {
			return err
		}
		if solved {
			return ErrSolved
		}
		if _, err := tx.Exec("INSERT INTO answers(question,name,body,created) VALUES(?,?,?,?)", id, name, body, now()); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE search SET content=content||char(10)||?||char(10)||? WHERE rowid=?", name, body, id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE jobs SET status='answered',stage='回答済み' WHERE question=? AND status IN ('queued','running','review')", id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE guidance SET handoff=0 WHERE question=? AND handoff=1", id); err != nil {
			return err
		}
		return event(tx, id, "answer.published")
	})
}
func (d DB) Resolve(id int64, owner string, dev, solved bool) error {
	return d.transaction(func(tx *sql.Tx) error {
		r, err := tx.Exec("UPDATE questions SET solved=? WHERE id=? AND solved<>? AND (? OR EXISTS(SELECT 1 FROM grants WHERE question=? AND owner=?))", solved, id, solved, dev, id, Hash(owner))
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return sql.ErrNoRows
		}
		kind := "question.reopened"
		if solved {
			kind = "question.resolved"
			if err = cancelInvestigations(tx, id); err != nil {
				return err
			}
		} else {
			if _, err = tx.Exec("INSERT OR IGNORE INTO retired SELECT id FROM guides WHERE source=?", id); err != nil {
				return err
			}
			if _, err = tx.Exec("DELETE FROM accepted WHERE question=?", id); err != nil {
				return err
			}
		}
		return event(tx, id, kind)
	})
}
