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
