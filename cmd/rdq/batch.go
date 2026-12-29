package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/Tocyuki/rdq/command"
	"github.com/Tocyuki/rdq/internal/state"
)

func agentRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--agent" || arg == "--agent=true" {
			return true
		}
	}
	return false
}

func failCLI(structured bool, exit int, code, message, hint string) {
	if structured {
		os.Exit(command.AgentFailure(os.Stdout, exit, code, message, hint))
	}
	fmt.Fprintln(os.Stderr, "rdq:", message)
	os.Exit(exit)
}

func validateOptions(name string, batch bool) error {
	if batch {
		if name == "tui" {
			return errors.New("choose a non-interactive command such as exec, ask or status")
		}
		for i, value := range []string{cli.Profile, cli.Cluster, cli.Secret, cli.Database} {
			if value == bareFlags[i].sentinel {
				return fmt.Errorf("%s requires a value in non-interactive mode", bareFlags[i].long)
			}
		}
	}
	if name == "exec" && batch && (strings.TrimSpace(cli.Exec.SQL) == "") == (cli.Exec.File == "") {
		return errors.New("provide exactly one SQL argument or --file")
	}
	query := name == "exec" || name == "ask"
	if cli.Compact && (!query || cli.Agent) {
		return errors.New("--compact requires exec or ask with -o json and without --agent")
	}
	if cli.Limit != 0 || cli.Offset != 0 || cli.MaxRows != 0 || cli.MaxBytes != 0 {
		if !query || !cli.Agent || (name == "ask" && cli.Ask.DryRun) {
			return errors.New("row and byte limits require --agent query execution")
		}
		if cli.Limit < 0 || cli.Offset < 0 || cli.MaxRows < 0 || cli.MaxBytes < 0 || cli.Offset > math.MaxInt-cli.Limit-1 {
			return errors.New("invalid row or byte bounds")
		}
		if cli.Offset > 0 && cli.Limit == 0 {
			return errors.New("--offset requires --limit")
		}
	}
	return nil
}

// Batch callers may override a target without changing the user's saved TUI selection.
func configureBatch(g *command.Globals) error {
	var ps state.ProfileState
	if g.Profile != "" {
		st, err := state.Load()
		if err != nil {
			return err
		}
		ps = st.Get(g.Profile)
	}
	g.ReadOnly = ps.IsReadOnly == nil || *ps.IsReadOnly
	g.Production = ps.IsProduction
	g.ClusterArn = cmp.Or(cli.Cluster, ps.Cluster)
	g.SecretArn = cli.Secret
	g.Database = cli.Database
	if g.ClusterArn == ps.Cluster {
		g.SecretArn = cmp.Or(g.SecretArn, ps.Secret)
		g.Database = cmp.Or(g.Database, ps.Database)
	}
	g.SecretArn = cmp.Or(g.SecretArn, ps.ClusterSecrets[g.ClusterArn])
	g.BedrockModel = cmp.Or(cli.BedrockModel, ps.BedrockModel)
	g.BedrockLanguage = cmp.Or(cli.BedrockLanguage, ps.BedrockLanguage)
	g.Missing = []string{}
	for i, v := range []string{g.ClusterArn, g.SecretArn, g.Database} {
		if strings.TrimSpace(v) == "" {
			g.Missing = append(g.Missing, bareFlags[i+1].long)
		}
	}
	return nil
}
