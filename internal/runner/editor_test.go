package runner

import (
	"strings"
	"testing"
)

func TestStatementAt(t *testing.T) {
	sql := "SELECT 'a;''b';\n/* ; */ SELECT '東京' -- ;\nFROM cities;"
	for _, tc := range []struct {
		cursor int
		want   string
	}{
		{0, "SELECT 'a;''b'"},
		{strings.IndexByte(sql, '\n'), "SELECT 'a;''b'"},
		{strings.Index(sql, "東京"), "/* ; */ SELECT '東京' -- ;\nFROM cities"},
		{len(sql), "/* ; */ SELECT '東京' -- ;\nFROM cities"},
	} {
		got, err := StatementAt(sql, tc.cursor)
		if err != nil || got != tc.want {
			t.Errorf("at %d got %q, %v", tc.cursor, got, err)
		}
	}
	for _, sql := range []string{"-- only a comment", "SELECT $$a;b$$; SELECT 2", "SELECT 1; SELECT 'unfinished", "SELECT 1 # ; SELECT 2"} {
		if got, err := StatementAt(sql, 0); err == nil {
			t.Errorf("%q: unexpected %q", sql, got)
		}
	}
}

func TestFormatSQL(t *testing.T) {
	sql := "select ' FROM ; ' as x, (select val from t) FROM a LEFT JOIN b ON a.k=b.k /* WHERE id */ where x=2 order by x; SELECT 2 -- where x"
	want := "select ' FROM ; ' as x, (select val from t)\nFROM a\nLEFT JOIN b ON a.k=b.k /* WHERE id */\nwhere x=2\norder by x;\nSELECT 2 -- where x"
	for _, input := range []string{sql, want} {
		got, err := FormatSQL(input)
		if err != nil || got != want {
			t.Errorf("%q, %v", got, err)
		}
	}
	for _, input := range []string{"select 'unfinished", "select (x from t", "select $$x FROM t$$", "select 1 # WHERE id"} {
		if got, err := FormatSQL(input); err == nil {
			t.Errorf("%q: unsafe format %q", input, got)
		}
	}
}
