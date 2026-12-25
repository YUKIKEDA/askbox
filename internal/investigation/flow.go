package investigation

import (
	"errors"
	"strings"
)

type Choice struct {
	Label string `json:"label"`
	Next  int    `json:"next"`
}
type Node struct {
	Title   string   `json:"title"`
	Text    string   `json:"text"`
	Choices []Choice `json:"choices"`
}
type Flow []Node

var ErrFlow = errors.New("手順の内容・分岐先・循環・未使用の手順を確認してください")

// Node indices are local to an immutable published revision.
func (f Flow) Validate() error {
	if len(f) == 0 || len(f) > 40 {
		return ErrFlow
	}
	seen := make([]byte, len(f))
	var visit func(int) bool
	visit = func(i int) bool {
		if i < 0 || i >= len(f) || seen[i] == 1 {
			return false
		}
		if seen[i] == 2 {
			return true
		}
		n := f[i]
		if strings.TrimSpace(n.Title) == "" || strings.TrimSpace(n.Text) == "" || len(n.Choices) > 8 {
			return false
		}
		seen[i] = 1
		labels := map[string]bool{}
		for _, c := range n.Choices {
			k := strings.TrimSpace(c.Label)
			if k == "" || labels[k] || !visit(c.Next) {
				return false
			}
			labels[k] = true
		}
		seen[i] = 2
		return true
	}
	if !visit(0) {
		return ErrFlow
	}
	for _, s := range seen {
		if s != 2 {
			return ErrFlow
		}
	}
	return nil
}
func (f Flow) Trace(path []int) ([]string, error) {
	at := 0
	var history []string
	for _, idx := range path {
		if at < 0 || at >= len(f) || idx < 0 || idx >= len(f[at].Choices) {
			return nil, ErrFlow
		}
		c := f[at].Choices[idx]
		history = append(history, f[at].Title+" → "+c.Label)
		at = c.Next
	}
	return history, nil
}
