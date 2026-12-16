package model

import (
	"encoding/json"
	"strings"
)

func SignMessageText(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var v any
	if (s[0] == '"' || s[0] == '{' || s[0] == '[') && json.Unmarshal([]byte(s), &v) == nil {
		return StripFormatting(flattenSignText(v))
	}
	return StripFormatting(raw)
}
func flattenSignText(v any) string {
	var b strings.Builder
	switch t := v.(type) {
	case string:
		return t
	case []any:
		for _, item := range t {
			b.WriteString(flattenSignText(item))
		}
		return b.String()
	case map[string]any:
		if text, ok := t["text"].(string); ok {
			b.WriteString(text)
		} else if key, ok := t["translate"].(string); ok {
			b.WriteString(key)
		}
		if extra, ok := t["extra"].([]any); ok {
			for _, item := range extra {
				b.WriteString(flattenSignText(item))
			}
		}
		return b.String()
	}
	return ""
}
func StripFormatting(s string) string {
	if !strings.ContainsRune(s, '§') {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	skip := false
	for _, r := range s {
		if skip {
			skip = false
		} else if r == '§' {
			skip = true
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
