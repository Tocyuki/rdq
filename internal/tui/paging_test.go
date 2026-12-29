package tui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata"
	tea "github.com/charmbracelet/bubbletea"
)

type pageHTTPClient func(*http.Request) (*http.Response, error)

func (f pageHTTPClient) Do(req *http.Request) (*http.Response, error) { return f(req) }

func TestPagedResults(t *testing.T) {
	const query = "SELECT id FROM items ORDER BY id"
	var requests []string
	rowCount := 100
	cfg := aws.Config{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, HTTPClient: pageHTTPClient(func(req *http.Request) (*http.Response, error) {
		var body struct{ SQL string }
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		requests = append(requests, strings.Join(strings.Fields(body.SQL), " "))
		if len(requests) == 1 {
			return &http.Response{StatusCode: 400, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"__type":"DatabaseErrorException","message":"Database response exceeded size limit"}`))}, nil
		}
		if len(requests) <= 3 {
			rowCount = 50
		}
		rows := strings.TrimSuffix(strings.Repeat(`[{"longValue":1}],`, rowCount), ",")
		response := `{"columnMetadata":[{"name":"id"}],"records":[` + rows + `]}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	m := newModel(rdsdata.NewFromConfig(cfg), target{}, nil, nil, "", "", cfg)
	m.width, m.height = 120, 40
	m.layout()
	m.editor.SetValue(query)
	press := func(key tea.KeyMsg) {
		next, cmd := m.Update(key)
		m = next.(Model)
		if !m.executing {
			return
		}
		for _, c := range cmd().(tea.BatchMsg) {
			if result, ok := c().(sessionScopedMsg); ok {
				next, _ = m.Update(result)
				m = next.(Model)
				if m.lastErr != nil {
					t.Fatal(m.lastErr)
				}
				return
			}
		}
		t.Fatal("no execution result")
	}
	prev := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("[")}
	next := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")}
	press(tea.KeyMsg{Type: tea.KeyF10})
	if !strings.Contains(m.renderFooter(), "page 1") || !strings.Contains(m.renderFooter(), "export page") {
		t.Fatal(m.renderFooter())
	}
	press(prev)
	m.editor.SetValue("SELECT id FROM changed ORDER BY id")
	rowCount = 3
	press(next)
	if !strings.Contains(m.renderFooter(), "page 2 (last)") || len(m.result.Rows) != 3 {
		t.Fatal(m.renderFooter())
	}
	press(next)
	rowCount = 50
	press(prev)
	rowCount = 0
	press(next)
	press(next)
	if len(m.result.Rows) != 100 || !strings.Contains(m.renderFooter(), "last page") {
		t.Fatal(m.renderFooter())
	}
	if len(requests) != 7 {
		t.Fatal(requests)
	}
	for i, clause := range []string{"100 OFFSET 0", "50 OFFSET 0", "50 OFFSET 50", "50 OFFSET 100", "50 OFFSET 0", "50 OFFSET 50", "50 OFFSET 100"} {
		if requests[i] != query+" LIMIT "+clause {
			t.Errorf("request %d: %s", i, requests[i])
		}
	}
	press(tea.KeyMsg{Type: tea.KeyF5})
	press(next)
	if len(requests) != 8 || strings.Contains(m.renderFooter(), "page") {
		t.Fatalf("%v %s", requests, m.renderFooter())
	}
}

func TestPrefetchReuse(t *testing.T) {
	for _, timing := range []string{"cached", "pending", "cancelled", "session reset", "new query"} {
		t.Run(timing, func(t *testing.T) {
			calls := 0
			cfg := aws.Config{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, HTTPClient: pageHTTPClient(func(req *http.Request) (*http.Response, error) {
				calls++
				response := `{"columnMetadata":[{"name":"id"}],"records":[[{"longValue":42}]]}`
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
			})}
			m := newModel(rdsdata.NewFromConfig(cfg), target{}, nil, nil, "", "", cfg)
			update := func(msg tea.Msg) tea.Cmd {
				next, cmd := m.Update(msg)
				m = next.(Model)
				return cmd
			}
			update(tea.WindowSizeMsg{Width: 120, Height: 40})
			old := makeResult(1, 100)
			update(executeMsg{SQL: "SELECT id FROM items ORDER BY id", Result: old, Page: &resultPage{fresh: true}})
			pending := update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("P")})()
			nextKey := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")}
			switch timing {
			case "cached":
				update(pending)
				if m.result != old {
					t.Fatal("background fetch changed visible page")
				}
				for _, cmd := range update(nextKey)().(tea.BatchMsg) {
					update(cmd())
				}
			case "pending":
				update(nextKey)
				update(pending)
			case "cancelled":
				update(nextKey)
				update(tea.KeyMsg{Type: tea.KeyEsc})
				update(pending)
				if m.result != old || m.executing {
					t.Fatal("late result applied after Esc")
				}
				return
			case "session reset":
				m.resetSessionState()
				update(pending)
				if m.result != nil || m.prefetched != nil || m.prefetchEnabled {
					t.Fatal("prefetch leaked into next session")
				}
				return
			case "new query":
				m.editor.SetValue("SELECT id FROM other ORDER BY id")
				update(tea.KeyMsg{Type: tea.KeyF10})
				update(pending)
				if !m.executing || m.result != old || m.prefetched != nil {
					t.Fatal("late result replaced running query")
				}
				m.cancelSQL()
				return
			}
			if calls != 1 || m.executing || len(m.result.Rows) != 1 || m.result.Rows[0][0] != int64(42) {
				t.Fatalf("calls=%d executing=%v result=%v", calls, m.executing, m.result)
			}
		})
	}
}

func TestCancelInFlightSQL(t *testing.T) {
	entered := make(chan struct{})
	cfg := aws.Config{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, HTTPClient: pageHTTPClient(func(req *http.Request) (*http.Response, error) {
		close(entered)
		<-req.Context().Done()
		return nil, req.Context().Err()
	})}
	m := newModel(rdsdata.NewFromConfig(cfg), target{}, nil, nil, "", "", cfg)
	m.editor.SetValue("SELECT 1")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyF5})
	done := make(chan tea.Msg, 1)
	go func() {
		for _, c := range cmd().(tea.BatchMsg) {
			if msg, ok := c().(sessionScopedMsg); ok {
				done <- msg
			}
		}
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("query did not start")
	}
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyEsc})
	select {
	case late := <-done:
		next, _ = next.Update(late)
		m = next.(Model)
		if m.executing || m.lastErr != nil || !strings.Contains(m.renderFooter(), "may still run") {
			t.Fatal(m.renderFooter())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Esc did not cancel request")
	}
}

func TestFailedPageCopiesVisibleError(t *testing.T) {
	m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
	var copied string
	m.writeClipboard = func(s string) error { copied = s; return nil }
	send := func(msg tea.Msg) { next, _ := m.Update(msg); m = next.(Model) }
	send(tea.WindowSizeMsg{Width: 90, Height: 28})
	send(executeMsg{Result: makeResult(2, 100), Page: &resultPage{fresh: true}})
	send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("]")})
	send(executeMsg{Err: errors.New("page unavailable"), Page: &resultPage{offset: 100}, request: m.activeSQL})
	for range 2 {
		send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
	}
	if copied != "page unavailable" || !strings.Contains(m.renderResults(), copied) {
		t.Fatalf("copied %q while showing %q", copied, m.renderResults())
	}
	send(tea.KeyMsg{Type: tea.KeyEsc})
	if !strings.Contains(m.renderResults(), "v0_0") {
		t.Fatal(m.renderResults())
	}
}
