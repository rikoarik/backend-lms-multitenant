package migrate

import (
	"fmt"
	"strings"
)

type statement struct {
	start, end int
	words      []string
}

func ident(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 128
}
func letter(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 128 }

// unwrap recognizes statement boundaries without interpreting text inside SQL literals or comments.
func unwrap(s string) (string, error) {
	var stmts []statement
	start := 0
	var words []string
	finish := func(end int) {
		if len(words) > 0 {
			stmts = append(stmts, statement{start, end, words})
		}
		start = end
		words = nil
	}
	for i := 0; i < len(s); {
		c := s[i]
		if c == ' ' || c == '\n' || c == '\r' || c == '\t' || c == '\f' {
			i++
			continue
		}
		if c == '-' && i+1 < len(s) && s[i+1] == '-' {
			i += 2
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '*' {
			i += 2
			depth := 1
			for i < len(s) && depth > 0 {
				if i+1 < len(s) && s[i] == '/' && s[i+1] == '*' {
					depth++
					i += 2
				} else if i+1 < len(s) && s[i] == '*' && s[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
			if depth != 0 {
				return "", fmt.Errorf("unterminated block comment")
			}
			continue
		}
		if len(words) == 0 && c != ';' {
			start = i
		}
		if c == '"' {
			return "", fmt.Errorf("quoted identifiers require manual review")
		}
		if c == '\'' || c == '"' {
			quote := c
			escaped := quote == '\'' && i > 0 && (s[i-1] == 'e' || s[i-1] == 'E') && (i < 2 || !ident(s[i-2]))
			i++
			closed := false
			for i < len(s) {
				if escaped && s[i] == '\\' {
					if i+1 >= len(s) {
						break
					}
					i += 2
					continue
				}
				if s[i] == quote {
					if i+1 < len(s) && s[i+1] == quote {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return "", fmt.Errorf("unterminated quoted literal")
			}
			words = append(words, "<literal>")
			continue
		}
		if c == '$' {
			j := i + 1
			if j < len(s) && (letter(s[j]) || s[j] == '_') {
				j++
				for j < len(s) && ident(s[j]) {
					j++
				}
			}
			if j < len(s) && s[j] == '$' {
				tag := s[i : j+1]
				k := strings.Index(s[j+1:], tag)
				if k < 0 {
					return "", fmt.Errorf("unterminated dollar quote")
				}
				return "", fmt.Errorf("dollar-quoted bodies require manual review")
			}
		}
		if c == ';' {
			i++
			finish(i)
			continue
		}
		if letter(c) {
			j := i + 1
			for j < len(s) && (ident(s[j]) || s[j] == '$') {
				j++
			}
			words = append(words, strings.ToUpper(s[i:j]))
			i = j
			continue
		}
		words = append(words, string(c))
		i++
	}
	finish(len(s))
	if len(stmts) == 0 {
		return "", fmt.Errorf("empty migration")
	}
	exact := func(st statement, word string) bool {
		return len(st.words) == 1 && st.words[0] == word && st.end > st.start && s[st.end-1] == ';'
	}
	wrapped := exact(stmts[0], "BEGIN") && exact(stmts[len(stmts)-1], "COMMIT") && len(stmts) >= 3
	for i, st := range stmts {
		if wrapped && (i == 0 || i == len(stmts)-1) {
			continue
		}
		w := st.words
		first := w[0]
		second := ""
		if len(w) > 1 {
			second = w[1]
		}
		for _, word := range w {
			if word == "SET_CONFIG" {
				return "", fmt.Errorf("set_config is not permitted")
			}
		}
		for _, word := range w {
			switch word {
			case "DEXOTIC_MIGRATION_PRIVATE", "DO", "CALL", "EXECUTE", "FUNCTION",
				"PROCEDURE", "TRIGGER", "OPERATOR", "EXTENSION", "LANGUAGE":
				return "", fmt.Errorf("potentially executable or privileged SQL requires manual review: %s", word)
			}
		}
		switch first {
		case "SET", "RESET", "DISCARD":
			return "", fmt.Errorf("session configuration control is not permitted: %s", first)
		case "BEGIN", "COMMIT", "END", "ROLLBACK", "ABORT", "SAVEPOINT", "RELEASE":
			return "", fmt.Errorf("transaction control is not permitted: %s", first)
		case "START", "PREPARE":
			if second == "TRANSACTION" {
				return "", fmt.Errorf("transaction control is not permitted: %s", first)
			}
		}
	}
	if wrapped {
		return s[:stmts[0].start] + s[stmts[0].end:stmts[len(stmts)-1].start] + s[stmts[len(stmts)-1].end:], nil
	}
	return s, nil
}
