package store

import (
	"database/sql"
	"github.com/google/uuid"
)

// Suppress shared channels on entering restricted mode, including pre-upgrade queues.
// Per-owner push and in-app notifications remain available.
const suppressShared = `
DELETE FROM deliveries WHERE recipient IS NULL AND EXISTS(SELECT 1 FROM settings WHERE key='policy' AND json_extract(value,'$.restricted'));
UPDATE events SET exported=2 WHERE exported=0 AND kind IN ` + developerKinds + ` AND EXISTS(SELECT 1 FROM settings WHERE key='policy' AND json_extract(value,'$.restricted'));
DELETE FROM output_failures WHERE event IN (SELECT id FROM events WHERE exported=2);
`

const alertSchema = `
CREATE TABLE IF NOT EXISTS external_ack(event TEXT PRIMARY KEY REFERENCES events ON DELETE CASCADE,confirmed TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS output_failures(event TEXT PRIMARY KEY REFERENCES events ON DELETE CASCADE,attempts INTEGER,last TEXT);
CREATE INDEX IF NOT EXISTS by_event_question ON events(question,kind,created);
` + suppressShared

// Muting external delivery never drops the underlying event or changes in-app receipts.
func event(tx *sql.Tx, id int64, kind string) error {
	key := uuid.NewString()
	if _, err := tx.Exec("INSERT INTO events(id,kind,question,created) VALUES(?,?,?,?)", key, kind, id, now()); err != nil {
		return err
	}
	var skip bool
	if err := tx.QueryRow(`SELECT (? IN `+developerKinds+` AND EXISTS(SELECT 1 FROM settings WHERE key='policy' AND json_extract(value,'$.restricted'))) OR EXISTS(SELECT 1 FROM settings,json_each(settings.value,'$.muted') m WHERE settings.key='policy' AND m.value=?) OR EXISTS(SELECT 1 FROM events e JOIN settings s ON s.key='policy' WHERE e.question=? AND e.kind=? AND e.id<>? AND e.exported<>2 AND json_extract(s.value,'$.groupSeconds')>0 AND unixepoch(e.created)>unixepoch()-json_extract(s.value,'$.groupSeconds'))`, kind, kind, id, kind, key).Scan(&skip); err != nil {
		return err
	}
	if !skip {
		return nil
	}
	if _, err := tx.Exec("UPDATE events SET exported=2 WHERE id=?", key); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM deliveries WHERE event=?", key)
	return err
}
