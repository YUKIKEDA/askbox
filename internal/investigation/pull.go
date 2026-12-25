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
	type patch struct{ Filename, Patch string }
	files, err := pages[patch](ctx, s, prefix+"/files")
	if err != nil {
		return nil, err
	}
	reviews, err := pages[document](ctx, s, prefix+"/reviews")
	if err != nil {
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
		for page := 1; page <= s.pageLimit(); page++ {
			var list []document
			query := path + "&per_page=100&page=" + strconv.Itoa(page)
			if path == "releases?" {
				query = path + "per_page=100&page=" + strconv.Itoa(page)
			}
			if err := s.request(ctx, query, nil, &list); err != nil {
				return nil, err
			}
			for _, doc := range list {
				if doc.Pull != nil && doc.Number > 0 && len(pulls) < s.pullLimit() {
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

func (s Source) pageLimit() int {
	if s.Pages <= 0 {
		return 3
	}
	return min(s.Pages, 30)
}
func (s Source) pullLimit() int {
	if s.Pulls <= 0 {
		return 5
	}
	return min(s.Pulls, 100)
}
func pages[T any](ctx context.Context, s Source, path string) ([]T, error) {
	var out []T
	for page := 1; page <= s.pageLimit(); page++ {
		var values []T
		if err := s.request(ctx, path+"?per_page=100&page="+strconv.Itoa(page), nil, &values); err != nil {
			return nil, err
		}
		out = append(out, values...)
		if len(values) < 100 {
			break
		}
	}
	return out, nil
}
