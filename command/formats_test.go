package command

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Tocyuki/rdq/internal/runner"
)

func TestRenderMachineFormats(t *testing.T) {
	for _, tc := range []struct {
		format      string
		compact     bool
		want, empty string
	}{
		{"json", true, "[{\"x\":\"one\\ntwo\"},{\"x\":null}]\n", "[]\n"},
		{"jsonl", false, "{\"x\":\"one\\ntwo\"}\n{\"x\":null}\n", ""},
	} {
		t.Run(tc.format, func(t *testing.T) {
			var out, diag bytes.Buffer
			render := func(r *runner.Result) error {
				out.Reset()
				diag.Reset()
				return renderResult(&out, &diag, r, tc.format, tc.compact)
			}
			r := &runner.Result{Columns: []string{"x"}, Rows: [][]any{{"one\ntwo"}, {nil}}, Updated: -1}
			if err := render(r); err != nil || out.String() != tc.want || diag.Len() != 0 {
				t.Fatalf("output=%q stderr=%q err=%v", out.String(), diag.String(), err)
			}
			if err := render(&runner.Result{Updated: 1}); err != nil || out.String() != tc.empty || diag.String() != "(1 row affected)\n" {
				t.Fatalf("output=%q stderr=%q err=%v", out.String(), diag.String(), err)
			}
			r.Columns = []string{"x", "x"}
			if err := render(r); err == nil || out.Len() != 0 {
				t.Fatalf("duplicate columns output=%q err=%v", out.String(), err)
			}
		})
	}
}

func TestStreamJSONL(t *testing.T) {
	var out bytes.Buffer
	const query = "SELECT id FROM items ORDER BY id"
	calls := 0
	execute := func(_ context.Context, sql string) (*runner.Result, time.Duration, error) {
		calls++
		rows := [][]any{{1}, {2}}
		if calls == 2 {
			if !strings.HasSuffix(sql, "OFFSET 2") || out.String() != "{\"id\":1}\n{\"id\":2}\n" {
				t.Fatalf("%s %q", sql, out.String())
			}
			rows = [][]any{{3}}
		} else if calls > 2 {
			t.Fatal("unexpected extra request")
		}
		return &runner.Result{Columns: []string{"id"}, Rows: rows}, 0, nil
	}
	if err := runner.StreamJSONL(t.Context(), execute, query, 2, &out); err != nil || out.String() != "{\"id\":1}\n{\"id\":2}\n{\"id\":3}\n" {
		t.Fatalf("%q %v", out.String(), err)
	}
	if err := runner.StreamJSONL(t.Context(), execute, "DELETE FROM items", 2, io.Discard); !errors.Is(err, runner.ErrInvalidPage) {
		t.Fatal(err)
	}
}
