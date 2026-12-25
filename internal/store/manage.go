package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const manageSchema = `
CREATE TABLE IF NOT EXISTS purge(file TEXT PRIMARY KEY);
CREATE TABLE IF NOT EXISTS clarifications(question INTEGER PRIMARY KEY REFERENCES questions ON DELETE CASCADE,request TEXT,reply TEXT);
`

type Change struct {
	Body     string
	Previous string
	Answer   int64
}

func (d DB) Manage(id int64, owner, actor string, admin bool, action string, in Change) error {
	body := strings.TrimSpace(in.Body)
	return d.transaction(func(tx *sql.Tx) error {
		var mine, solved bool
		var old, name, dept string
		if err := tx.QueryRow("SELECT owner=?,solved,body,name,department FROM questions JOIN grants ON question=id WHERE id=?", Hash(owner), id).Scan(&mine, &solved, &old, &name, &dept); err != nil {
			return err
		}
		if !mine && !admin && (actor == "" || (action != "clarify" && action != "editAnswer")) {
			return sql.ErrNoRows
		}
		if actor == "" {
			if action == "clarify" || action == "editAnswer" {
				return sql.ErrNoRows
			}
			actor = "質問者"
		}
		if action != "delete" && action != "forget" && body == "" {
			return ErrConflict
		}
		switch action {
		case "delete":
			for _, stmt := range []string{"INSERT OR IGNORE INTO purge SELECT id FROM attachments WHERE question=?", "DELETE FROM search WHERE rowid=?", "DELETE FROM questions WHERE id=?"} {
				if _, err := tx.Exec(stmt, id); err != nil {
					return err
				}
			}
		case "forget":
			if !mine {
				return ErrConflict
			}
			if _, err := tx.Exec("DELETE FROM transfers WHERE question=?", id); err != nil {
				return err
			}
			if _, err := tx.Exec("UPDATE grants SET owner=randomblob(32) WHERE question=?", id); err != nil {
				return err
			}
		case "clarify":
			if solved {
				return ErrConflict
			}
			if _, err := tx.Exec("INSERT INTO clarifications VALUES(?,?,NULL) ON CONFLICT(question) DO UPDATE SET request=excluded.request,reply=NULL", id, body); err != nil {
				return err
			}
			if err := event(tx, id, "clarification.requested"); err != nil {
				return err
			}
		case "edit", "supplement", "editAnswer":
			if action == "editAnswer" {
				r, err := tx.Exec("UPDATE answers SET body=? WHERE question=? AND id=? AND body=? AND (? OR name=?)", body, id, in.Answer, in.Previous, admin, actor)
				if err != nil {
					return err
				}
				if n, _ := r.RowsAffected(); n != 1 {
					return ErrConflict
				}
				if err = event(tx, id, "answer.published"); err != nil {
					return err
				}
			} else {
				if action == "supplement" {
					if solved || !mine {
						return ErrConflict
					}
					if _, err := tx.Exec("UPDATE clarifications SET reply=? WHERE question=? AND reply IS NULL", body, id); err != nil {
						return err
					}
					body = strings.TrimSpace(old + "\n\n【補足】" + body)
				} else if in.Previous != old {
					return ErrConflict
				}
				if len(body) > 128<<10 {
					return ErrConflict
				}
				title := []rune(strings.Join(strings.Fields(body), " "))
				if len(title) > 44 {
					title = append(title[:44], '…')
				}
				if _, err := tx.Exec("UPDATE questions SET body=?,title=? WHERE id=?", body, string(title), id); err != nil {
					return err
				}
				if _, err := tx.Exec("DELETE FROM guidance WHERE question=?", id); err != nil {
					return err
				}
				if _, err := tx.Exec("DELETE FROM jobs WHERE question=?", id); err != nil {
					return err
				}
				if !solved {
					if err := enqueue(tx, id, ""); err != nil {
						return err
					}
				}
				if err := event(tx, id, "question.supplement"); err != nil {
					return err
				}
			}
			if _, err := tx.Exec("INSERT OR IGNORE INTO retired SELECT id FROM guides WHERE source=?", id); err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE search SET content=(SELECT body||char(10)||name||char(10)||department FROM questions WHERE id=?)||char(10)||coalesce((SELECT group_concat(name||char(10)||body,char(10)) FROM answers WHERE question=?),'') WHERE rowid=?`, id, id, id); err != nil {
				return err
			}
		default:
			return ErrConflict
		}
		return audit(tx, id, actor, action)
	})
}
func (d DB) PurgeOne() (bool, error) {
	var file string
	err := d.QueryRow("SELECT file FROM purge LIMIT 1").Scan(&file)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !filepath.IsLocal(file) || filepath.Base(file) != file {
		return false, ErrConflict
	}
	if err = os.Remove(filepath.Join(d.Dir, file)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	_, err = d.Exec("DELETE FROM purge WHERE file=?", file)
	return err == nil, err
}
func (d DB) Clean(ctx context.Context) {
	for ctx.Err() == nil {
		if more, _ := d.PurgeOne(); more {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}
