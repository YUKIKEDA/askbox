package store

import (
	"database/sql"
	"encoding/json"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"strings"
)

func (d DB) Assign(id int64, actor, name string) error {
	return d.transaction(func(tx *sql.Tx) error {
		if name == "" {
			if _, err := tx.Exec("DELETE FROM assignments WHERE question=?", id); err != nil {
				return err
			}
		} else {
			r, err := tx.Exec("INSERT OR REPLACE INTO assignments SELECT ?,name FROM users WHERE name=?", id, name)
			if err != nil {
				return err
			}
			if n, _ := r.RowsAffected(); n != 1 {
				return ErrConflict
			}
		}
		return audit(tx, id, actor, "assign "+name)
	})
}

// Generate only from reviewed vocabulary. Never expose model output or question text.
func (d DB) Automatic(j Job, body string) (bool, error) {
	if j.Instruction != "" {
		return false, nil
	}
	settings, err := d.Settings()
	if err != nil || settings.AllowedLevel(body) < 3 {
		return false, err
	}
	var flow investigation.Flow
	for _, line := range strings.Split(settings.Rules, "\n") {
		fields := strings.Split(line, "|")
		if len(fields) < 2 || fields[0] != body {
			continue
		}
		label := fields[1]
		if strings.ContainsAny(label, "\r\n<>") || len([]rune(label)) > 60 || label == "" {
			continue
		}
		if len(fields) == 3 && settings.AllowedLevel(body) == 4 && fields[2] != "" {
			flow = append(flow, investigation.Node{Title: label, Text: fields[2]})
		} else if len(fields) == 2 {
			flow = append(flow, investigation.Node{Title: "画面の表示を確認", Text: "画面に「" + label + "」が表示されているか確認してください。", Choices: []investigation.Choice{{Label: "表示されている", Next: 1}, {Label: "見つからない・わからない", Next: 2}}},
				investigation.Node{Title: "表示内容の確認", Text: "「" + label + "」の内容をご確認ください。"},
				investigation.Node{Title: "表示されない場合", Text: "操作中の画面をそのままにして、開発者に引き継いでください。"})
		}
	}
	if flow.Validate() != nil {
		return false, nil
	}
	raw, _ := json.Marshal(flow)
	used := false
	err = d.transaction(func(tx *sql.Tx) error {
		r, err := tx.Exec(`UPDATE jobs SET status='approve',stage='登録条件による案内' WHERE id=? AND lease=? AND status='running' AND NOT EXISTS(SELECT 1 FROM attachments WHERE question=?) AND NOT EXISTS(SELECT 1 FROM guidance WHERE question=?)`, j.ID, j.Lease, j.Question, j.Question)
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n != 1 {
			return nil
		}
		if _, err = tx.Exec("INSERT INTO guidance(question,flow,revision,approved) VALUES(?,?,?,?)", j.Question, string(raw), j.Lease, "管理者の許可条件"); err != nil {
			return err
		}
		if err = audit(tx, j.Question, "Askbox", "auto"); err != nil {
			return err
		}
		used = true
		return event(tx, j.Question, "guidance.published")
	})
	return used, err
}
