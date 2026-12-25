package investigation

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"time"
)

type SyncRecord struct {
	Time    string `json:"time"`
	Items   int    `json:"items"`
	Warning string `json:"warning"`
}

func (s Source) record(warning string) {
	s.m.Lock()
	s.m.status.Warning = warning
	item := SyncRecord{time.Now().UTC().Format(time.RFC3339), len(s.m.documents), warning}
	s.m.status.History = append([]SyncRecord{item}, s.m.status.History[:min(19, len(s.m.status.History))]...)
	raw, _ := json.Marshal(s.m.status)
	s.m.Unlock()
	name := s.Directory + ".status"
	if os.WriteFile(name+".part", raw, 0600) == nil {
		_ = os.Rename(name+".part", name)
	}
}
func (s Source) pullDetails(ctx context.Context, n int) ([]document, error) {
	prefix := "pulls/" + strconv.Itoa(n)
	var files []struct{ Filename, Patch string }
	if err := s.request(ctx, prefix+"/files?per_page=100", nil, &files); err != nil {
		return nil, err
	}
	var reviews []document
	if err := s.request(ctx, prefix+"/reviews?per_page=100", nil, &reviews); err != nil {
		return nil, err
	}
	for i := range reviews {
		reviews[i].Title = fmt.Sprintf("PR #%d レビュー", n)
	}
	for _, file := range files {
		if file.Patch == "" {
			continue
		}
		reviews = append(reviews, document{Title: fmt.Sprintf("PR #%d 差分 %s", n, file.Filename), Body: file.Patch, URL: fmt.Sprintf("%s/%s/pull/%d/files", s.Origin, s.Repository, n)})
	}
	return reviews, nil
}
func (s Source) collect(ctx context.Context) ([]document, error) {
	var all []document
	var pulls []int
	budget := 16 << 20
	for _, path := range []string{"issues?state=all&sort=updated&direction=desc", "issues/comments?sort=updated&direction=desc", "pulls/comments?sort=updated&direction=desc", "releases?"} {
		for page := 1; page <= 3; page++ {
			var list []document
			query := path + "&per_page=100&page=" + strconv.Itoa(page)
			if path == "releases?" {
				query = path + "per_page=100&page=" + strconv.Itoa(page)
			}
			if err := s.request(ctx, query, nil, &list); err != nil {
				return nil, err
			}
			for _, doc := range list {
				if doc.Pull != nil && doc.Number > 0 && len(pulls) < 5 {
					pulls = append(pulls, doc.Number)
				}
				budget -= len(doc.Body) + len(doc.Title) + len(doc.Name) + len(doc.URL)
				if budget < 0 {
					return nil, errSync
				}
				all = append(all, doc)
			}
			if len(list) < 100 {
				break
			}
		}
	}
	for _, n := range pulls {
		details, err := s.pullDetails(ctx, n)
		if err != nil {
			return nil, err
		}
		for _, doc := range details {
			budget -= len(doc.Body) + len(doc.Title) + len(doc.URL)
			if budget < 0 {
				return nil, errSync
			}
			all = append(all, doc)
		}
	}
	return all, nil
}
