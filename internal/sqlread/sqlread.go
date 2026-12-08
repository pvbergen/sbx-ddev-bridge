// Package sqlread tells whether a MySQL/MariaDB query text only reads. It is
// a prompt filter for agents, not a security boundary: functions with side
// effects inside a SELECT (SLEEP, GET_LOCK, stored functions) pass.
package sqlread

import (
	"fmt"
	"strings"
)

// readStarts are the statements that only read.
var readStarts = map[string]bool{
	"SELECT": true, "WITH": true, "VALUES": true, "SHOW": true, "DESCRIBE": true, "DESC": true,
	"EXPLAIN": true, "ANALYZE": true, "HELP": true, "CHECKSUM": true,
}

// Check returns "" if every statement in sql only reads, otherwise the reason
// it does not count as a read. Statements are split on `;` outside quotes and
// comments, so several reads in one text are fine.
func Check(sql string) string {
	stmts, err := split(sql)
	if err != "" {
		return err
	}
	if len(stmts) == 0 {
		return "no SQL statement found"
	}
	for _, words := range stmts {
		if r := checkStatement(words); r != "" {
			return r
		}
	}
	return ""
}

func checkStatement(words []string) string {
	if !readStarts[words[0]] {
		return fmt.Sprintf("%s is not a read (reads: SELECT, WITH … SELECT, VALUES, SHOW, DESCRIBE, EXPLAIN, ANALYZE SELECT, HELP, CHECKSUM TABLE)", words[0])
	}
	switch words[0] {
	case "WITH":
		// MySQL allows WITH … UPDATE/DELETE; MariaDB only WITH … SELECT. Both
		// words are reserved, so outside quotes they are statement keywords.
		// (INSERT and REPLACE are also functions, and can't follow WITH.)
		for _, w := range words {
			if w == "UPDATE" || w == "DELETE" {
				return "WITH … " + w + " writes"
			}
		}
	case "CHECKSUM":
		if len(words) < 2 || words[1] != "TABLE" {
			return "CHECKSUM is only a read as CHECKSUM TABLE"
		}
	case "ANALYZE":
		// MariaDB: ANALYZE [FORMAT=JSON] <statement> runs the statement.
		if r := analyzed(skipFormat(words[1:])); r != "" {
			return r
		}
	case "EXPLAIN", "DESCRIBE", "DESC":
		// MySQL: EXPLAIN ANALYZE [FORMAT=TREE] <statement> runs the statement;
		// plain EXPLAIN only plans it.
		if rest := skipFormat(words[1:]); len(rest) > 0 && rest[0] == "ANALYZE" {
			if r := analyzed(skipFormat(rest[1:])); r != "" {
				return r
			}
		}
	}
	for i, w := range words {
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		switch {
		case w == "INTO":
			return "SELECT … INTO writes a file or variable"
		case w == "FOR" && (next == "UPDATE" || next == "SHARE"), w == "LOCK":
			return "the query locks rows"
		}
	}
	return ""
}

// analyzed checks the statement after ANALYZE, which the server runs.
func analyzed(rest []string) string {
	switch {
	case len(rest) > 0 && rest[0] == "SELECT":
		return ""
	case len(rest) > 0 && rest[0] == "TABLE":
		return "ANALYZE TABLE writes index statistics"
	}
	return "ANALYZE runs the statement; only ANALYZE SELECT is a read"
}

// skipFormat drops a leading FORMAT=<name> (split into two words).
func skipFormat(words []string) []string {
	if len(words) >= 2 && words[0] == "FORMAT" {
		return words[2:]
	}
	return words
}

// split returns the upper-cased words of each non-empty statement, or a
// reason why the text can't be judged. A statement must start with a word,
// optionally after opening parentheses.
func split(s string) ([][]string, string) {
	const notKeyword = "a statement does not start with a keyword"
	var stmts [][]string
	var cur []string
	var word strings.Builder
	flush := func() {
		if word.Len() > 0 {
			cur = append(cur, strings.ToUpper(word.String()))
			word.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			flush()
			if len(cur) == 0 {
				return nil, notKeyword
			}
			if i = closeQuote(s, i); i < 0 {
				return nil, "unterminated quote"
			}
		case c == '#' || c == '-' && strings.HasPrefix(s[i:], "--") && (i+2 == len(s) || isSpace(s[i+2])):
			flush()
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == '/' && strings.HasPrefix(s[i:], "/*"):
			flush()
			if strings.HasPrefix(s[i:], "/*!") || strings.HasPrefix(s[i:], "/*M!") {
				return nil, "executable comments (/*! … */) run their content"
			}
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return nil, "unterminated comment"
			}
			i += 2 + end + 1
		case c == '\\':
			return nil, "client commands (\\…) are not plain SQL"
		case c == ';':
			flush()
			if len(cur) > 0 {
				stmts = append(stmts, cur)
			}
			cur = nil
		case isWord(c):
			word.WriteByte(c)
		default:
			flush()
			if len(cur) == 0 && c != '(' && !isSpace(c) {
				return nil, notKeyword
			}
		}
	}
	flush()
	if len(cur) > 0 {
		stmts = append(stmts, cur)
	}
	return stmts, ""
}

// closeQuote returns the index of the quote closing the one at i, or -1.
// Backslash escapes apply inside '…' and "…"; a doubled quote is read as two
// adjacent quoted parts, which ends up the same.
func closeQuote(s string, i int) int {
	q := s[i]
	for j := i + 1; j < len(s); j++ {
		switch {
		case s[j] == '\\' && q != '`':
			j++
		case s[j] == q:
			return j
		}
	}
	return -1
}

func isWord(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v'
}
