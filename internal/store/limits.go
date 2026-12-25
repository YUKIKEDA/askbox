package store

import "strings"

type SystemLimit struct {
	Keyword string `json:"keyword"`
	Level   int    `json:"level"`
}

// A match may only reduce automation. With rules, unclassified input stays local.
func (s Settings) AllowedLevel(text string) int {
	if len(s.Limits) == 0 {
		return s.Level
	}
	matched := false
	level := s.Level
	for _, rule := range s.Limits {
		if strings.Contains(strings.ToLower(text), strings.ToLower(rule.Keyword)) {
			matched = true
			level = min(level, rule.Level)
		}
	}
	if !matched {
		return 0
	}
	return level
}
