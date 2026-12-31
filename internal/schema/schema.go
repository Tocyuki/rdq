// Package schema fetches and caches database table/column metadata from
// information_schema so the TUI can include schema context in AI prompts.
//
// The cache lives at ~/.rdq/schema/<sha256(cluster:database)[:16]>.json
// (overridable via RDQ_SCHEMA_DIR). There is no automatic TTL — users can
// manually delete a cache file to force a re-fetch.
package schema

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Tocyuki/rdq/internal/fsutil"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata/types"
)

// Column is one row from information_schema.columns flattened into a struct.
type Column struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
	Name   string `json:"name"`
	Type   string `json:"type"`
}

// Snapshot captures the full set of columns for one (cluster, database) pair
// at a point in time.
type Snapshot struct {
	// SecretHash identifies the credentials ARN, never the credential value.
	SecretHash string    `json:"secret_hash,omitempty"`
	Version    int       `json:"version,omitempty"`
	Cluster    string    `json:"cluster"`
	Database   string    `json:"database"`
	FetchedAt  time.Time `json:"fetched_at"`
	Columns    []Column  `json:"columns"`
}

// Different database users can see different columns on the same cluster.
func secretHash(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}

func (s *Snapshot) MatchesSecret(secret string) bool {
	return s != nil && s.SecretHash == secretHash(secret)
}

// PostgreSQL's public schema can belong to pg_database_owner. Filter
// catalogs by name so application tables remain visible regardless of owner.
// Query columns directly: the schemata view may be more restrictive.
const fetchQuery = `SELECT TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME, DATA_TYPE
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA NOT IN ('information_schema', 'pg_catalog', 'pg_toast', 'mysql', 'performance_schema', 'sys', 'rdsadmin')
ORDER BY TABLE_SCHEMA, TABLE_NAME, ORDINAL_POSITION`

// FetchTimeout is the overall budget for one Fetch (all pages).
const FetchTimeout = 2 * time.Minute

// snapshotVersion is bumped whenever Snapshot gains data that older caches
// lack. LoadCache treats an older cache as a miss so it is refetched once
// automatically.
const snapshotVersion = 3

// fetchPageSize bounds the rows per ExecuteStatement call. The Data API
// rejects responses larger than 1 MB, which a single unpaged
// information_schema query exceeds on large databases; 2000 short rows
// stay far below that.
const fetchPageSize = 2000

// execFunc runs one SQL statement; it is the seam that lets tests drive
// the paging logic without a Data API client.
type execFunc func(ctx context.Context, sql string) (*rdsdata.ExecuteStatementOutput, error)

// Fetch reads the visible application columns in pages.
func Fetch(ctx context.Context, client *rdsdata.Client, cluster, secret, database string) (*Snapshot, error) {
	exec := func(ctx context.Context, sql string) (*rdsdata.ExecuteStatementOutput, error) {
		return executeFetch(ctx, client, cluster, secret, database, sql)
	}
	snap, err := fetchWith(ctx, exec, cluster, database)
	if err != nil {
		return nil, err
	}
	snap.SecretHash = secretHash(secret)
	return snap, nil
}

func fetchWith(ctx context.Context, exec execFunc, cluster, database string) (*Snapshot, error) {
	records, err := fetchAllPages(ctx, exec, fetchQuery)
	if err != nil {
		return nil, fmt.Errorf("fetch information_schema: %w", err)
	}

	snapshot := &Snapshot{
		Version:   snapshotVersion,
		Cluster:   cluster,
		Database:  database,
		FetchedAt: time.Now().UTC(),
	}
	for _, record := range records {
		if len(record) < 4 {
			continue
		}
		col := Column{
			Schema: stringField(record[0]),
			Table:  stringField(record[1]),
			Name:   stringField(record[2]),
			Type:   stringField(record[3]),
		}
		if col.Table == "" || col.Name == "" {
			continue
		}
		snapshot.Columns = append(snapshot.Columns, col)
	}
	return snapshot, nil
}

