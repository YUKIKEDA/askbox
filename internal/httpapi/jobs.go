package httpapi

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/YUKIKEDA/askbox/internal/store"
)

type report struct {
	System string               `json:"system,omitempty"`
	Calls  []investigation.Call `json:"calls,omitempty"`

	Version  int                    `json:"version"`
	Model    string                 `json:"model,omitempty"`
	Millis   int64                  `json:"millis"`
	Usage    *investigation.Usage   `json:"usage,omitempty"`
	Related  []store.Related        `json:"related"`
	Code     []investigation.Report `json:"code"`
	Draft    investigation.Draft    `json:"draft"`
	Extracts string                 `json:"extracts"`
	Warning  string                 `json:"warning"`
	Provider string                 `json:"provider"`
}

func (a *api) runJob(parent context.Context, j store.Job, ai investigation.AI) error {
	duration, rounds := 5*time.Minute, 2
	if j.Detailed {
		duration, rounds = 20*time.Minute, 4
	}
	ctx, cancel := context.WithTimeout(parent, duration)
	defer cancel()
	// Stop in-flight tools after cancellation, reassignment of a lease, edit, or deletion.
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				var active int
				if err := a.db.QueryRowContext(ctx, "SELECT 1 FROM jobs WHERE id=? AND lease=? AND status='running'", j.ID, j.Lease).Scan(&active); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	defer func() { cancel(); <-done }()
	started := time.Now()
	var body, name, department string
	if err := a.db.QueryRow("SELECT body,name,department FROM questions WHERE id=?", j.Question).Scan(&body, &name, &department); err != nil {
		return err
	}
	if !j.Detailed {
		if used, err := a.db.Reuse(j, body); used || err != nil {
			return err
		}
		if used, err := a.db.Automatic(j, body); used || err != nil {
			return err
		}
	}
	settings, e := a.db.Settings()
	if e != nil {
		return e
	}
	if settings.AllowedLevel(body) == 0 {
		ai = investigation.AI{}
	}
	expanded := a.db.Expand(body)
	r := report{Version: 1}
	for _, limit := range settings.Limits {
		if strings.Contains(strings.ToLower(body), strings.ToLower(limit.Keyword)) {
			r.System = limit.Keyword
			break
		}
	}
	var err error
	if !a.db.Progress(j, "添付資料を確認") {
		return store.ErrConflict
	}
	a.broadcast()
	r.Extracts, err = a.db.Extract(ctx, j.Question)
	if err != nil {
		return err
	}
	r.Related, err = a.db.Related(expanded+" "+r.Extracts, j.Question)
	if err != nil {
		return err
	}
	terms := investigation.Keywords(expanded + " " + j.Instruction + " " + r.Extracts)
	for i, src := range a.sourceList() {
		if !a.enabled(i) {
			continue
		}
		if !a.db.Progress(j, "関連資料を検索") {
			return store.ErrConflict
		}
		a.broadcast()
		r.Code = append(r.Code, src.Search(ctx, terms))
	}
	failed := false
	if len(settings.Limits) > 0 && ai.AllowExtracts && r.Extracts != "" && settings.AllowedLevel(r.Extracts) == 0 {
		ai.AllowExtracts = false
		r.Warning = "添付の分類条件を満たさないため、抽出内容はAIに渡していません。"
	}

	if ai.Provider != "" && ai.Provider != "off" && ai.AllowQuestion {
		stage := "回答案を作成"
		if ai.Search != nil && ai.Search.AllowQuestion && ai.AllowCode && ai.Search.Provider != "" && ai.Search.Provider != "off" {
			stage = "追加調査の要否を確認"
		}
		if !a.db.Progress(j, stage) {
			return store.ErrConflict
		}
		a.broadcast()
		if _, err = a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(?,?,?,?)", j.Question, "Askbox", "ai.request "+ai.Provider, time.Now().UTC().Format(time.RFC3339)); err != nil {
			return err
		}
		r.Provider = ai.Provider
		r.Model = ai.Model
		ai.Redact = []string{name, department}
		var usage investigation.Usage
		ai.Usage = &usage
		if ai.Search != nil && ai.Search.AllowQuestion && ai.AllowCode && ai.Search.Provider != "off" {
			if _, err = a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(?,?,?,?)", j.Question, "Askbox", "ai.search "+ai.Search.Provider, time.Now().UTC().Format(time.RFC3339)); err != nil {
				return err
			}
		}
		instruction := j.Instruction
		if labels := settings.DisplayLabels(body); len(labels) > 0 && !j.Detailed && instruction == "" {
			instruction = "該当する表示確認を根拠から特定できる場合のみ、最初の手順のtitleに候補の一つを正確に記載。判断できなければunknownに理由を記載。候補 " + strings.Join(labels, " / ")
		}
		r.Draft, err = ai.Research(ctx, body, instruction, r.Extracts, r.Code, rounds, func(words []string) []investigation.Report {
			if !a.db.Progress(j, "追加の根拠を検索") {
				cancel()
				return nil
			}
			a.broadcast()
			var extra []investigation.Report
			for i, src := range a.sourceList() {
				if a.enabled(i) && ctx.Err() == nil {
					hit := src.Search(ctx, words)
					if len(hit.Hits)+len(hit.History) > 0 {
						extra = append(extra, hit)
					}
				}
			}
			if !a.db.Progress(j, "根拠を確認して回答案を作成") {
				cancel()
				return nil
			}
			a.broadcast()
			r.Code = append(r.Code, extra...)
			return extra
		}, func(c investigation.Call) { r.Calls = append(r.Calls, c) })
		if usage.Input > 0 || usage.Output > 0 {
			r.Usage = &usage
		}
		if err != nil {
			failed = true
			r.Warning = "AIの応答を取得または検証できませんでした。検索結果をご確認ください。"
			if errors.Is(err, investigation.ErrQuota) {
				r.Warning = "AIの利用上限に達しました。検索結果を確認して回答するか、利用枠の回復後に再調査してください。"
			}
		}
	}
	if len(r.Draft.Flow) == 0 {
		r.Draft.Unknown = []string{"発生条件と原因は未確認です。"}
		r.Draft.Next = []string{"関連する事例と画面の状態を確認してください。"}
		if len(r.Related) > 0 {
			var ans string
			if err := a.db.QueryRow("SELECT a.body FROM answers a JOIN questions q ON a.question=q.id WHERE q.public=1 AND q.solved=1 AND q.id=? ORDER BY a.id DESC LIMIT 1", r.Related[0].ID).Scan(&ans); err == nil {
				r.Draft.Flow = investigation.Flow{{Title: "過去事例の確認", Text: ans, Choices: []investigation.Choice{}}}
			}
		}
	}
	if ctx.Err() != nil {
		failed = true
		r.Warning = "調査が中断されました。"
	}
	r.Millis = time.Since(started).Milliseconds()
	return a.db.Finish(j, r, failed)
}
func (a *api) Work(ctx context.Context, ai investigation.AI) {
	for ctx.Err() == nil {
		j, err := a.db.Claim()
		if err == nil {
			a.broadcast()
			err = a.runJob(ctx, j, ai)
			if err != nil && !errors.Is(err, store.ErrConflict) {
				log.Printf("investigation %d failed", j.ID)
				_ = a.db.Finish(j, report{Warning: "調査が中断されました"}, true)
			}
			a.broadcast()
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("job claim: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
