package store

import (
	"github.com/YUKIKEDA/askbox/internal/investigation"
	"testing"
)

func TestConstrainedAutomaticGuidance(t *testing.T) {
	d, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = d.Close() }()
	p, e := d.Settings()
	if e != nil {
		t.Fatal(e)
	}
	p.Level = 3
	p.Rules = "?照会|表示期間|合計欄"
	if e = d.SaveSettings(p, "admin"); e != nil {
		t.Fatal(e)
	}
	for _, example := range []struct {
		label string
		want  bool
	}{{"削除", false}, {"合計欄", true}} {
		id, e := d.Create(Question{Body: "照会"}, "owner")
		if e != nil {
			t.Fatal(e)
		}
		job, e := d.Claim()
		if e != nil {
			t.Fatal(e)
		}
		draft := investigation.Draft{Flow: investigation.Flow{{Title: example.label, Text: "秘密の内部情報"}}}
		if e = d.Finish(job, map[string]any{"provider": "local", "draft": draft}, false); e != nil {
			t.Fatal(e)
		}
		list, e := d.List("owner", false, "", id)
		if e != nil || len(list) != 1 {
			t.Fatal(list, e)
		}
		g := list[0].Guidance
		if (g != nil) != example.want {
			t.Fatal(g)
		}
		if g != nil && (len(g.Flow) != 3 || g.Flow[0].Text != "画面に「合計欄」が表示されているか確認してください。") {
			t.Fatal(g)
		}
	}
}
