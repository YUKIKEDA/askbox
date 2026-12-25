package store

import (
	"strings"
	"unicode"
)

// Derive literal FTS phrases, keeping the expression bounded even for pasted logs.
func phrases(text string) string {
	parts := strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	seen := map[string]bool{}
	words := []string{}
	for _, part := range parts {
		chars := []rune(part)
		for i := 0; i+3 <= len(chars); i++ {
			term := string(chars[i : i+3])
			if seen[term] || strings.Contains("できませんでしたよろしくお願いしますについてください教えてほしいですしています", term) {
				continue
			}
			seen[term] = true
			words = append(words, `"`+term+`"`)
			if len(words) == 40 {
				return strings.Join(words, " OR ")
			}
		}
	}
	return strings.Join(words, " OR ")
}

type Related struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

func (d DB) Related(text string, exclude int64) ([]Related, error) {
	out := []Related{}
	expression := phrases(text)
	if expression == "" {
		return out, nil
	}
	rows, err := d.Query(`SELECT q.id,q.title FROM search JOIN questions q ON q.id=search.rowid
 WHERE search MATCH ? AND q.public=1 AND q.solved=1 AND q.id<>?
 AND EXISTS(SELECT 1 FROM answers WHERE question=q.id)
 ORDER BY rank,q.id DESC LIMIT 4`, expression, exclude)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r Related
		if err = rows.Scan(&r.ID, &r.Title); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