// fetchAllPages runs base (which must end in a deterministic ORDER BY)
// repeatedly with LIMIT/OFFSET until a short page signals the end.
func fetchAllPages(ctx context.Context, exec execFunc, base string) ([][]types.Field, error) {
	var all [][]types.Field
	for offset := 0; ; offset += fetchPageSize {
		out, err := exec(ctx, fmt.Sprintf("%s\nLIMIT %d OFFSET %d", base, fetchPageSize, offset))
		if err != nil {
			return nil, err
		}
		all = append(all, out.Records...)
		if len(out.Records) != fetchPageSize {
			return all, nil
		}
	}
}

// executeFetch runs one page of schema introspection.
func executeFetch(ctx context.Context, client *rdsdata.Client, cluster, secret, database, sql string) (*rdsdata.ExecuteStatementOutput, error) {
	return client.ExecuteStatement(ctx, &rdsdata.ExecuteStatementInput{
		ResourceArn:           aws.String(cluster),
		SecretArn:             aws.String(secret),
		Database:              aws.String(database),
		Sql:                   aws.String(sql),
		IncludeResultMetadata: true,
	})
}

// stringField extracts a string value from an RDS Data API Field, returning
// the empty string for any non-string variant.
func stringField(f types.Field) string {
	if v, ok := f.(*types.FieldMemberStringValue); ok {
		return v.Value
	}
	return ""
}

// LoadCache reads a previously-saved Snapshot from disk. A missing file is
// not an error; callers can interpret nil as "no cache yet".
func LoadCache(cluster, database string) (*Snapshot, error) {
	path, err := cachePath(cluster, database)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read schema cache %s: %w", path, err)
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("parse schema cache %s: %w", path, err)
	}
	if s.Version < snapshotVersion {
		// Written by an older rdq in an outdated format: report a miss and
		// let the caller refetch.
		return nil, nil
	}
	return &s, nil
}

// SaveCache writes a snapshot to disk atomically (tempfile + rename) so a
// concurrent reader never sees a half-written file.
func SaveCache(s *Snapshot) error {
	if s == nil {
		return errors.New("nil snapshot")
	}
	path, err := cachePath(s.Cluster, s.Database)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal snapshot: %w", err)
	}
	return fsutil.WriteFileAtomic(path, data, 0o600)
}

// cachePath returns the on-disk path for a (cluster, database) snapshot. The
// directory is RDQ_SCHEMA_DIR if set, otherwise ~/.rdq/schema/.
func cachePath(cluster, database string) (string, error) {
	dir := os.Getenv("RDQ_SCHEMA_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		dir = filepath.Join(home, ".rdq", "schema")
	}
	hash := sha256.Sum256([]byte(cluster + ":" + database))
	name := hex.EncodeToString(hash[:])[:16] + ".json"
	return filepath.Join(dir, name), nil
}

// ToPrompt formats the snapshot as a CREATE TABLE-style listing suitable for
// embedding in an LLM system prompt. The output groups columns by table and
// lists "name type" for each. Schemas other than "public" or the database
// itself are prefixed.
func (s *Snapshot) ToPrompt() string {
	if s == nil || len(s.Columns) == 0 {
		return "(no schema available)"
	}

	type tableKey struct{ schema, table string }
	groups := map[tableKey][]Column{}
	keys := make([]tableKey, 0)
	for _, c := range s.Columns {
		k := tableKey{c.Schema, c.Table}
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], c)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].schema != keys[j].schema {
			return keys[i].schema < keys[j].schema
		}
		return keys[i].table < keys[j].table
	})

	var b strings.Builder
	for _, k := range keys {
		fullName := k.table
		if k.schema != "" && k.schema != "public" && k.schema != s.Database {
			fullName = k.schema + "." + k.table
		}
		fmt.Fprintf(&b, "TABLE %s (\n", fullName)
		for i, col := range groups[k] {
			fmt.Fprintf(&b, "  %s %s", col.Name, col.Type)
			if i < len(groups[k])-1 {
				b.WriteString(",")
			}
			b.WriteString("\n")
		}
		b.WriteString(")\n\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
