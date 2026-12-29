package tui

import (
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestFormatWrappedSelection(t *testing.T) {
	m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
	m.editor.SetWidth(14)
	first := "SELECT '東京東京東京' FROM cities"
	m.editor.SetValue(first + "; SELECT 2\nFROM t")
	m.editor.CursorStart()
	m.editor.CursorUp()
	m.editor.SetCursor(len([]rune(first)) - 1)
	if m.editor.LineInfo().RowOffset == 0 {
		t.Fatal("expected wrapped text")
	}
	if got, err := m.currentStatement(); err != nil || got != first {
		t.Fatalf("%q %v", got, err)
	}
	m.formatEditor()
	if got, err := m.currentStatement(); err != nil || got != "SELECT '東京東京東京'\nFROM cities" {
		t.Fatalf("%q %v", got, err)
	}
	if got := m.editor.Value(); got != "SELECT '東京東京東京'\nFROM cities;\nSELECT 2\nFROM t" {
		t.Fatal(got)
	}
}

func TestFormatKeepsInputOnFailure(t *testing.T) {
	m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
	for _, sql := range []string{"SELECT 'unfinished FROM x", strings.Repeat("SELECT a FROM b;\n", 5100)} {
		m.editor.SetValue(sql)
		m.formatEditor()
		if m.editor.Value() != sql {
			t.Fatal("editor changed on error")
		}
	}
}
