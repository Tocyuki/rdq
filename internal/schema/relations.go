package schema

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata"
	"github.com/aws/aws-sdk-go-v2/service/rdsdata/types"
)

type Relation struct {
	Constraint string `json:"constraint"`
	FromSchema string `json:"from_schema"`
	FromTable  string `json:"from_table"`
	FromColumn string `json:"from_column"`
	ToSchema   string `json:"to_schema"`
	ToTable    string `json:"to_table"`
	ToColumn   string `json:"to_column"`
}

const mysqlRelations = `SELECT CONSTRAINT_NAME, TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME,
       REFERENCED_TABLE_SCHEMA, REFERENCED_TABLE_NAME, REFERENCED_COLUMN_NAME
FROM information_schema.KEY_COLUMN_USAGE
WHERE REFERENCED_TABLE_NAME IS NOT NULL AND
      ((TABLE_SCHEMA = :ns AND TABLE_NAME = :tbl)
       OR (REFERENCED_TABLE_SCHEMA = :ns AND REFERENCED_TABLE_NAME = :tbl))
ORDER BY TABLE_SCHEMA, TABLE_NAME, CONSTRAINT_NAME, ORDINAL_POSITION`

const postgresRelations = `SELECT CAST(fk.conname AS text), CAST(src_ns.nspname AS text), CAST(src.relname AS text), CAST(src_col.attname AS text),
       CAST(dst_ns.nspname AS text), CAST(dst.relname AS text), CAST(dst_col.attname AS text)
FROM pg_catalog.pg_constraint fk
JOIN pg_catalog.pg_class src ON src.oid = fk.conrelid
JOIN pg_catalog.pg_class dst ON dst.oid = fk.confrelid
JOIN pg_catalog.pg_namespace src_ns ON src_ns.oid = src.relnamespace
JOIN pg_catalog.pg_namespace dst_ns ON dst_ns.oid = dst.relnamespace
CROSS JOIN LATERAL generate_subscripts(fk.conkey, 1) AS key_pos(i)
JOIN pg_catalog.pg_attribute src_col ON src_col.attrelid = src.oid AND src_col.attnum = fk.conkey[key_pos.i]
JOIN pg_catalog.pg_attribute dst_col ON dst_col.attrelid = dst.oid AND dst_col.attnum = fk.confkey[key_pos.i]
WHERE fk.contype = 'f' AND
      ((src_ns.nspname = :ns AND src.relname = :tbl)
       OR (dst_ns.nspname = :ns AND dst.relname = :tbl))
ORDER BY src_ns.nspname, src.relname, fk.conname, key_pos.i`

func (s *Snapshot) Relations(ctx context.Context, client *rdsdata.Client, secret, namespace, table string) ([]Relation, error) {
	version, err := executeFetch(ctx, client, s.Cluster, secret, s.Database, "SELECT VERSION()")
	if err != nil {
		return nil, err
	}
	if len(version.Records) != 1 || len(version.Records[0]) != 1 || stringField(version.Records[0][0]) == "" {
		return nil, fmt.Errorf("missing database version")
	}
	query := mysqlRelations
	if strings.Contains(strings.ToLower(stringField(version.Records[0][0])), "postgresql") {
		query = postgresRelations
	}
	rows, err := fetchAllPages(ctx, func(ctx context.Context, sql string) (*rdsdata.ExecuteStatementOutput, error) {
		return client.ExecuteStatement(ctx, &rdsdata.ExecuteStatementInput{
			ResourceArn: aws.String(s.Cluster), SecretArn: aws.String(secret), Database: aws.String(s.Database),
			Sql: aws.String(sql), Parameters: []types.SqlParameter{
				{Name: aws.String("ns"), Value: &types.FieldMemberStringValue{Value: namespace}},
				{Name: aws.String("tbl"), Value: &types.FieldMemberStringValue{Value: table}},
			},
		})
	}, query)
	if err != nil {
		return nil, err
	}

	// PostgreSQL catalogs can also list columns hidden from information_schema.
	visible := make(map[[3]string]bool, len(s.Columns))
	for _, col := range s.Columns {
		visible[[3]string{col.Schema, col.Table, col.Name}] = true
	}
	relations := []Relation{}
	for _, row := range rows {
		if len(row) != 7 {
			return nil, fmt.Errorf("invalid foreign key metadata")
		}
		from := [3]string{stringField(row[1]), stringField(row[2]), stringField(row[3])}
		to := [3]string{stringField(row[4]), stringField(row[5]), stringField(row[6])}
		if visible[from] && visible[to] && ((from[0] == namespace && from[1] == table) || (to[0] == namespace && to[1] == table)) {
			relations = append(relations, Relation{stringField(row[0]), from[0], from[1], from[2], to[0], to[1], to[2]})
		}
	}
	return relations, nil
}
