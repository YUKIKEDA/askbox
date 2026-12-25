package store

import (
	"errors"
	"strings"
	"testing"
)

func TestRestrictedChannelsAndAcceptedRetry(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id, err := d.Create(Question{Body: "sample", Public: true}, "owner")
	check(err)
	p, err := d.Settings()
	check(err)
	p.Restricted = true
	check(d.SaveSettings(p, "admin"))
	check(d.Answer(id, "agent", "done"))
	check(d.Apply(id, "agent", "", "retry", Action{}))
	j, err := d.Claim()
	check(err)
	var answer int64
	check(d.QueryRow("SELECT id FROM answers WHERE question=?", id).Scan(&answer))
	check(d.Apply(id, "", "owner", "accept", Action{Answer: answer}))
	if !errors.Is(d.Finish(j, nil, false), ErrConflict) {
		t.Fatal("late job published")
	}
	if n, e := d.Pending(); n != 0 || e != nil {
		t.Fatal(n, e)
	}
	var shared, personal int
	check(d.QueryRow("SELECT count(*) FILTER(WHERE recipient IS NULL),count(recipient) FROM deliveries").Scan(&shared, &personal))
	if shared != 0 || personal != 1 {
		t.Fatal(shared, personal)
	}
	inbox, err := d.Inbox("", "admin")
	check(err)
	if len(inbox[id]) == 0 {
		t.Fatal("in-app notification lost")
	}
}

func TestReviewAndAssigneeIndependent(t *testing.T) {
	d, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()
	id, err := d.Create(Question{Body: "test", Public: true}, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Apply(id, "agent", "", "assign", Action{}); err != nil {
		t.Fatal(err)
	}
	j, err := d.Claim()
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Finish(j, nil, false); err != nil {
		t.Fatal(err)
	}
	for _, dev := range []bool{false, true} {
		items, err := d.ReadQuestions("owner", dev, "", id, true, "")
		if err != nil || len(items) != 1 || items[0].Review != dev || (items[0].Assignee == "agent") != dev {
			t.Fatal(items, err)
		}
	}
}

func TestDatabaseFullRollsBackIntake(t *testing.T) {
	db, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	if _, e = db.Exec("PRAGMA max_page_count=1"); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Create(Question{Body: strings.Repeat("a", 128<<10)}, "owner"); e == nil || !strings.Contains(e.Error(), "full") {
		t.Fatal(e)
	}
	if _, e = db.Exec("PRAGMA max_page_count=100000"); e != nil {
		t.Fatal(e)
	}
	for _, table := range []string{"questions", "events", "jobs", "grants"} {
		var n int
		if e = db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); e != nil || n != 0 {
			t.Fatal(table, n, e)
		}
	}
	if _, e = db.Create(Question{Body: "retry"}, "owner"); e != nil {
		t.Fatal(e)
	}
}
