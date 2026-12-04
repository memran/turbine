package database

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	identifierPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
	// tablePattern allows an optional alias: "roles r".
	tablePattern     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\s+[A-Za-z_][A-Za-z0-9_]*)?$`)
	joinOnPattern    = regexp.MustCompile(`^[A-Za-z0-9_.\s=<>!]+$`)
	aggregatePattern = regexp.MustCompile(`(?i)^(count|sum|avg|min|max)\s*\(\s*(\*|[A-Za-z_][A-Za-z0-9_.]*)\s*\)$`)
	aliasPattern     = regexp.MustCompile(`(?i)^([A-Za-z_][A-Za-z0-9_.]*)\s+as\s+([A-Za-z_][A-Za-z0-9_]*)$`)
)

func validIdentifier(name string) bool {
	return identifierPattern.MatchString(strings.TrimSpace(name))
}

func validTable(name string) bool {
	return tablePattern.MatchString(strings.TrimSpace(name))
}

// validJoinOn accepts only column references and comparison operators, which
// blocks quotes, subqueries and comment injection.
func validJoinOn(on string) bool {
	return joinOnPattern.MatchString(on)
}

func validSelectColumn(col string) bool {
	col = strings.TrimSpace(col)
	if col == "*" || validIdentifier(col) || aggregatePattern.MatchString(col) {
		return true
	}
	if m := aliasPattern.FindStringSubmatch(col); m != nil {
		return validSelectColumn(m[1])
	}
	return false
}

type StmtCache struct {
	m      sync.Map
	db     *sql.DB
	closed atomic.Bool
	limit  int
	count  atomic.Int64
}

// defaultStmtCacheLimit bounds the number of cached prepared statements so a
// workload with many distinct queries cannot grow memory without limit.
const defaultStmtCacheLimit = 1024

func NewStmtCache(db *sql.DB) *StmtCache {
	return &StmtCache{db: db, limit: defaultStmtCacheLimit}
}

// GetOrPrepare returns a cached statement for query. A nil statement with a
// nil error means the cache is full and the caller should execute the query
// without preparing it.
func (sc *StmtCache) GetOrPrepare(query string) (*sql.Stmt, error) {
	if v, ok := sc.m.Load(query); ok {
		return v.(*sql.Stmt), nil
	}
	if sc.closed.Load() || sc.count.Load() >= int64(sc.limit) {
		return nil, nil
	}
	stmt, err := sc.db.Prepare(query)
	if err != nil {
		return nil, err
	}
	if actual, loaded := sc.m.LoadOrStore(query, stmt); loaded {
		stmt.Close()
		return actual.(*sql.Stmt), nil
	}
	sc.count.Add(1)
	return stmt, nil
}

func (sc *StmtCache) Close() {
	sc.closed.Store(true)
	sc.m.Range(func(key, value any) bool {
		value.(*sql.Stmt).Close()
		return true
	})
	sc.count.Store(0)
}

// Row and Rows are the subsets of *sql.Row and *sql.Rows used by the
// framework. Wrapping them lets a query timeout be released when the result is
// actually consumed/closed instead of when the call returns.
type RowScanner interface {
	Scan(dest ...any) error
	Err() error
}

type Rows interface {
	Close() error
	Columns() ([]string, error)
	Next() bool
	Scan(dest ...any) error
	Err() error
}

type timedRows struct {
	*sql.Rows
	cancel context.CancelFunc
}

func (r *timedRows) Close() error {
	err := r.Rows.Close()
	r.cancel()
	return err
}

type timedRow struct {
	row    *sql.Row
	cancel context.CancelFunc
}

func (r *timedRow) Scan(dest ...any) error {
	err := r.row.Scan(dest...)
	r.cancel()
	return err
}

func (r *timedRow) Err() error {
	err := r.row.Err()
	r.cancel()
	return err
}

type Executor interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (Rows, error)
	QueryRow(query string, args ...any) RowScanner
}

type ConnExecutor struct {
	conn    *sql.Conn
	timeout time.Duration
}

func NewConnExecutor(conn *sql.Conn) *ConnExecutor {
	return &ConnExecutor{conn: conn}
}

// ConnExecutor returns an Executor bound to a dedicated connection and the
// engine's query timeout.
func (e *Engine) ConnExecutor(conn *sql.Conn) *ConnExecutor {
	return &ConnExecutor{conn: conn, timeout: e.queryTimeout}
}

func (c *ConnExecutor) ctx() (context.Context, context.CancelFunc) {
	if c.timeout > 0 {
		return context.WithTimeout(context.Background(), c.timeout)
	}
	return context.Background(), func() {}
}

func (c *ConnExecutor) Exec(query string, args ...any) (sql.Result, error) {
	ctx, cancel := c.ctx()
	defer cancel()
	return c.conn.ExecContext(ctx, query, args...)
}

func (c *ConnExecutor) Query(query string, args ...any) (Rows, error) {
	ctx, cancel := c.ctx()
	rows, err := c.conn.QueryContext(ctx, query, args...)
	if err != nil {
		cancel()
		return nil, err
	}
	return &timedRows{Rows: rows, cancel: cancel}, nil
}

func (c *ConnExecutor) QueryRow(query string, args ...any) RowScanner {
	ctx, cancel := c.ctx()
	return &timedRow{row: c.conn.QueryRowContext(ctx, query, args...), cancel: cancel}
}

// TxExecutor runs statements on an explicit transaction.
type TxExecutor struct {
	tx      *sql.Tx
	timeout time.Duration
}

func NewTxExecutor(tx *sql.Tx) *TxExecutor {
	return &TxExecutor{tx: tx}
}

// TxExecutor returns an Executor bound to tx and the engine's query timeout.
func (e *Engine) TxExecutor(tx *sql.Tx) *TxExecutor {
	return &TxExecutor{tx: tx, timeout: e.queryTimeout}
}

func (c *TxExecutor) ctx() (context.Context, context.CancelFunc) {
	if c.timeout > 0 {
		return context.WithTimeout(context.Background(), c.timeout)
	}
	return context.Background(), func() {}
}

func (c *TxExecutor) Exec(query string, args ...any) (sql.Result, error) {
	ctx, cancel := c.ctx()
	defer cancel()
	return c.tx.ExecContext(ctx, query, args...)
}

func (c *TxExecutor) Query(query string, args ...any) (Rows, error) {
	ctx, cancel := c.ctx()
	rows, err := c.tx.QueryContext(ctx, query, args...)
	if err != nil {
		cancel()
		return nil, err
	}
	return &timedRows{Rows: rows, cancel: cancel}, nil
}

func (c *TxExecutor) QueryRow(query string, args ...any) RowScanner {
	ctx, cancel := c.ctx()
	return &timedRow{row: c.tx.QueryRowContext(ctx, query, args...), cancel: cancel}
}

type QueryBuilder struct {
	engine  *Engine
	exec    Executor
	table   string
	columns []string
	wheres  []whereClause
	orderBy string
	limit   int
	offset  int
	joins   []joinClause
	groups  []string
	havings []string
	err     error
}

type whereClause struct {
	column   string
	operator string
	value    any
	boolean  string
}

type joinClause struct {
	joinType string
	table    string
	on       string
}

func NewQueryBuilder(engine *Engine, table string) *QueryBuilder {
	qb := &QueryBuilder{
		engine: engine,
		table:  table,
		limit:  -1,
		offset: -1,
	}
	if !validTable(table) {
		qb.err = fmt.Errorf("invalid table name %q", table)
	}
	return qb
}

func (qb *QueryBuilder) WithExecutor(exec Executor) *QueryBuilder {
	qb.exec = exec
	return qb
}

func (qb *QueryBuilder) execD() Executor {
	if qb.exec != nil {
		return qb.exec
	}
	return qb.engine
}

func (qb *QueryBuilder) Select(columns ...string) *QueryBuilder {
	for _, c := range columns {
		if !validSelectColumn(c) {
			qb.err = fmt.Errorf("invalid select column %q", c)
			return qb
		}
	}
	qb.columns = append(qb.columns, columns...)
	return qb
}

func (qb *QueryBuilder) Where(column string, args ...any) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	operator, value := parseWhereArgs(args)
	if !validOperator(operator) {
		qb.err = fmt.Errorf("invalid where operator %q", operator)
		return qb
	}

	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: operator,
		value:    value,
		boolean:  "AND",
	})
	return qb
}

func (qb *QueryBuilder) OrWhere(column string, args ...any) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	operator, value := parseWhereArgs(args)
	if !validOperator(operator) {
		qb.err = fmt.Errorf("invalid where operator %q", operator)
		return qb
	}

	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: operator,
		value:    value,
		boolean:  "OR",
	})
	return qb
}

func parseWhereArgs(args []any) (string, any) {
	switch len(args) {
	case 0:
		return "=", true
	case 1:
		return "=", args[0]
	case 2:
		return fmt.Sprintf("%v", args[0]), args[1]
	default:
		return fmt.Sprintf("%v", args[0]), args[1]
	}
}

// validOperator restricts the operator to a known allowlist so a caller cannot
// smuggle SQL through the operator position.
func validOperator(op string) bool {
	switch strings.ToUpper(strings.TrimSpace(op)) {
	case "=", "!=", "<>", "<", ">", "<=", ">=",
		"LIKE", "NOT LIKE", "ILIKE", "IS", "IS NOT":
		return true
	}
	return false
}

func (qb *QueryBuilder) WhereIn(column string, values []any) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: "IN",
		value:    values,
		boolean:  "AND",
	})
	return qb
}

func (qb *QueryBuilder) WhereNull(column string) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: "IS NULL",
		boolean:  "AND",
	})
	return qb
}

func (qb *QueryBuilder) WhereNotNull(column string) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: "IS NOT NULL",
		boolean:  "AND",
	})
	return qb
}

func (qb *QueryBuilder) WhereNotIn(column string, values []any) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: "NOT IN",
		value:    values,
		boolean:  "AND",
	})
	return qb
}

func (qb *QueryBuilder) OrWhereNull(column string) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: "IS NULL",
		boolean:  "OR",
	})
	return qb
}

func (qb *QueryBuilder) OrWhereNotNull(column string) *QueryBuilder {
	if !validIdentifier(column) {
		qb.err = fmt.Errorf("invalid column %q", column)
		return qb
	}
	qb.wheres = append(qb.wheres, whereClause{
		column:   column,
		operator: "IS NOT NULL",
		boolean:  "OR",
	})
	return qb
}

func (qb *QueryBuilder) join(joinType, table, on string) *QueryBuilder {
	if !validTable(table) {
		qb.err = fmt.Errorf("invalid join table %q", table)
		return qb
	}
	if !validJoinOn(on) {
		qb.err = fmt.Errorf("invalid join condition %q", on)
		return qb
	}
	qb.joins = append(qb.joins, joinClause{joinType: joinType, table: table, on: on})
	return qb
}

func (qb *QueryBuilder) Join(table, on string) *QueryBuilder {
	return qb.join("INNER", table, on)
}

func (qb *QueryBuilder) LeftJoin(table, on string) *QueryBuilder {
	return qb.join("LEFT", table, on)
}

func (qb *QueryBuilder) RightJoin(table, on string) *QueryBuilder {
	return qb.join("RIGHT", table, on)
}

func (qb *QueryBuilder) OrderBy(column, direction string) *QueryBuilder {
	col, dir, err := sanitizeOrderBy(column, direction)
	if err != nil {
		qb.err = err
		return qb
	}
	qb.orderBy = col + " " + dir
	return qb
}

func sanitizeOrderBy(column, direction string) (string, string, error) {
	if !identifierPattern.MatchString(column) {
		return "", "", fmt.Errorf("invalid order by column %q", column)
	}
	switch strings.ToUpper(strings.TrimSpace(direction)) {
	case "", "ASC":
		return column, "ASC", nil
	case "DESC":
		return column, "DESC", nil
	default:
		return "", "", fmt.Errorf("invalid order by direction %q", direction)
	}
}

func (qb *QueryBuilder) Limit(n int) *QueryBuilder {
	qb.limit = n
	return qb
}

func (qb *QueryBuilder) Offset(n int) *QueryBuilder {
	qb.offset = n
	return qb
}

func (qb *QueryBuilder) GroupBy(columns ...string) *QueryBuilder {
	for _, c := range columns {
		if !validIdentifier(c) {
			qb.err = fmt.Errorf("invalid group by column %q", c)
			return qb
		}
	}
	qb.groups = append(qb.groups, columns...)
	return qb
}

func (qb *QueryBuilder) Get() (*Result, error) {
	if qb.err != nil {
		return nil, qb.err
	}
	query, args := qb.buildSelect()
	rows, err := qb.queryRows(query, args)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return newResult(rows)
}

// Rows executes the query and returns the raw result set. The caller must
// close it. Unlike Get it does not buffer every row in Go memory.
func (qb *QueryBuilder) Rows() (Rows, error) {
	if qb.err != nil {
		return nil, qb.err
	}
	query, args := qb.buildSelect()
	return qb.queryRows(query, args)
}

func (qb *QueryBuilder) queryRows(query string, args []any) (Rows, error) {
	// A dedicated executor (request connection or transaction) must win over
	// the shared statement cache: running the query on the pool would bypass
	// the transaction and could deadlock SQLite.
	if qb.exec == nil && qb.engine != nil && qb.engine.stmtCache != nil {
		stmt, err := qb.engine.stmtCache.GetOrPrepare(query)
		if err != nil {
			return nil, err
		}
		if stmt != nil {
			return stmt.Query(args...)
		}
	}
	return qb.execD().Query(query, args...)
}

func (qb *QueryBuilder) First() (Row, error) {
	if qb.err != nil {
		return nil, qb.err
	}
	prevLimit := qb.limit
	qb.limit = 1
	query, args := qb.buildSelect()
	qb.limit = prevLimit
	rows, err := qb.queryRows(query, args)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result, err := newResult(rows)
	if err != nil {
		return nil, err
	}
	if len(result.Rows) == 0 {
		return nil, fmt.Errorf("not found")
	}
	return result.Rows[0], nil
}

func (qb *QueryBuilder) Count(column string) (int64, error) {
	if qb.err != nil {
		return 0, qb.err
	}
	if column == "" {
		column = "*"
	}
	if column != "*" && !validIdentifier(column) {
		return 0, fmt.Errorf("invalid count column %q", column)
	}
	prev := qb.columns
	qb.columns = []string{"COUNT(" + column + ")"}
	query, args := qb.buildSelect()
	qb.columns = prev
	var count int64
	err := qb.execD().QueryRow(query, args...).Scan(&count)
	return count, err
}

func (qb *QueryBuilder) Exists() (bool, error) {
	count, err := qb.Count("*")
	return count > 0, err
}

func (qb *QueryBuilder) Insert(data map[string]any) (sqlResult, error) {
	if qb.err != nil {
		return nil, qb.err
	}
	columns := make([]string, 0, len(data))
	values := make([]any, 0, len(data))
	placeholders := make([]string, 0, len(data))

	i := 1
	for col, val := range data {
		if !validIdentifier(col) {
			return nil, fmt.Errorf("invalid column %q", col)
		}
		columns = append(columns, col)
		values = append(values, val)
		placeholders = append(placeholders, placeholder(qb.engine.Driver(), i))
		i++
	}

	query := fmt.Sprintf(
		"INSERT INTO %s (%s) VALUES (%s)",
		qb.table,
		strings.Join(columns, ", "),
		strings.Join(placeholders, ", "),
	)

	result, err := qb.execD().Exec(query, values...)
	return result, err
}

func (qb *QueryBuilder) Update(data map[string]any) (sqlResult, error) {
	if qb.err != nil {
		return nil, qb.err
	}
	sets := make([]string, 0, len(data))
	values := make([]any, 0, len(data))

	i := 1
	for col, val := range data {
		if !validIdentifier(col) {
			return nil, fmt.Errorf("invalid column %q", col)
		}
		sets = append(sets, fmt.Sprintf("%s = %s", col, placeholder(qb.engine.Driver(), i)))
		values = append(values, val)
		i++
	}

	query := fmt.Sprintf("UPDATE %s SET %s", qb.table, strings.Join(sets, ", "))
	// WHERE placeholders continue after the SET arguments so positional
	// databases (Postgres) bind the right value to the right column.
	whereStr, whereArgs := qb.buildWheresFrom(len(values))
	query += whereStr
	values = append(values, whereArgs...)

	result, err := qb.execD().Exec(query, values...)
	return result, err
}

func (qb *QueryBuilder) Delete() (sqlResult, error) {
	if qb.err != nil {
		return nil, qb.err
	}
	query := fmt.Sprintf("DELETE FROM %s", qb.table)
	whereStr, whereArgs := qb.buildWheres()
	query += whereStr

	result, err := qb.execD().Exec(query, whereArgs...)
	return result, err
}

func (qb *QueryBuilder) buildSelect() (string, []any) {
	cols := "*"
	if len(qb.columns) > 0 {
		cols = strings.Join(qb.columns, ", ")
	}

	query := fmt.Sprintf("SELECT %s FROM %s", cols, qb.table)

	for _, j := range qb.joins {
		query += fmt.Sprintf(" %s JOIN %s ON %s", j.joinType, j.table, j.on)
	}

	whereStr, args := qb.buildWheres()
	query += whereStr

	if len(qb.groups) > 0 {
		query += " GROUP BY " + strings.Join(qb.groups, ", ")
	}

	if qb.orderBy != "" {
		query += " ORDER BY " + qb.orderBy
	}

	// Bind LIMIT/OFFSET as parameters: they are often derived from request
	// input and this keeps the SQL string (and the prepared-statement cache)
	// stable across values.
	if qb.limit >= 0 {
		query += " LIMIT " + placeholder(qb.engine.Driver(), len(args)+1)
		args = append(args, qb.limit)
	}

	if qb.offset >= 0 {
		query += " OFFSET " + placeholder(qb.engine.Driver(), len(args)+1)
		args = append(args, qb.offset)
	}

	return query, args
}

func (qb *QueryBuilder) buildWheres() (string, []any) {
	return qb.buildWheresFrom(0)
}

// buildWheresFrom builds the WHERE clause, numbering placeholders from offset
// so callers that prepend their own arguments (UPDATE SET) stay in sync.
func (qb *QueryBuilder) buildWheresFrom(offset int) (string, []any) {
	if len(qb.wheres) == 0 {
		return "", nil
	}

	var clauses []string
	var args []any

	for i, w := range qb.wheres {
		prefix := "AND"
		if i > 0 {
			prefix = w.boolean
		}

		if w.operator == "IS NULL" || w.operator == "IS NOT NULL" {
			clauses = append(clauses, fmt.Sprintf("%s %s %s", prefix, w.column, w.operator))
		} else if w.operator == "IN" || w.operator == "NOT IN" {
			vals, _ := w.value.([]any)
			if len(vals) == 0 {
				// An empty IN list must match nothing (and NOT IN everything).
				// Dropping the clause instead would silently widen the query.
				if w.operator == "IN" {
					clauses = append(clauses, prefix+" 1 = 0")
				} else {
					clauses = append(clauses, prefix+" 1 = 1")
				}
				continue
			}
			phs := make([]string, len(vals))
			for j, v := range vals {
				phs[j] = placeholder(qb.engine.Driver(), offset+len(args)+j+1)
				args = append(args, v)
			}
			clauses = append(clauses, fmt.Sprintf("%s %s IN (%s)", prefix, w.column, strings.Join(phs, ", ")))
		} else {
			clauses = append(clauses, fmt.Sprintf("%s %s %s %s", prefix, w.column, w.operator, placeholder(qb.engine.Driver(), offset+len(args)+1)))
			args = append(args, w.value)
		}
	}

	return " WHERE " + strings.TrimPrefix(strings.Join(clauses, " "), "AND "), args
}

func placeholder(driver string, i int) string {
	switch driver {
	case "postgres":
		return fmt.Sprintf("$%d", i)
	default:
		return "?"
	}
}

type sqlResult = sql.Result

type Result struct {
	Columns []string
	Rows    []Row
}

type Row map[string]any

type scanBuf struct {
	values    []any
	valuePtrs []any
}

var scanBufPool sync.Pool

func getScanBuf(n int) *scanBuf {
	b, _ := scanBufPool.Get().(*scanBuf)
	if b == nil {
		return &scanBuf{
			values:    make([]any, n),
			valuePtrs: make([]any, n),
		}
	}
	if cap(b.values) < n {
		b.values = make([]any, n)
		b.valuePtrs = make([]any, n)
	} else {
		b.values = b.values[:n]
		b.valuePtrs = b.valuePtrs[:n]
	}
	return b
}

func putScanBuf(b *scanBuf) {
	scanBufPool.Put(b)
}

func NewResultFromRows(rows Rows) (*Result, error) {
	return newResult(rows)
}

func newResult(rows Rows) (*Result, error) {
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	result := &Result{Columns: columns}

	for rows.Next() {
		buf := getScanBuf(len(columns))
		for i := range columns {
			buf.valuePtrs[i] = &buf.values[i]
		}

		if err := rows.Scan(buf.valuePtrs...); err != nil {
			putScanBuf(buf)
			return nil, err
		}

		row := make(Row, len(columns))
		for i, col := range columns {
			row[col] = buf.values[i]
		}
		result.Rows = append(result.Rows, row)
		putScanBuf(buf)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}
