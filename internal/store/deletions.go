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
	if _, err = d.Exec("ATTACH DATABASE ? AS recent", u.String()); err != nil {
		return err
	}
	defer func() { _, _ = d.Exec("DETACH DATABASE recent") }()
	err = d.transaction(func(tx *sql.Tx) error {
		var matched bool
		if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM main.settings s JOIN recent.settings r USING(key,value) WHERE s.key='installation' AND s.value!='')").Scan(&matched); e != nil {
			return e
		}
		if !matched {
			return errors.New("deletion history belongs to a different installation")
		}
		var hasGroups bool
		if e := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM recent.sqlite_master WHERE type='table' AND name='membership')").Scan(&hasGroups); e != nil {
			return e
		}
		for _, statement := range []string{
			"INSERT OR IGNORE INTO main.erased SELECT kind,key FROM recent.erased",
			"CREATE TEMP TABLE erase_ids AS SELECT question FROM events JOIN erased ON erased.key=events.id WHERE erased.kind='question'",
			"INSERT OR IGNORE INTO purge SELECT id FROM attachments WHERE question IN(SELECT question FROM erase_ids) OR id IN(SELECT key FROM erased WHERE kind='file')",
			"DELETE FROM search WHERE rowid IN(SELECT question FROM erase_ids)",
			"DELETE FROM questions WHERE id IN(SELECT question FROM erase_ids)",
			"DELETE FROM attachments WHERE id IN(SELECT key FROM erased WHERE kind='file')",
			"DELETE FROM jobs WHERE question IN(SELECT question FROM events JOIN erased ON erased.key=events.id WHERE erased.kind='reports')",
			"DROP TABLE erase_ids",
			// Reconcile only rows from the same creation event, even if question IDs are reused.
			"CREATE TEMP TABLE common AS SELECT e.question id FROM main.events e JOIN recent.events r USING(id,question) WHERE e.kind='question.created'",
			"DELETE FROM main.published_files", "DELETE FROM main.sessions",
			"DELETE FROM main.users",
			"INSERT INTO main.users SELECT * FROM recent.users",
			"DELETE FROM main.settings",
			"INSERT INTO main.settings SELECT * FROM recent.settings",
			"DELETE FROM main.assignments",
			"INSERT INTO main.assignments SELECT * FROM recent.assignments WHERE question IN (SELECT id FROM common)",
			"UPDATE main.grants SET owner=coalesce((SELECT owner FROM recent.grants g WHERE g.question=grants.question AND g.question IN (SELECT id FROM common)),randomblob(32))",
			"CREATE TEMP TABLE changed AS SELECT q.id FROM main.questions q JOIN recent.questions r USING(id) JOIN common USING(id) WHERE q.body<>r.body OR q.public<>r.public OR EXISTS(SELECT 1 FROM main.answers a WHERE a.question=q.id AND NOT EXISTS(SELECT 1 FROM recent.answers b WHERE b.id=a.id AND b.question=q.id AND b.body=a.body))",
			"DELETE FROM main.guidance WHERE question IN(SELECT id FROM changed)",
			"DELETE FROM main.clarifications WHERE question IN(SELECT id FROM changed)",
			"DELETE FROM main.jobs WHERE question IN(SELECT id FROM changed)",
			"DELETE FROM main.guides WHERE source IN(SELECT id FROM changed) OR NOT EXISTS(SELECT 1 FROM recent.guides g WHERE g.id=guides.id AND g.updated=guides.updated)",
			"INSERT OR IGNORE INTO main.retired SELECT guide FROM recent.retired WHERE guide IN (SELECT id FROM main.guides)",
			"INSERT OR REPLACE INTO main.review SELECT guide,reason FROM recent.review WHERE guide IN (SELECT id FROM main.guides)",
			"UPDATE main.questions AS q SET body=r.body,title=r.title,public=r.public FROM recent.questions r WHERE q.id=r.id AND q.id IN(SELECT id FROM changed)",
			"DELETE FROM main.answers WHERE question IN(SELECT id FROM changed)",
			"INSERT INTO main.answers SELECT * FROM recent.answers WHERE question IN(SELECT id FROM changed)",
			"UPDATE main.search SET content=(SELECT body||char(10)||name||char(10)||department FROM main.questions WHERE id=search.rowid)||char(10)||coalesce((SELECT group_concat(name||char(10)||body,char(10)) FROM main.answers WHERE question=search.rowid),'') WHERE rowid IN(SELECT id FROM changed)",
			"DROP TABLE changed", "DROP TABLE common",
		} {
			if _, e := tx.Exec(statement); e != nil {
				return e
			}
		}
		if hasGroups {
			_, e := tx.Exec("INSERT INTO main.membership SELECT * FROM recent.membership")
			return e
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
