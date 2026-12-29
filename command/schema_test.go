package command

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

type schemaHTTP func(*http.Request) (*http.Response, error)

func (f schemaHTTP) Do(r *http.Request) (*http.Response, error) { return f(r) }

func TestCommandSchema(t *testing.T) {
	for _, tc := range []struct {
		action, name, version string
		code                  int
		key                   string
		count                 int
	}{
		{"tables", "", "", 0, "tables", 3},
		{"describe", "public.users", "", 0, "columns", 2},
		{"search", "MAIL", "", 0, "columns", 1},
		{"search", "unknown", "", 0, "columns", 0},
		{"describe", "users", "", exitUsage, "AMBIGUOUS_TABLE", 0},
		{"describe", "absent", "", exitError, "NOT_FOUND", 0},
		{"relations", "", "", exitUsage, "INVALID_ARGUMENT", 0},
		{"relations", "public.users", "PostgreSQL 16", 0, "relations", 2},
		{"relations", "public.users", "8.0.37", 0, "relations", 2},
	} {
		t.Run(tc.action+"_"+tc.name+tc.version, func(t *testing.T) {
			client := schemaHTTP(func(req *http.Request) (*http.Response, error) {
				var query struct {
					SQL        string
					Parameters []struct {
						Name  string
						Value struct{ StringValue string }
					}
				}
				if err := json.NewDecoder(req.Body).Decode(&query); err != nil {
					t.Fatal(err)
				}
				var rows [][]string
				switch {
				case strings.Contains(query.SQL, "information_schema.COLUMNS"):
					rows = [][]string{{"archive", "users", "id", "integer"}, {"public", "orders", "uid", "integer"}, {"public", "users", "id", "integer"}, {"public", "users", "email", "text"}}
				case query.SQL == "SELECT VERSION()":
					rows = [][]string{{tc.version}}
				default:
					table := "information_schema.KEY_COLUMN_USAGE"
					if strings.HasPrefix(tc.version, "PostgreSQL") {
						table = "pg_catalog.pg_constraint"
					}
					if !strings.Contains(query.SQL, table) || strings.Contains(query.SQL, "users") || len(query.Parameters) != 2 || query.Parameters[0].Value.StringValue != "public" || query.Parameters[1].Value.StringValue != "users" {
						t.Fatalf("unexpected metadata query: %+v", query)
					}
					rows = [][]string{
						{"incoming", "public", "orders", "uid", "public", "users", "id"},
						{"outgoing", "public", "users", "id", "archive", "users", "id"},
						{"hidden", "private", "orders", "uid", "public", "users", "id"},
					}
				}
				records := make([][]map[string]string, len(rows))
				for i, row := range rows {
					for _, s := range row {
						records[i] = append(records[i], map[string]string{"stringValue": s})
					}
				}
				data, err := json.Marshal(map[string]any{"records": records})
				if err != nil {
					t.Fatal(err)
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(data))}, nil
			})
			g := &Globals{AWSConfig: aws.Config{HTTPClient: client, Credentials: aws.AnonymousCredentials{}, Region: "us-east-1"}, ClusterArn: "arn:cluster", SecretArn: "arn:secret", Database: "db"}
			var out bytes.Buffer
			code := runSchema(&SchemaCmd{Action: tc.action, Name: tc.name}, g, &out)
			var res map[string]any
			if err := json.Unmarshal(out.Bytes(), &res); err != nil || code != tc.code || res["ok"] != (code == 0) {
				t.Fatalf("code=%d response=%s", code, out.String())
			}
			if code != 0 {
				if res["error"].(map[string]any)["code"] != tc.key {
					t.Fatal(out.String())
				}
			} else if len(res[tc.key].([]any)) != tc.count || strings.Contains(out.String(), "hidden") {
				t.Fatal(out.String())
			}
		})
	}
}
