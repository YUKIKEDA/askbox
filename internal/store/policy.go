package store

import (
	"database/sql"
	"encoding/json"
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"slices"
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
		if len(fields) < 2 || strings.HasPrefix(fields[0], "?") || fields[0] != body {
			continue
		}
		label := fields[1]
		if strings.ContainsAny(label, "\r\n<>") || len([]rune(label)) > 60 || label == "" {
			continue
		}
		if len(fields) == 3 && settings.AllowedLevel(body) == 4 && fields[2] != "" {
			flow = append(flow, investigation.Node{Title: label, Text: fields[2]})
		} else if len(fields) == 2 {
			flow = append(flow, displayCheck(label)...)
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

func displayCheck(label string) investigation.Flow {
	return investigation.Flow{investigation.Node{Title: "画面の表示を確認", Text: "画面に「" + label + "」が表示されているか確認してください。", Choices: []investigation.Choice{{Label: "表示されている", Next: 1}, {Label: "見つからない・わからない", Next: 2}}},
		investigation.Node{Title: "表示内容の確認", Text: "「" + label + "」の内容をご確認ください。"},
		investigation.Node{Title: "表示されない場合", Text: "操作中の画面をそのままにして、「回答を依頼する」を押してください。"}}
}

func (s Settings) DisplayLabels(body string) []string {
	if body == "" || s.AllowedLevel(body) < 3 {
		return nil
	}
	for _, line := range strings.Split(s.Rules, "\n") {
		fields := strings.Split(strings.TrimSpace(line), "|")
		if fields[0] != "?"+body || len(fields) < 2 || len(fields) > 11 {
			continue
		}
		for _, v := range fields[1:] {
			if strings.TrimSpace(v) == "" || len([]rune(v)) > 60 || strings.ContainsAny(v, "<>\r\n") {
				return nil
			}
		}
		return fields[1:]
	}
	return nil
}

// Never publish a generated string. The model can select a display label only.
func publishCheck(tx *sql.Tx, j Job, raw []byte) (bool, error) {
	if j.Detailed || j.Instruction != "" {
		return false, nil
	}
	var report struct {
		Provider string
		Draft    investigation.Draft
	}
	if json.Unmarshal(raw, &report) != nil || report.Provider == "" || len(report.Draft.Unknown) > 0 || report.Draft.Flow.Validate() != nil {
		return false, nil
	}
	var body, policy string
	e := tx.QueryRow(`SELECT q.body,s.value FROM questions q JOIN settings s ON s.key='policy' WHERE q.id=? AND q.solved=0
 AND NOT EXISTS(SELECT 1 FROM attachments WHERE question=q.id) AND NOT EXISTS(SELECT 1 FROM guidance WHERE question=q.id)`, j.Question).Scan(&body, &policy)
	if e == sql.ErrNoRows {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	var p Settings
	label := report.Draft.Flow[0].Title
	if json.Unmarshal([]byte(policy), &p) != nil || !slices.Contains(p.DisplayLabels(body), label) {
		return false, nil
	}
	flow, _ := json.Marshal(displayCheck(label))
	if _, e = tx.Exec("INSERT INTO guidance(question,flow,revision,approved) VALUES(?,?,?,?)", j.Question, string(flow), j.Lease, "許可された表示確認"); e != nil {
		return false, e
	}
	if _, e = tx.Exec("UPDATE jobs SET status='approve',stage='表示確認を自動案内' WHERE id=?", j.ID); e != nil {
		return false, e
	}
	if e = audit(tx, j.Question, "Askbox", "auto.display"); e != nil {
		return false, e
	}
	return true, event(tx, j.Question, "guidance.published")
}
