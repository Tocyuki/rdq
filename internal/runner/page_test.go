package runner

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestLargeResult(t *testing.T) {
	const query = "WITH data AS (SELECT * FROM logs LIMIT 200) SELECT id, body FROM data ORDER BY id -- stable"
	const count = 120
	body := strings.Repeat("x", 16000) + ",\nend"
	var requests []string
	execute := func(_ context.Context, sql string) (*Result, time.Duration, error) {
		clause, ok := strings.CutPrefix(sql, query+"\n")
		var limit, offset int
		if _, err := fmt.Sscanf(clause, "LIMIT %d OFFSET %d", &limit, &offset); !ok || err != nil || limit <= 0 || offset > count {
			t.Fatalf("unexpected SQL %q", sql)
		}
		requests = append(requests, clause)
		end := min(count, offset+limit)
		if (end-offset)*len(body) > 1<<20 {
			return nil, 0, errors.New("Database response exceeded size limit")
		}
		r := &Result{Columns: []string{"id", "body"}}
		for i := offset; i < end; i++ {
			r.Rows = append(r.Rows, []any{int64(i), body})
		}
		return r, 0, nil
	}
	var out bytes.Buffer
	if err := StreamCSV(t.Context(), execute, query, 100, &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(requests, ";"); got != "LIMIT 100 OFFSET 0;LIMIT 50 OFFSET 0;LIMIT 50 OFFSET 50;LIMIT 50 OFFSET 100" {
		t.Fatal(got)
	}
	records, err := csv.NewReader(&out).ReadAll()
	if err != nil || len(records) != count+1 || records[0][0] != "id" {
		t.Fatalf("%d records, %v", len(records), err)
	}
	for i, row := range records[1:] {
		if row[0] != fmt.Sprint(i) || row[1] != body {
			t.Fatalf("invalid row %d", i)
		}
	}
	page, err := ReadPage(t.Context(), execute, query, 10, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Rows) != 100 || page.Rows[0][0] != int64(10) || page.Rows[99][0] != int64(109) {
		t.Fatal("incomplete display page")
	}
}

func TestPagingRejectsUnsafeOrUnorderedQueries(t *testing.T) {
	for _, sql := range []string{"DELETE FROM t ORDER BY id", "WITH x AS (DELETE FROM t RETURNING id) SELECT * FROM x ORDER BY id", "SELECT 1 ORDER BY 1; SELECT 2 ORDER BY 1", "SELECT 'ORDER BY id'", "SELECT * FROM (SELECT * FROM t ORDER BY id) t", "SELECT * FROM t ORDER BY id LIMIT 2", "SELECT * FROM t ORDER BY id OFFSET 1", "SELECT * FROM t ORDER BY id FOR UPDATE", "SELECT * FROM t ORDER BY id FETCH FIRST 1 ROW ONLY"} {
		if _, err := ReadPage(t.Context(), nil, sql, 0, 10); err == nil {
			t.Errorf("accepted %s", sql)
		}
	}
}

func TestPagedFailures(t *testing.T) {
	const sql = "SELECT id FROM t ORDER BY id; -- end"
	for _, tc := range []struct {
		message string
		calls   int
	}{{"Database response exceeded size limit", 3}, {"permission denied", 1}} {
		calls := 0
		cause := errors.New(tc.message)
		err := StreamCSV(t.Context(), func(_ context.Context, q string) (*Result, time.Duration, error) {
			calls++
			if !strings.HasPrefix(q, "SELECT id FROM t ORDER BY id\nLIMIT ") {
				t.Fatal(q)
			}
			return nil, 0, cause
		}, sql, 4, io.Discard)
		if !errors.Is(err, cause) || calls != tc.calls {
			t.Fatalf("%v after %d calls", err, calls)
		}
	}
}
