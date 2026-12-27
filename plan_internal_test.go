package debugbar

import (
	"slices"
	"testing"
)

func TestPlaceholdersAreCountedOutsideQuotedText(t *testing.T) {
	cases := map[string]struct {
		sql  string
		want int
	}{
		"none":                             {"select 1", 0},
		"question marks":                   {"select * from users where id = ? and role = ?", 2},
		"numbered":                         {"select * from users where id = $1 and role = $2", 2},
		"the highest number wins":          {"select $3, $1", 3},
		"a two digit number":               {"select $10", 10},
		"a question mark in a string":      {"select '?' from users where id = ?", 1},
		"a question mark in an identifier": {`select "a?" from users`, 0},
		"a dollar sign in backticks":       {"select `$2` from users", 0},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := countPlaceholders(c.sql)

			if got != c.want {
				t.Errorf("countPlaceholders(%q) = %d, want %d", c.sql, got, c.want)
			}
		})
	}
}

func TestOnlyTheDialectsThatCanExplainAreExplainable(t *testing.T) {
	cases := map[string]bool{"postgres": true, "mysql": true, "mariadb": true, "sqlite": true, "sqlserver": false, "": false}
	for dialect, want := range cases {
		t.Run(dialect, func(t *testing.T) {
			got := explainable(dialect)

			if got != want {
				t.Errorf("explainable(%q) = %t, want %t", dialect, got, want)
			}
		})
	}
}

func TestOnlyASelectStatementIsASelect(t *testing.T) {
	cases := map[string]bool{
		"select 1":           true,
		"  \n SELECT 1":      true,
		"insert into t":      false,
		"with a as (select)": false,
		"sel":                false,
		"":                   false,
	}
	for sql, want := range cases {
		t.Run(sql, func(t *testing.T) {
			got := isSelect(sql)

			if got != want {
				t.Errorf("isSelect(%q) = %t, want %t", sql, got, want)
			}
		})
	}
}

func TestAMySQLPlanDoesNotEndWithAnEmptyLine(t *testing.T) {
	got := treeLines("-> Filter: (id = 1)\n    -> Table scan on users\n")

	if want := []string{"-> Filter: (id = 1)", "    -> Table scan on users"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAMariaDBPlanRowNamesItsColumnsAndSkipsTheEmptyOnes(t *testing.T) {
	got := describedRow([]string{"id", "table", "key", "rows"}, []any{int64(1), "users", nil, int64(3)})

	if want := "id: 1, table: users, rows: 3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
