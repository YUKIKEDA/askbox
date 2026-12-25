package store

import "testing"

func TestSystemLimit(t *testing.T) {
	s := Settings{Level: 3, Limits: []SystemLimit{{"CRM", 4}, {"給与", 0}, {"売上", 1}}}
	for body, want := range map[string]int{"crm": 3, "CRM 給与": 0, "crm 売上": 1, "": 0, "未分類": 0} {
		if got := s.AllowedLevel(body); got != want {
			t.Fatal(body, got)
		}
	}
}
