package db

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Neon struct {
	Pool *pgxpool.Pool
}

func Connect(ctx context.Context, dsn string) (*Neon, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := pool.Ping(c); err != nil {
		pool.Close()
		return nil, err
	}
	return &Neon{Pool: pool}, nil
}

func (n *Neon) Close() {
	if n != nil && n.Pool != nil {
		n.Pool.Close()
	}
}

func (n *Neon) ListSchemas(ctx context.Context) ([]string, error) {
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rows, err := n.Pool.Query(c, `SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT LIKE 'pg_%' AND schema_name <> 'information_schema' ORDER BY schema_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (n *Neon) ListTables(ctx context.Context) ([]string, error) {
	return n.ListTablesInSchema(ctx, "public")
}

func (n *Neon) ListTablesInSchema(ctx context.Context, schema string) ([]string, error) {
	if schema == "" {
		schema = "public"
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rows, err := n.Pool.Query(c, `SELECT table_name FROM information_schema.tables WHERE table_schema=$1 ORDER BY table_name`, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type Column struct {
	Name     string
	Type     string
	Nullable string
}

func (n *Neon) ListColumns(ctx context.Context, table string) ([]Column, error) {
	return n.ListColumnsInSchema(ctx, "public", table)
}

func (n *Neon) ListColumnsInSchema(ctx context.Context, schema, table string) ([]Column, error) {
	if schema == "" {
		schema = "public"
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	rows, err := n.Pool.Query(c, `SELECT column_name, data_type, is_nullable FROM information_schema.columns WHERE table_schema=$1 AND table_name=$2 ORDER BY ordinal_position`, schema, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Column
	for rows.Next() {
		var col Column
		if err := rows.Scan(&col.Name, &col.Type, &col.Nullable); err != nil {
			return nil, err
		}
		out = append(out, col)
	}
	return out, rows.Err()
}

func (n *Neon) RunQuery(ctx context.Context, sql string, schema string) ([][]any, []string, error) {
	if schema == "" {
		schema = "public"
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := n.Pool.Acquire(c)
	if err != nil {
		return nil, nil, err
	}
	defer conn.Release()
	quoted := "\"" + strings.ReplaceAll(schema, "\"", "\"\"") + "\""
	// keep public as fallback so unqualified names still resolve
	_, _ = conn.Exec(c, "SET search_path TO "+quoted+", public")
	rows, err := conn.Query(c, sql)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	fields := rows.FieldDescriptions()
	cols := make([]string, len(fields))
	for i, f := range fields {
		cols[i] = string(f.Name)
	}
	var out [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, nil, err
		}
		out = append(out, vals)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return out, cols, nil
}
