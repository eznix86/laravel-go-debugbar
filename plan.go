package debugbar

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync/atomic"
	"unicode"

	"go.laravel.com/db"
)

var statements atomic.Uint64

func isSelect(query string) bool {
	trimmed := strings.TrimLeftFunc(query, unicode.IsSpace)

	return len(trimmed) >= 6 && strings.EqualFold(trimmed[:6], "select")
}

func explainable(dialect string) bool {
	switch dialect {
	case "postgres", "mysql", "mariadb", "sqlite":
		return true
	}

	return false
}

// countPlaceholders counts ? and the highest $n outside quoted text.
func countPlaceholders(query string) int {
	questions, highest := 0, 0
	var quote rune
	runes := []rune(query)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '?':
			questions++
		case c == '$':
			n := 0
			for i+1 < len(runes) && unicode.IsDigit(runes[i+1]) {
				i++
				n = n*10 + int(runes[i]-'0')
			}
			highest = max(highest, n)
		}
	}

	return max(questions, highest)
}

func plan(ctx context.Context, q Query) ([]string, error) {
	pool := db.From(ctx).Pool()
	placeholders := countPlaceholders(q.SQL)
	switch q.Dialect {
	case "postgres":
		return postgresPlan(ctx, pool, q.SQL, placeholders)
	case "sqlite":
		return sqlitePlan(ctx, pool, q.SQL, placeholders)
	case "mysql", "mariadb":
		return mysqlPlan(ctx, pool, q.Dialect, q.SQL, placeholders)
	}

	return nil, fmt.Errorf("EXPLAIN is not supported on %s", q.Dialect)
}

func sqlitePlan(ctx context.Context, pool *sql.DB, query string, parameters int) ([]string, error) {
	rows, err := run(ctx, pool, "EXPLAIN QUERY PLAN "+query, make([]any, parameters)...)
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, fmt.Sprint(row[len(row)-1]))
	}

	return lines, nil
}

func mysqlPlan(ctx context.Context, pool *sql.DB, dialect, query string, parameters int) ([]string, error) {
	explain := "EXPLAIN "
	if dialect == "mysql" {
		explain = "EXPLAIN FORMAT=TREE "
	}
	samples := make([]any, parameters)
	for i := range samples {
		samples[i] = "1"
	}
	columns, rows, err := table(pool.QueryContext(ctx, explain+query, samples...))
	if err != nil {
		return nil, err
	}
	var lines []string
	if parameters > 0 {
		lines = append(lines, "-- The values were not recorded, so this plan uses 1 for each hidden value.")
	}
	for _, row := range rows {
		if dialect == "mysql" {
			lines = append(lines, treeLines(fmt.Sprint(row[0]))...)
			continue
		}
		lines = append(lines, describedRow(columns, row))
	}

	return lines, nil
}

func describedRow(columns []string, row []any) string {
	var fields []string
	for i, value := range row {
		if value != nil {
			fields = append(fields, fmt.Sprintf("%s: %v", columns[i], value))
		}
	}

	return strings.Join(fields, ", ")
}

func treeLines(tree string) []string {
	return strings.Split(strings.TrimRight(tree, "\n"), "\n")
}

func postgresPlan(ctx context.Context, pool *sql.DB, query string, parameters int) ([]string, error) {
	if parameters == 0 {
		return firstColumn(run(ctx, pool, "EXPLAIN "+query))
	}

	tx, err := pool.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	name := fmt.Sprintf("debugbar_explain_%d", statements.Add(1))
	if _, err := tx.ExecContext(ctx, "SET LOCAL plan_cache_mode = force_generic_plan"); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "PREPARE "+name+" AS "+query); err != nil {
		return nil, err
	}
	arguments := strings.TrimSuffix(strings.Repeat("NULL, ", parameters), ", ")

	return firstColumn(scan(tx.QueryContext(ctx, "EXPLAIN EXECUTE "+name+"("+arguments+")")))
}

type queryResult struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

func result(ctx context.Context, query string) (queryResult, error) {
	columns, values, err := table(db.From(ctx).Pool().QueryContext(ctx, "select * from ("+query+") as debugbar_result limit 100"))
	if err != nil {
		return queryResult{}, err
	}

	return queryResult{Columns: columns, Rows: orEmpty(values)}, nil
}

func table(rows *sql.Rows, err error) ([]string, [][]any, error) {
	if err != nil {
		return nil, nil, err
	}
	columns, err := rows.Columns()
	if err != nil {
		rows.Close()
		return nil, nil, err
	}
	values, err := scan(rows, nil)

	return columns, values, err
}

func run(ctx context.Context, pool *sql.DB, query string, args ...any) ([][]any, error) {
	return scan(pool.QueryContext(ctx, query, args...))
}

func scan(rows *sql.Rows, err error) ([][]any, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var all [][]any
	for rows.Next() {
		values := make([]any, len(columns))
		targets := make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return nil, err
		}
		for i, value := range values {
			if raw, ok := value.([]byte); ok {
				values[i] = string(raw)
			}
		}
		all = append(all, values)
	}

	return all, rows.Err()
}

func firstColumn(rows [][]any, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, fmt.Sprint(row[0]))
	}

	return lines, nil
}
