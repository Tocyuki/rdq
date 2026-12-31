package tui

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Tocyuki/rdq/internal/runner"
	"github.com/Tocyuki/rdq/internal/schema"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata"
	tea "github.com/charmbracelet/bubbletea"
)

func TestStatementKeyUsesGuards(t *testing.T) {
	m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
	m.isReadOnly = true
	m.editor.SetValue("SELECT 1;\nDELETE FROM items;")
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyF4})
	m = next.(Model)
	if m.pendingConfirmSQL != "DELETE FROM items" || m.executing {
		t.Fatalf("unexpected confirmation: %q", m.pendingConfirmSQL)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, c := range cmd().(tea.BatchMsg) {
		if result, ok := c().(sessionScopedMsg); ok {
			rec := result.msg.(executeMsg)
			if !errors.Is(rec.Err, runner.ErrWriteBlocked) || rec.SQL != "DELETE FROM items" {
				t.Fatal(rec)
			}
			return
		}
	}
	t.Fatal("missing execution")
}

func TestRefreshSchemaShortcut(t *testing.T) {
	t.Setenv("RDQ_SCHEMA_DIR", t.TempDir())
	var calls int
	cfg := aws.Config{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, HTTPClient: pageHTTPClient(func(req *http.Request) (*http.Response, error) {
		calls++
		response := `{"records":[[{"stringValue":"public"},{"stringValue":"users"},{"stringValue":"email"},{"stringValue":"text"}]]}`
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	tgt := target{cluster: "cluster", database: "db", secret: "secret"}
	m := newModel(rdsdata.NewFromConfig(cfg), tgt, nil, nil, "", "", cfg)
	m.width, m.height = 90, 35
	m.layout()
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyF12})
	next, _ = next.Update(cmd())
	next, _ = next.Update(tea.KeyMsg{Type: tea.KeyF2})
	if !strings.Contains(next.View(), "public.users") {
		t.Fatal(next.View())
	}
	cached, err := schema.LoadCache("cluster", "db")
	if err != nil || cached == nil || len(cached.Columns) != 1 {
		t.Fatalf("cache %v %v", cached, err)
	}
	msg := fetchSchemaCmd(m.client, tgt)().(schemaLoadedMsg)
	if calls != 1 || msg.snapshot == nil || msg.snapshot.Columns[0].Name != "email" {
		t.Fatalf("%d requests, %v", calls, msg)
	}
}

func TestAskWaitsForUsableSchema(t *testing.T) {
	t.Setenv("RDQ_SCHEMA_DIR", t.TempDir())
	calls := 0
	cfg := aws.Config{Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, HTTPClient: pageHTTPClient(func(req *http.Request) (*http.Response, error) {
		calls++
		code := 400
		body := `{"__type":"InvalidSecretException","message":"The secret retrieved is missing the username or password."}`
		if calls == 2 {
			code = 200
			body = `{"records":[]}`
		}
		if calls >= 3 {
			code = 200
			body = `{"records":[[{"stringValue":"public"},{"stringValue":"organizations"},{"stringValue":"name"},{"stringValue":"text"}]]}`
		}
		return &http.Response{StatusCode: code, Header: http.Header{"X-Amzn-Errortype": []string{"InvalidSecretException"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	tgt := target{cluster: "test-cluster", secret: "app", database: "test"}
	m := newModel(rdsdata.NewFromConfig(cfg), tgt, nil, nil, "", "Japanese", cfg)
	m.ai.Provider = "codex"
	m.width, m.height = 112, 40
	m.layout()
	prompt := "組織の一覧を見たいです。"
	m.editor.SetValue("SELECT 1;")
	send := func(msg tea.Msg) { next, _ := m.Update(msg); m = next.(Model) }
	send(tea.KeyMsg{Type: tea.KeyCtrlG})
	m.askInput.SetValue(prompt)
	submit := func() { send(tea.KeyMsg{Type: tea.KeyEnter}) }
	blocked := func() {
		t.Helper()
		submit()
		if m.askExecuting || !m.askOpen || m.askInput.Value() != prompt || len(m.askChat) > 0 || m.editor.Value() != "SELECT 1;" {
			t.Fatal("unusable schema must preserve input and prevent generation")
		}
	}
	blocked()
	send(fetchSchemaCmd(m.client, tgt)())
	if calls != 1 || !strings.Contains(m.View(), `Ctrl+\`) {
		t.Fatalf("missing credential guidance: %s", m.View())
	}
	blocked()
	tgt.secret = "db"
	send(fetchSchemaCmd(m.client, tgt)())
	blocked()
	send(fetchSchemaCmd(m.client, tgt)())
	if !m.schemaReady() || !strings.Contains(m.snapshot.ToPrompt(), "TABLE organizations") {
		t.Fatal("missing schema after retry")
	}
	submit()
	if !m.askExecuting || m.askOpen || len(m.askChat) != 1 {
		t.Fatal("request did not resume")
	}
	tgt.secret = "another"
	fetchSchemaCmd(m.client, tgt)()
	if calls != 4 {
		t.Fatal("reused schema from another secret")
	}
}
