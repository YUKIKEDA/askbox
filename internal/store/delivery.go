package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	push "github.com/SherClockHolmes/webpush-go"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const developerKinds = "('question.created','question.resolved','question.reopened','question.handoff','investigation.review','investigation.failed','question.supplement')"
const deliverySchema = `
CREATE TABLE IF NOT EXISTS receipts(who BLOB,event TEXT REFERENCES events ON DELETE CASCADE,PRIMARY KEY(who,event));
CREATE TABLE IF NOT EXISTS subscriptions(owner BLOB PRIMARY KEY,subscription TEXT UNIQUE,expires INTEGER);
CREATE TABLE IF NOT EXISTS deliveries(event TEXT PRIMARY KEY REFERENCES events ON DELETE CASCADE,recipient BLOB,attempts INTEGER DEFAULT 0,due INTEGER DEFAULT 0);
CREATE TRIGGER IF NOT EXISTS queue_delivery AFTER INSERT ON events BEGIN
 INSERT INTO deliveries(event,recipient) SELECT NEW.id,CASE WHEN NEW.kind IN ` + developerKinds + ` THEN NULL ELSE owner END FROM grants WHERE question=NEW.question;
END;
`

func (d DB) Inbox(owner, dev string) (map[int64][]string, error) {
	items := map[int64][]string{}
	rows, err := d.Query(`SELECT question,id FROM events e WHERE ((?<>'' AND kind IN `+developerKinds+`) OR (kind NOT IN `+developerKinds+` AND question IN (SELECT question FROM grants WHERE owner=?))) AND NOT EXISTS(SELECT 1 FROM receipts WHERE who=? AND event=e.id)`, dev, Hash(owner), identity(owner, dev))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var event string
		if err := rows.Scan(&id, &event); err != nil {
			return nil, err
		}
		items[id] = append(items[id], event)
	}
	return items, rows.Err()
}
func identity(owner, dev string) []byte {
	if dev != "" {
		return Hash("dev:" + dev)
	}
	return Hash("user:" + owner)
}
func (d DB) Seen(owner, dev string, id int64, ids []string) error {
	inbox, err := d.Inbox(owner, dev)
	if err != nil {
		return err
	}
	allowed := map[string]bool{}
	for _, event := range inbox[id] {
		allowed[event] = true
	}
	return d.transaction(func(tx *sql.Tx) error {
		for _, v := range ids {
			if allowed[v] {
				if _, err := tx.Exec("INSERT OR IGNORE INTO receipts VALUES(?,?)", identity(owner, dev), v); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

type Channels struct {
	PushHosts []string `yaml:"push_hosts"`
	Contact   string   `yaml:"push_contact"`
	Public    string   `yaml:"-"`
	Private   string   `yaml:"-"`
	Webhook   string   `yaml:"-"`
}

func (c Channels) Key() string {
	if c.Private == "" || c.Contact == "" || len(c.PushHosts) == 0 {
		return ""
	}
	return c.Public
}
func (c Channels) Allows(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Host == "" {
		return false
	}
	for _, h := range c.PushHosts {
		if strings.EqualFold(h, u.Host) {
			return true
		}
	}
	return false
}
func (d DB) Subscribe(owner string, s push.Subscription, c Channels) error {
	if owner == "" {
		return ErrConflict
	}
	if s.Endpoint == "" {
		_, err := d.Exec("DELETE FROM subscriptions WHERE owner=?", Hash(owner))
		return err
	}
	if c.Key() == "" || !c.Allows(s.Endpoint) || s.Keys.Auth == "" || s.Keys.P256dh == "" {
		return ErrConflict
	}
	raw, _ := json.Marshal(s)
	_, err := d.Exec("INSERT OR REPLACE INTO subscriptions VALUES(?,?,?)", Hash(owner), string(raw), time.Now().Add(90*24*time.Hour).Unix())
	return err
}
func (d DB) Deliver(ctx context.Context, c Channels, client *http.Client) (bool, error) {
	e := Event{Version: 1}
	var sub sql.NullString
	var owner []byte
	var attempts int
	err := d.QueryRow(`SELECT e.id,kind,e.question,created,recipient,attempts,s.subscription FROM deliveries d JOIN events e ON e.id=d.event JOIN grants g ON g.question=e.question LEFT JOIN subscriptions s ON s.owner=d.recipient AND g.owner=s.owner AND s.expires>unixepoch() WHERE due<=unixepoch() AND attempts<12 ORDER BY e.rowid LIMIT 1`).Scan(&e.ID, &e.Kind, &e.Question, &e.Created, &owner, &attempts, &sub)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var res *http.Response
	if owner == nil && strings.HasPrefix(c.Webhook, "https://") {
		raw, _ := json.Marshal(e)
		req, ex := http.NewRequestWithContext(ctx, "POST", c.Webhook, bytes.NewReader(raw))
		if ex != nil {
			return false, errors.New("invalid webhook")
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", e.ID)
		res, err = client.Do(req)
	} else if sub.Valid && c.Key() != "" {
		var s push.Subscription
		if json.Unmarshal([]byte(sub.String), &s) == nil && c.Allows(s.Endpoint) {
			res, err = push.SendNotificationWithContext(ctx, []byte("update"), &s, &push.Options{HTTPClient: client, Subscriber: c.Contact, VAPIDPublicKey: c.Public, VAPIDPrivateKey: c.Private, TTL: 3600})
		}
	}
	if res != nil {
		_ = res.Body.Close()
		if owner != nil && (res.StatusCode == 404 || res.StatusCode == 410) {
			_, err = d.Exec("DELETE FROM subscriptions WHERE owner=? AND subscription=?", owner, sub.String)
		} else if res.StatusCode/100 != 2 {
			err = ErrConflict
		}
	}
	if err != nil {
		_, err = d.Exec("UPDATE deliveries SET attempts=attempts+1,due=unixepoch()+? WHERE event=?", min(3600, 5<<attempts), e.ID)
	} else {
		_, err = d.Exec("DELETE FROM deliveries WHERE event=?", e.ID)
	}
	return true, err
}
func (d DB) Dispatch(ctx context.Context, c Channels) {
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for ctx.Err() == nil {
		active, err := d.Deliver(ctx, c, client)
		if err == nil && active {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
