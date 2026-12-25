package store

import (
	"crypto/rand"
	"database/sql"
	"time"
)

func (d DB) Transfer(id int64, owner string, admin bool) (string, error) {
	token := rand.Text()
	err := d.transaction(func(tx *sql.Tx) error {
		r, err := tx.Exec("INSERT OR REPLACE INTO transfers SELECT ?,question,? FROM grants WHERE question=? AND (owner=? OR ?)", Hash(token), time.Now().Add(10*time.Minute).Unix(), id, Hash(owner), admin)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return sql.ErrNoRows
		}
		return audit(tx, id, "発行者", "transfer.issue")
	})
	return token, err
}
func (d DB) Redeem(token, owner string) (int64, error) {
	var id int64
	if owner == "" {
		return id, sql.ErrNoRows
	}
	err := d.transaction(func(tx *sql.Tx) error {
		if err := tx.QueryRow("DELETE FROM transfers WHERE token=? AND expires>? RETURNING question", Hash(token), time.Now().Unix()).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE grants SET owner=? WHERE question=?", Hash(owner), id); err != nil {
			return err
		}
		return audit(tx, id, "受取人", "transfer.redeem")
	})
	return id, err
}
func (d DB) Revoke(id int64, owner string, admin bool) error {
	return d.transaction(func(tx *sql.Tx) error {
		r, err := tx.Exec("DELETE FROM transfers WHERE question IN (SELECT question FROM grants WHERE question=? AND (owner=? OR ?))", id, Hash(owner), admin)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return sql.ErrNoRows
		}
		return audit(tx, id, "発行者", "transfer.revoke")
	})
}
func (d DB) SetDeveloper(actor, name string, password []byte, disable bool) error {
	return d.transaction(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM sessions WHERE name=?", name); err != nil {
			return err
		}
		if disable {
			r, e := tx.Exec("DELETE FROM users WHERE name=? AND admin=0", name)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return ErrConflict
			}
			if _, e = tx.Exec("DELETE FROM assignments WHERE developer=?", name); e != nil {
				return e
			}
		} else {
			r, e := tx.Exec("INSERT INTO users VALUES(?,?,0) ON CONFLICT(name) DO UPDATE SET password=excluded.password WHERE admin=0", name, password)
			if e != nil {
				return e
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return ErrConflict
			}
		}
		return audit(tx, 0, actor, "developer.change "+name)
	})
}
