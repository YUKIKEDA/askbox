package httpapi

import (
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"github.com/YUKIKEDA/askbox/internal/store"
	"net/http"
	"os/exec"
	"time"
)

func (a *api) operations(w http.ResponseWriter, r *http.Request) {
	if !a.admin(a.user(r)) {
		http.NotFound(w, r)
		return
	}
	stats := map[string]int64{}
	for k, q := range map[string]string{
		"外部フロー成功報告":    "SELECT count(*) FROM external_ack",
		"外部結果不明（出力済み）": "SELECT count(*) FROM events WHERE exported=1 AND id NOT IN(SELECT event FROM external_ack) AND kind IN ('question.created','question.resolved','question.reopened','question.handoff','investigation.review','investigation.failed','question.supplement')",
		"通知ファイル出力失敗":   "SELECT count(*) FROM output_failures",
		"出力待ち（10分以上）":  "SELECT count(*) FROM events WHERE exported=0 AND unixepoch(created)<unixepoch()-600 AND kind IN ('question.created','question.resolved','question.reopened','question.handoff','investigation.review','investigation.failed','question.supplement')",
		"未解決":          "SELECT count(*) FROM questions WHERE solved=0",
		"解決":           "SELECT count(*) FROM questions WHERE solved=1",
		"調査待ち":         "SELECT count(*) FROM jobs WHERE status='queued'",
		"実行中":          "SELECT count(*) FROM jobs WHERE status='running'",
		"承認待ち":         "SELECT count(*) FROM jobs WHERE status='review'",
		"調査失敗":         "SELECT count(*) FROM jobs WHERE status='failed'",
		"手順承認":         "SELECT count(*) FROM audit WHERE action='approve'",
		"却下":           "SELECT count(*) FROM audit WHERE action='reject'",
		"引き継ぎ":         "SELECT count(*) FROM events WHERE kind='question.handoff'",
		"再開":           "SELECT count(*) FROM events WHERE kind='question.reopened'",
		"通知の再試行待ち":     "SELECT count(*) FROM deliveries WHERE attempts BETWEEN 1 AND 11",
		"通知の再試行上限":     "SELECT count(*) FROM deliveries WHERE attempts>=12",
		"原本削除待ち":       "SELECT count(*) FROM purge",
		"添付容量（MB）":     "SELECT coalesce(sum(size),0)/1048576 FROM attachments",
	} {
		var n int64
		if err := a.db.QueryRow(q).Scan(&n); err != nil {
			fail(w, err)
			return
		}
		stats[k] = n
	}
	var missing []string
	for _, name := range []string{"git", "copilot", "claude", "pdftotext", "python", "node"} {
		if _, err := exec.LookPath(investigation.ToolPath(name)); err != nil {
			missing = append(missing, name)
		}
	}
	if !store.OCRAvailable() {
		missing = append(missing, "OCR")
	}
	if !store.VideoAvailable() {
		missing = append(missing, "FFmpeg")
	}
	rows, err := a.db.Query("SELECT created,question,actor,action FROM audit ORDER BY id DESC LIMIT 100")
	if err != nil {
		fail(w, err)
		return
	}
	defer func() { _ = rows.Close() }()
	type record struct {
		Created, Actor, Action string
		ID                     int64
	}
	history := []record{}
	for rows.Next() {
		var e record
		if err = rows.Scan(&e.Created, &e.ID, &e.Actor, &e.Action); err != nil {
			fail(w, err)
			return
		}
		history = append(history, e)
	}
	if err = rows.Err(); err != nil {
		fail(w, err)
		return
	}
	quality, e := a.db.Quality()
	if e != nil {
		fail(w, e)
		return
	}
	jsonOut(w, map[string]any{"quality": quality, "stats": stats, "missing": missing, "history": history, "time": time.Now(), "webhook": a.Channels.Webhook != "", "push": a.Channels.Key() != ""})
}
