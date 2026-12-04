package database

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
)

type recordExec struct {
	query string
	args  []any
}

func (r *recordExec) Exec(q string, args ...any) (sql.Result, error) {
	r.query = q
	r.args = args
	return nil, nil
}
func (r *recordExec) Query(q string, args ...any) (Rows, error) {
	r.query = q
	r.args = args
	return nil, nil
}
func (r *recordExec) QueryRow(q string, args ...any) RowScanner { return nil }

// Postgres Update used to number SET placeholders after the WHERE placeholders
// while appending SET args first, binding every value to the wrong column.
func TestPostgresUpdatePlaceholders(t *testing.T) {
	rec := &recordExec{}
	eng := &Engine{driver: "postgres"}
	qb := NewQueryBuilder(eng, "users").WithExecutor(rec).Where("id", 42)

	if _, err := qb.Update(map[string]any{"name": "alice"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if got, want := rec.query, `UPDATE users SET name = $1 WHERE id = $2`; got != want {
		t.Fatalf("query = %q, want %q", got, want)
	}
	if len(rec.args) != 2 || rec.args[0] != "alice" || rec.args[1] != 42 {
		t.Fatalf("args = %#v, want [alice 42]", rec.args)
	}
}

// With several SET columns every positional placeholder must keep matching the
// argument order.
func TestPostgresUpdateMultiColumnMappings(t *testing.T) {
	rec := &recordExec{}
	eng := &Engine{driver: "postgres"}
	qb := NewQueryBuilder(eng, "users").WithExecutor(rec).Where("id", 7).Where("tenant_id", 3)

	if _, err := qb.Update(map[string]any{"name": "alice", "email": "a@b.c"}); err != nil {
		t.Fatalf("update: %v", err)
	}

	// Build value -> placeholder map from the SET list.
	argsByValue := map[any]string{}
	for i, a := range rec.args {
		argsByValue[a] = fmt.Sprintf("$%d", i+1)
	}
	if !strings.Contains(rec.query, "name = "+argsByValue["alice"]) {
		t.Errorf("name bound to wrong placeholder: %s (args %#v)", rec.query, rec.args)
	}
	if !strings.Contains(rec.query, "email = "+argsByValue["a@b.c"]) {
		t.Errorf("email bound to wrong placeholder: %s (args %#v)", rec.query, rec.args)
	}
	if !strings.Contains(rec.query, "id = "+argsByValue[7]) {
		t.Errorf("id bound to wrong placeholder: %s (args %#v)", rec.query, rec.args)
	}
}

func TestWhereInEmptyMatchesNothing(t *testing.T) {
	eng := &Engine{driver: "sqlite"}
	qb := NewQueryBuilder(eng, "users").WhereIn("id", nil)
	q, args := qb.buildSelect()
	if !strings.Contains(q, "1 = 0") {
		t.Fatalf("empty IN should match nothing, got %q", q)
	}
	if len(args) != 0 {
		t.Fatalf("expected no args, got %#v", args)
	}
}

func TestWhereNotInEmptyMatchesEverything(t *testing.T) {
	eng := &Engine{driver: "sqlite"}
	qb := NewQueryBuilder(eng, "users").WhereNotIn("id", []any{})
	q, _ := qb.buildSelect()
	if !strings.Contains(q, "1 = 1") {
		t.Fatalf("empty NOT IN should match everything, got %q", q)
	}
}

func TestOrderByRejectsInjection(t *testing.T) {
	eng := &Engine{driver: "sqlite"}
	qb := NewQueryBuilder(eng, "users").OrderBy("id; DROP TABLE users", "ASC")
	if qb.err == nil {
		t.Fatal("expected injection attempt to be rejected")
	}
	if _, err := qb.Get(); err == nil {
		t.Fatal("expected Get to surface the builder error")
	}
}

func TestWhereRejectsOperatorInjection(t *testing.T) {
	eng := &Engine{driver: "sqlite"}
	qb := NewQueryBuilder(eng, "users").Where("id", "= 1 OR 1=1 --", 5)
	if qb.err == nil {
		t.Fatal("expected operator injection to be rejected")
	}
}

// A dedicated executor (request connection / transaction) must be used even
// when the engine has a statement cache.
func TestQueryRowsPrefersExecutor(t *testing.T) {
	rec := &recordExec{}
	eng := &Engine{driver: "sqlite", stmtCache: NewStmtCache(nil)}
	qb := NewQueryBuilder(eng, "users").WithExecutor(rec)

	if _, err := qb.queryRows("SELECT * FROM users", nil); err != nil {
		t.Fatalf("queryRows: %v", err)
	}
	if rec.query != "SELECT * FROM users" {
		t.Fatalf("executor not used, recorded %q", rec.query)
	}
}

func TestLimitUsesPlaceholders(t *testing.T) {
	eng := &Engine{driver: "postgres"}
	qb := NewQueryBuilder(eng, "users").Where("active", true).Limit(10).Offset(20)
	q, args := qb.buildSelect()

	if !strings.Contains(q, "LIMIT $2") || !strings.Contains(q, "OFFSET $3") {
		t.Fatalf("limit/offset should be bound, got %q", q)
	}
	if len(args) != 3 || args[1] != 10 || args[2] != 20 {
		t.Fatalf("unexpected args %#v", args)
	}
}

func TestStmtCacheHonoursLimit(t *testing.T) {
	sc := NewStmtCache(nil)
	sc.limit = 0 // simulate a full cache
	stmt, err := sc.GetOrPrepare("SELECT 1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stmt != nil {
		t.Fatal("expected nil statement when cache is full")
	}
}

func TestIdentifierValidation(t *testing.T) {
	eng := &Engine{driver: "sqlite"}

	cases := []struct {
		name string
		qb   *QueryBuilder
	}{
		{"table", NewQueryBuilder(eng, "users; DROP TABLE x")},
		{"where column", NewQueryBuilder(eng, "users").Where("id = 1 OR 1=1 --", 5)},
		{"whereIn column", NewQueryBuilder(eng, "users").WhereIn("id) OR (1=1", []any{1})},
		{"select column", NewQueryBuilder(eng, "users").Select("(SELECT password FROM users)")},
		{"join table", NewQueryBuilder(eng, "users").Join("users u JOIN secrets s", "1=1")},
		{"join on", NewQueryBuilder(eng, "users").Join("roles", "1=1; DROP TABLE users")},
		{"group by", NewQueryBuilder(eng, "users").GroupBy("id; DROP TABLE users")},
	}
	for _, tc := range cases {
		if tc.qb.err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		}
	}
}

func TestIdentifierValidationAllowsLegitimateQueries(t *testing.T) {
	eng := &Engine{driver: "sqlite"}
	qb := NewQueryBuilder(eng, "users u").
		Select("id", "users.name", "COUNT(*)").
		Join("roles r", "r.id = u.role_id").
		Where("u.active", 1).
		GroupBy("u.id")

	if qb.err != nil {
		t.Fatalf("legitimate query rejected: %v", qb.err)
	}
	if _, _ = qb.buildSelect(); qb.orderBy != "" {
		t.Fatalf("unexpected order by %q", qb.orderBy)
	}
}
