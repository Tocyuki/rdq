package runner

import (
	"errors"
	"slices"
	"strings"
)

var errAmbiguousSQL = errors.New("SQL contains an unterminated token or ambiguous dialect syntax")

// StatementAt takes a byte offset in the original editor buffer.
func StatementAt(sql string, cursor int) (string, error) {
	if cursor < 0 || cursor > len(sql) {
		return "", ErrEmptySQL
	}
	parts := splitSQLStatements(dialectPostgres, sql)
	for _, d := range allDialects {
		if hasUnterminatedToken(d, sql) || !slices.Equal(parts, splitSQLStatements(d, sql)) {
			return "", errAmbiguousSQL
		}
	}
	for i, part := range parts {
		if cursor <= len(part) {
			if i > 0 && cursor == 0 && (part == "" || part[0] == '\n' || part[0] == ' ' || part[0] == '\t') {
				part = parts[i-1]
			}
			for _, d := range allDialects {
				if isBlankSQL(d, part) {
					return "", ErrEmptySQL
				}
			}
			return strings.TrimSpace(part), nil
		}
		cursor -= len(part) + 1
	}
	return "", ErrEmptySQL
}

// FormatSQL replaces single spaces with line breaks so cursor offsets survive.
func FormatSQL(sql string) (string, error) {
	if strings.TrimSpace(sql) == "" {
		return "", ErrEmptySQL
	}
	var formatted string
	for _, d := range allDialects {
		candidate, ok := formatClauses(d, sql)
		if !ok || (formatted != "" && candidate != formatted) {
			return "", errAmbiguousSQL
		}
		formatted = candidate
	}
	return formatted, nil
}

func formatClauses(d dialect, sql string) (string, bool) {
	out := []byte(sql)
	for i := 0; i < len(sql); {
		if next, skip, terminated := skipSQLNoiseAt(d, sql, i); skip {
			if !terminated {
				return "", false
			}
			i = next
			continue
		}
		switch sql[i] {
		case '(':
			end, ok := scanSQLBalanced(d, sql, i)
			if !ok {
				return "", false
			}
			i = end + 1
			continue
		case ')':
			return "", false
		}
		if !isSQLIdentByte(sql[i]) {
			i++
			continue
		}
		start := i
		for i < len(sql) && isSQLIdentByte(sql[i]) {
			i++
		}
		if start == 0 || sql[start-1] != ' ' {
			continue
		}
		before := strings.TrimRight(sql[:start], " ")
		if before == "" || strings.HasSuffix(before, "\n") {
			continue
		}
		switch strings.ToUpper(sql[start:i]) {
		case "FROM", "WHERE", "GROUP", "HAVING", "ORDER", "LIMIT", "OFFSET", "RETURNING", "VALUES", "SET", "UNION", "INTERSECT", "EXCEPT", "LEFT", "RIGHT", "FULL", "INNER", "CROSS":
		case "JOIN":
			prev := before[strings.LastIndexAny(before, " \n\t")+1:]
			switch strings.ToUpper(prev) {
			case "LEFT", "RIGHT", "FULL", "INNER", "CROSS", "OUTER", "NATURAL":
				continue
			}
		default:
			if !strings.HasSuffix(before, ";") {
				continue
			}
		}
		out[start-1] = '\n'
	}
	return string(out), true
}
