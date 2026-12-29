package pi

import (
	"strings"
	"testing"
)

func TestReadReply(t *testing.T) {
	const final = `{"type":"message_end","message":{"role":"assistant","stopReason":"stop","content":[{"type":"thinking","text":"private"},{"type":"text","text":"SELECT 1"}]}}`
	const settled = `{"type":"agent_settled","aborted":false}`
	for _, tc := range []struct{ name, input, want string }{
		{"success", `{"type":"message_end","message":{"role":"user","content":"prompt"}}` + final + settled, "SELECT 1"},
		{"aborted", final + `{"type":"agent_settled","aborted":true}`, ""},
		{"truncated", strings.Replace(final, "stop\"", "length\"", 1) + settled, ""},
		{"unfinished", final, ""},
		{"retry", final + `{"type":"agent_start"}` + settled, ""},
		{"invalid", final + settled + "bad", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readReply(strings.NewReader(tc.input))
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}
