package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Tocyuki/rdq/internal/runner"
	"github.com/Tocyuki/rdq/skills"
)

func TestSkillExamplesMatchAgentOutput(t *testing.T) {
	result := &runner.Result{Columns: []string{"id", "name"}, Rows: [][]any{{1, "Alice"}, {2, nil}, {3, "next"}}, Updated: -1}
	for _, tc := range []struct {
		path string
		run  func(io.Writer) int
		exit int
	}{
		{"SKILL.md", func(w io.Writer) int { return agentResult(w, &Globals{Limit: 2}, result, 12*time.Millisecond, "") }, 0},
		{"references/EXIT_CODES.md", func(w io.Writer) int {
			setupHistoryEnv(t)
			g := defaultGlobals()
			g.Agent = true
			return runExec(&ExecCmd{SQL: "DELETE FROM t", loadState: readOnlyState(nil)}, g, strings.NewReader(""), w, io.Discard)
		}, 3},
	} {
		doc, err := skills.FS.ReadFile("rdq-exec/" + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		_, tail, _ := strings.Cut(string(doc), "```json\n")
		example, _, _ := strings.Cut(tail, "\n```")
		var got, want any
		var out bytes.Buffer
		if code := tc.run(&out); code != tc.exit || json.Unmarshal([]byte(example), &want) != nil || json.Unmarshal(out.Bytes(), &got) != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: exit=%d got %s want %s", tc.path, code, out.String(), example)
		}
	}
}

func TestAgentLimitsAndColumnIdentity(t *testing.T) {
	r := &runner.Result{Columns: []string{"id", "id"}, Rows: [][]any{{1, 2}, {3, strings.Repeat("東京", 100)}, {5, 6}}, Updated: -1}
	for _, g := range []*Globals{{Limit: 3, Offset: 8, MaxBytes: 180}, {Limit: 2, Offset: 8, MaxRows: 1}, {MaxRows: 1}} {
		var out bytes.Buffer
		if code := agentResult(&out, g, r, 0, ""); code != 0 {
			t.Fatal(out.String())
		}
		var v agentResponse
		if err := json.Unmarshal(out.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if !v.OK || !v.HasMore || v.RowCount != 1 || len(v.Rows) != 1 || !reflect.DeepEqual(v.Columns, r.Columns) || !reflect.DeepEqual(v.Rows[0], []any{float64(1), float64(2)}) || out.Len() > 180 {
			t.Fatal(out.String())
		}
		if g.Limit > 0 && (v.NextOffset == nil || *v.NextOffset != 9) || g.Limit == 0 && v.NextOffset != nil {
			t.Fatal(out.String())
		}
	}
	var out bytes.Buffer
	if code := agentResult(&out, &Globals{MaxBytes: 1}, r, 0, ""); code != 1 || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), "OUTPUT_LIMIT") {
		t.Fatal(out.String())
	}
}

func TestAgentEmptyAndErrorResponses(t *testing.T) {
	var out bytes.Buffer
	if code := agentResult(&out, &Globals{}, &runner.Result{Updated: 4}, 0, ""); code != 0 || !strings.Contains(out.String(), `"columns":[],"rows":[],"row_count":0,"updated":4`) {
		t.Fatal(out.String())
	}
	out.Reset()
	if code := agentResult(&out, &Globals{}, &runner.Result{Rows: [][]any{{math.NaN()}}}, 0, ""); code != exitError || !strings.Contains(out.String(), "ENCODING_FAILED") {
		t.Fatal(out.String())
	}
	for err, want := range map[error]string{context.DeadlineExceeded: "TIMEOUT", errors.New("Database response exceeded size limit"): "RESULT_TOO_LARGE", errors.New("query failed"): "EXECUTION_FAILED"} {
		out.Reset()
		if code := agentExecutionError(&out, err); code == 0 || !strings.Contains(out.String(), want) || !json.Valid(out.Bytes()) {
			t.Fatal(out.String())
		}
	}
}
