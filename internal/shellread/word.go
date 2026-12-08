package shellread

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

func (a *analyzer) words(ws []*syntax.Word) ([]string, bool) {
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		s, ok := a.literal(w)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func (a *analyzer) literal(w *syntax.Word) (string, bool) {
	var sb strings.Builder
	for i, part := range w.Parts {
		s, ok := literalPart(part)
		if !ok || startsWithTilde(part, i) {
			a.fail("non-literal word")
			return "", false
		}
		sb.WriteString(s)
	}
	return sb.String(), true
}

func startsWithTilde(part syntax.WordPart, index int) bool {
	lit, ok := part.(*syntax.Lit)
	if !ok {
		return false
	}
	v := strings.ReplaceAll(lit.Value, "\\\n", "")
	return (index == 0 && strings.HasPrefix(v, "~")) || strings.Contains(v, "=~") || strings.Contains(v, ":~")
}

func literalPart(part syntax.WordPart) (string, bool) {
	switch p := part.(type) {
	case *syntax.Lit:
		return bareLit(p.Value)
	case *syntax.SglQuoted:
		return p.Value, !p.Dollar
	case *syntax.DblQuoted:
		return doubleQuoted(p)
	default:
		return "", false
	}
}

func bareLit(s string) (string, bool) {
	s = strings.ReplaceAll(s, "\\\n", "")
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '*', '?', '[', '{':
			return "", false
		case '\\':
			i = min(i+1, len(s)-1)
			sb.WriteByte(s[i])
		default:
			sb.WriteByte(c)
		}
	}
	return sb.String(), true
}

func doubleQuoted(q *syntax.DblQuoted) (string, bool) {
	if q.Dollar {
		return "", false
	}
	var sb strings.Builder
	for _, part := range q.Parts {
		lit, ok := part.(*syntax.Lit)
		if !ok {
			return "", false
		}
		sb.WriteString(unescapeDouble(lit.Value))
	}
	return sb.String(), true
}

func unescapeDouble(s string) string {
	s = strings.ReplaceAll(s, "\\\n", "")
	var sb strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && strings.IndexByte("\\\"$`", s[i+1]) >= 0 {
			i++
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}
