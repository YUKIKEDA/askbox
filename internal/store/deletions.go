package store

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Store opaque creation-event identifiers, never deleted question text or titles.
const deletionSchema = `
INSERT OR IGNORE INTO settings VALUES('installation',lower(hex(randomblob(16))));
CREATE TABLE IF NOT EXISTS erased(kind TEXT,key TEXT,PRIMARY KEY(kind,key));
CREATE TRIGGER IF NOT EXISTS remember_question BEFORE DELETE ON questions BEGIN
 INSERT OR IGNORE INTO erased SELECT 'question',id FROM events WHERE question=OLD.id AND kind='question.created';
END;
CREATE TRIGGER IF NOT EXISTS remember_file BEFORE DELETE ON attachments BEGIN
 INSERT OR IGNORE INTO erased VALUES('file',OLD.id);
END;
CREATE TRIGGER IF NOT EXISTS remember_report BEFORE DELETE ON jobs WHEN OLD.report!='{}' BEGIN
 INSERT OR IGNORE INTO erased SELECT 'reports',id FROM events WHERE question=OLD.question AND kind='question.created';
END;`

// Apply only to a private staging copy, before it can be served.
func (d DB) reconcile(latest string) error {
	path, err := filepath.Abs(filepath.Join(latest, "askbox.db"))
	if err != nil {
		return err
	}
	if _, err = os.Stat(path); err != nil {
		return err
	}
	normalized := filepath.ToSlash(path)
	if !strings.HasPrefix(normalized, "/") {
		normalized = "/" + normalized
	}
	u := url.URL{Scheme: "file", Path: normalized, RawQuery: "mode=ro"}
	newer, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer func() { _ = newer.Close() }()
	var installation, other string
	const lookup = "SELECT value FROM settings WHERE key='installation'"
	if err = d.QueryRow(lookup).Scan(&installation); err != nil {
		return err
	}
	if err = newer.QueryRow(lookup).Scan(&other); err != nil {
		return err
	}
	if installation == "" || other != installation {
		return errors.New("deletion history belongs to a different installation")
	}
	rows, err := newer.Query("SELECT kind,key FROM erased")
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	err = d.transaction(func(tx *sql.Tx) error {
		for rows.Next() {
			var kind, key string
			if e := rows.Scan(&kind, &key); e != nil {
				return e
			}
			if _, e := tx.Exec("INSERT OR IGNORE INTO erased VALUES(?,?)", kind, key); e != nil {
				return e
			}
		}
		if e := rows.Err(); e != nil {
			return e
		}
		for _, statement := range []string{
			"CREATE TEMP TABLE erase_ids AS SELECT question FROM events JOIN erased ON erased.key=events.id WHERE erased.kind='question'",
			"INSERT OR IGNORE INTO purge SELECT id FROM attachments WHERE question IN(SELECT question FROM erase_ids) OR id IN(SELECT key FROM erased WHERE kind='file')",
			"DELETE FROM search WHERE rowid IN(SELECT question FROM erase_ids)",
			"DELETE FROM questions WHERE id IN(SELECT question FROM erase_ids)",
			"DELETE FROM attachments WHERE id IN(SELECT key FROM erased WHERE kind='file')",
			"DELETE FROM jobs WHERE question IN(SELECT question FROM events JOIN erased ON erased.key=events.id WHERE erased.kind='reports')",
			"DROP TABLE erase_ids",
		} {
			if _, e := tx.Exec(statement); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for {
		more, e := d.PurgeOne()
		if e != nil || !more {
			return e
		}
	}
}
