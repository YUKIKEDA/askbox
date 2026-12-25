package store

import "testing"

func TestRelatedVisibility(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	for i := range 4 {
		id, err := d.Create(Question{Body: "請求書を再発行できません", Public: i != 1}, "owner")
		if err != nil {
			t.Fatal(err)
		}
		if i != 2 {
			if err = d.Answer(id, "dev", "履歴を確認"); err != nil {
				t.Fatal(err)
			}
		}
		if i != 3 {
			if err = d.Resolve(id, "owner", false, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := d.Related("「請求書」再発行の手順", 0)
	if err != nil || len(got) != 1 || got[0].ID != 1 {
		t.Fatal(got, err)
	}
	got, err = d.Related("請求書", 1)
	if err != nil || len(got) > 0 {
		t.Fatal(got, err)
	}
}
