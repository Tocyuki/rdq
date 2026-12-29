package command

import (
	"context"
	"io"
	"os"
	"strings"

	"github.com/Tocyuki/rdq/internal/schema"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata"
)

type SchemaCmd struct {
	Action string `arg:"" enum:"tables,describe,search,relations" help:"tables, describe TABLE, search TERM, or relations TABLE."`
	Name   string `arg:"" optional:"" help:"Exact table or schema.table name, or a substring for search."`
	JSON   bool   `name:"json" help:"Emit compact JSON (default)."`
}

func (c *SchemaCmd) Run(g *Globals) error {
	os.Exit(runSchema(c, g, os.Stdout))
	return nil
}

type schemaTable struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
}

func runSchema(c *SchemaCmd, g *Globals, w io.Writer) int {
	switch c.Action {
	case "tables":
		if c.Name != "" {
			return AgentFailure(w, exitUsage, "INVALID_ARGUMENT", "tables takes no argument", "rdq schema tables")
		}
	case "search", "describe", "relations":
		if strings.TrimSpace(c.Name) == "" {
			return AgentFailure(w, exitUsage, "INVALID_ARGUMENT", "missing name or search term", "rdq schema --help")
		}
	default:
		return AgentFailure(w, exitUsage, "INVALID_ARGUMENT", "unknown schema action", "rdq schema --help")
	}

	ctx, cancel := context.WithTimeout(context.Background(), schema.FetchTimeout)
	defer cancel()
	client := rdsdata.NewFromConfig(g.AWSConfig)
	snap, err := schema.Fetch(ctx, client, g.ClusterArn, g.SecretArn, g.Database)
	if err != nil {
		return agentExecutionError(w, err)
	}
	response := map[string]any{"ok": true, "action": c.Action}
	tables := []schemaTable{}
	columns := []schema.Column{}
	term := strings.ToLower(c.Name)
	for _, col := range snap.Columns {
		table := schemaTable{col.Schema, col.Table}
		qualified := table.Schema + "." + table.Table
		if c.Action == "search" {
			if strings.Contains(strings.ToLower(qualified), term) || strings.Contains(strings.ToLower(col.Name), term) {
				columns = append(columns, col)
			}
			continue
		}
		if c.Action != "tables" && c.Name != qualified && c.Name != table.Table {
			continue
		}
		if len(tables) == 0 || tables[len(tables)-1] != table {
			tables = append(tables, table)
		}
		if c.Action == "describe" {
			columns = append(columns, col)
		}
	}
	if c.Action == "describe" || c.Action == "relations" {
		if len(tables) == 0 {
			return AgentFailure(w, exitError, "NOT_FOUND", "table not found or not visible", "rdq schema tables")
		}
		if len(tables) > 1 {
			return AgentFailure(w, exitUsage, "AMBIGUOUS_TABLE", "multiple tables match", "Use schema.table")
		}
	}
	switch c.Action {
	case "tables":
		response["tables"] = tables
	case "relations":
		relations, err := snap.Relations(ctx, client, g.SecretArn, tables[0].Schema, tables[0].Table)
		if err != nil {
			return agentExecutionError(w, err)
		}
		response["relations"] = relations
	default:
		response["columns"] = columns
	}
	return agentJSON(w, response)
}
