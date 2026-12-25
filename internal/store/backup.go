package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var errInvalidBackup = errors.New("incomplete or damaged backup")

type manifest struct {
	Version int
	Created string
	Files   map[string]string
}

func copyDigest(src, dst string) (string, error) {
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() {
		return "", errInvalidBackup
	}
	input, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer func() { _ = input.Close() }()
	hash := sha256.New()
	var writer io.Writer = hash
	if dst != "" {
		output, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return "", err
		}
		defer func() { _ = output.Close() }()
		writer = io.MultiWriter(hash, output)
		if _, err = io.Copy(writer, input); err != nil {
			return "", err
		}
		if err = output.Sync(); err != nil {
			return "", err
		}
	} else if _, err = io.Copy(writer, input); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
func snapshotFiles(root string) ([]string, error) {
	db, err := sql.Open("sqlite", filepath.Join(root, "askbox.db"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	var ok string
	if err = db.QueryRow("PRAGMA integrity_check").Scan(&ok); err != nil || ok != "ok" {
		return nil, errInvalidBackup
	}
	var n int
	if err = db.QueryRow("SELECT count(*) FROM pragma_foreign_key_check").Scan(&n); err != nil || n != 0 {
		return nil, errInvalidBackup
	}
	rows, err := db.Query("SELECT id FROM attachments")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	paths := []string{"askbox.db"}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil || !filepath.IsLocal(id) || strings.ContainsAny(id, "/\\:") {
			return nil, errInvalidBackup
		}
		paths = append(paths, "attachments/"+id)
	}
	return paths, rows.Err()
}
func snapshotTo(target string, write func(string) error) error {
	if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
		return errors.New("choose a new destination")
	}
	tmp, err := os.MkdirTemp(filepath.Dir(target), ".snapshot-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err = os.Mkdir(filepath.Join(tmp, "attachments"), 0700); err != nil {
		return err
	}
	if err = write(tmp); err != nil {
		return err
	}
	return os.Rename(tmp, target)
}
func (d DB) Backup(target string) error { return d.BackupWithConfig(target, nil) }
func (d DB) BackupWithConfig(target string, sealed []byte) error {
	return snapshotTo(target, func(tmp string) error {
		if _, err := d.Exec("VACUUM INTO ?", filepath.Join(tmp, "askbox.db")); err != nil {
			return err
		}
		list, err := snapshotFiles(tmp)
		if err != nil {
			return err
		}
		m := manifest{1, now(), map[string]string{}}
		for _, file := range list {
			src, dst := filepath.Join(tmp, file), ""
			if file != "askbox.db" {
				dst = src
				src = filepath.Join(d.Dir, filepath.Base(file))
			}
			digest, err := copyDigest(src, dst)
			if err != nil {
				return err
			}
			m.Files[file] = digest
		}
		if len(sealed) > 0 {
			if err = os.WriteFile(filepath.Join(tmp, "settings.enc"), sealed, 0600); err != nil {
				return err
			}
		}
		data, _ := json.MarshalIndent(m, "", "  ")
		return os.WriteFile(filepath.Join(tmp, "manifest.json"), data, 0600)
	})
}
func Restore(source, target string) error { return RestoreWithHistory(source, target, "") }
func RestoreWithHistory(source, target, latest string) error {
	raw, err := os.ReadFile(filepath.Join(source, "manifest.json"))
	if err != nil {
		return err
	}
	var m manifest
	if json.Unmarshal(raw, &m) != nil || m.Version != 1 {
		return errInvalidBackup
	}
	return snapshotTo(target, func(tmp string) error {
		for file, want := range m.Files {
			if file != "askbox.db" && (!strings.HasPrefix(file, "attachments/") || !filepath.IsLocal(file) || filepath.ToSlash(filepath.Clean(file)) != file) {
				return errInvalidBackup
			}
			got, err := copyDigest(filepath.Join(source, file), filepath.Join(tmp, file))
			if err != nil || got != want {
				return errInvalidBackup
			}
		}
		list, err := snapshotFiles(tmp)
		if err != nil || len(list) != len(m.Files) {
			return errInvalidBackup
		}
		for _, file := range list {
			if m.Files[file] == "" {
				return errInvalidBackup
			}
		}
		db, err := Open(tmp)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		if latest != "" {
			if err = db.reconcile(latest); err != nil {
				return err
			}
		}
		_, err = db.Exec(`DELETE FROM sessions;DELETE FROM transfers;DELETE FROM subscriptions;DELETE FROM deliveries;UPDATE events SET exported=2 WHERE exported=0;DELETE FROM output_failures;UPDATE jobs SET status='cancelled',stage='復元後に再調査が必要です' WHERE status IN ('running','queued');`)
		return err
	})
}
