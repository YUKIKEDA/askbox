package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// Only a solved question and its accepted answer or published guidance are eligible.
func (a *api) proposal(w http.ResponseWriter, r *http.Request) {
	actor := a.user(r)
	if actor == "" || a.restricted(actor) {
		http.NotFound(w, r)
		return
	}
	var in struct{ ID int64 }
	if !read(w, r, &in) {
		return
	}
	var text, name, dept, answer, flow string
	err := a.db.QueryRow(`SELECT body,name,department,
 coalesce((SELECT a.body FROM answers a JOIN accepted b ON b.answer=a.id WHERE a.question=q.id),''),
 coalesce((SELECT flow FROM guidance WHERE question=q.id AND handoff=0),'')
 FROM questions q WHERE id=? AND solved=1`, in.ID).Scan(&text, &name, &dept, &answer, &flow)
	if err != nil {
		fail(w, err)
		return
	}
	s, err := a.db.Settings()
	if err != nil {
		fail(w, err)
		return
	}
	ai := a.Knowledge
	if ai == nil || ai.Provider == "" || ai.Provider == "off" || !ai.AllowQuestion || s.AllowedLevel(text) == 0 || answer+flow == "" {
		http.Error(w, "ナレッジ用AIの送信許可と、採択済み回答または公開済み手順が必要です。", http.StatusConflict)
		return
	}
	select {
	case a.proposals <- struct{}{}:
		defer func() { <-a.proposals }()
	default:
		http.Error(w, "別の提案を作成中です。", http.StatusTooManyRequests)
		return
	}
	if _, err = a.db.Exec("INSERT INTO audit(question,actor,action,created) VALUES(?,?,?,datetime('now'))", in.ID, actor, "ai.knowledge "+ai.Provider); err != nil {
		fail(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	agent := *ai
	agent.Redact = []string{name, dept}
	agent.AllowCode = false
	agent.AllowExtracts = false
	if agent.KeyEnv == "" {
		agent.KeyEnv = "ASKBOX_KNOWLEDGE_KEY"
	}
	draft, err := agent.Generate(ctx, text+"\n採択済み回答 "+answer+"\n公開手順 "+flow, "この解決例を一般化し操作ガイドを作成。factsの先頭は汎用の件名、nextの先頭は適用条件、略語があればhypothesesの先頭に「略語=意味」を記載。", "", nil)
	if err != nil {
		http.Error(w, "提案を検証できませんでした。", http.StatusBadGateway)
		return
	}
	var valid bool
	if a.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM questions WHERE id=? AND solved=1 AND body=?)`, in.ID, text).Scan(&valid) != nil || !valid {
		http.Error(w, "質問が変更されました", http.StatusConflict)
		return
	}
	title := draft.Flow[0].Title
	if len(draft.Facts) > 0 {
		title = draft.Facts[0]
	}
	var term, meaning string
	if len(draft.Hypotheses) > 0 {
		term, meaning, _ = strings.Cut(draft.Hypotheses[0], "=")
	}
	var related int64
	_ = a.db.QueryRow("SELECT id FROM guides WHERE source=? OR title=? ORDER BY source=? DESC LIMIT 1", in.ID, title, in.ID).Scan(&related)
	jsonOut(w, map[string]any{"title": title, "flow": draft.Flow, "conditions": draft.Next, "term": term, "meaning": meaning, "related": related})
}
