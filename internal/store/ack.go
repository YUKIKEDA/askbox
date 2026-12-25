package store

import (
	"github.com/google/uuid"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A receipt confirms connector success only. It never marks the question read.
func (d DB) Receive(dir string) (int64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	var count int64
	for _, item := range entries {
		id, ok := strings.CutSuffix(item.Name(), ".ack")
		if !ok || len(id) != 36 || uuid.Validate(id) != nil || !item.Type().IsRegular() {
			continue
		}
		var pending bool
		if err = d.QueryRow("SELECT EXISTS(SELECT 1 FROM events WHERE id=? AND exported=1 AND kind IN "+developerKinds+" AND id NOT IN (SELECT event FROM external_ack))", id).Scan(&pending); err != nil {
			return count, err
		}
		if !pending {
			continue
		}
		file, e := os.Open(filepath.Join(dir, item.Name()))
		if e != nil {
			continue
		}
		raw, e := io.ReadAll(io.LimitReader(file, 37))
		_ = file.Close()
		if e != nil || string(raw) != id {
			continue
		}
		result, e := d.Exec("INSERT OR IGNORE INTO external_ack SELECT id,? FROM events WHERE id=? AND exported=1", now(), id)
		if e != nil {
			return count, e
		}
		n, _ := result.RowsAffected()
		count += n
	}
	return count, nil
}
