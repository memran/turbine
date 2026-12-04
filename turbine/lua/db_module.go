package lua

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/memran/go-consolekit/console"
	"github.com/memran/turbine/turbine/database"
	lua "github.com/yuin/gopher-lua"
)

func resolveDB(ls *lua.LState, db *database.Engine) database.Executor {
	if tx := getStateTx(ls); tx != nil {
		return db.TxExecutor(tx)
	}
	if conn := StateConn(ls); conn != nil {
		return db.ConnExecutor(conn)
	}
	return db
}

func beginWithConn(ls *lua.LState, db *database.Engine) (*sql.Tx, error) {
	if conn := StateConn(ls); conn != nil {
		return conn.BeginTx(context.Background(), nil)
	}
	return db.Begin()
}

// DefaultMaxResults caps Model.all() so a forgotten limit cannot pull an
// entire table into a single Lua state. Set lua.max_results to 0 to disable.
const DefaultMaxResults = 1000

type DBModuleOption func(*dbModuleOptions)

type dbModuleOptions struct {
	maxResults    int
	disableRawSQL bool
}

// WithMaxResults caps Model.all()/Model:all(). Non-positive values disable the
// cap; an explicit limit may lower but never raise it.
func WithMaxResults(n int) DBModuleOption {
	return func(o *dbModuleOptions) { o.maxResults = n }
}

// WithRawSQLDisabled rejects db.raw() and db.sql.raw(). Raw SQL remains an
// intentional escape hatch, but production deployments can turn it off.
func WithRawSQLDisabled(disabled bool) DBModuleOption {
	return func(o *dbModuleOptions) { o.disableRawSQL = disabled }
}

func newDBModuleOptions(opts ...DBModuleOption) dbModuleOptions {
	o := dbModuleOptions{maxResults: DefaultMaxResults}
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

func NewDBModule(db *database.Engine, opts ...DBModuleOption) lua.LGFunction {
	options := newDBModuleOptions(opts...)
	return func(ls *lua.LState) int {
		modelCache := ls.NewTable()
		tbl := ls.NewTable()
		var dbMeta *lua.LTable

		tbl.RawSetString("raw", ls.NewFunction(func(ls *lua.LState) int {
			if options.disableRawSQL {
				ls.RaiseError("db.raw(): raw SQL is disabled")
				return 0
			}
			query := ls.CheckString(1)
			args := collectArgs(ls, 2)
			r := resolveDB(ls, db)

			if isRawSelectQuery(query) {
				rows, err := r.Query(query, args...)
				if err != nil {
					ls.RaiseError("db.raw(): %v", err)
					return 0
				}
				defer rows.Close()
				tbl, err := rowsToTable(ls, rows)
				if err != nil {
					ls.RaiseError("db.raw(): %v", err)
					return 0
				}
				ls.Push(tbl)
				return 1
			}

			result, err := r.Exec(query, args...)
			if err != nil {
				ls.RaiseError("db.raw(): %v", err)
				return 0
			}
			affected, _ := result.RowsAffected()
			ls.Push(lua.LNumber(affected))
			return 1
		}))

		tbl.RawSetString("transaction", ls.NewFunction(func(ls *lua.LState) int {
			fn := ls.CheckFunction(2)

			tx, err := beginWithConn(ls, db)
			if err != nil {
				ls.RaiseError("db.transaction(): %v", err)
				return 0
			}

			var committed bool
			txTable := newTxTable(ls, tx, &committed, tbl, dbMeta)
			setStateTx(ls, tx)

			ls.Push(fn)
			ls.Push(txTable)
			if err := ls.PCall(1, 0, nil); err != nil {
				_ = tx.Rollback()
				clearStateTx(ls, tx)
				ls.RaiseError("db.transaction(): %v", err)
				return 0
			}

			if !committed {
				if err := tx.Commit(); err != nil {
					clearStateTx(ls, tx)
					ls.RaiseError("db.transaction(): %v", err)
					return 0
				}
			}
			clearStateTx(ls, tx)
			return 0
		}))

		tbl.RawSetString("begin", ls.NewFunction(func(ls *lua.LState) int {
			tx, err := beginWithConn(ls, db)
			if err != nil {
				ls.RaiseError("db.begin(): %v", err)
				return 0
			}
			committed := false
			setStateTx(ls, tx)
			ls.Push(newTxTable(ls, tx, &committed, tbl, dbMeta))
			return 1
		}))

		sqlTbl := ls.NewTable()
		sqlTbl.RawSetString("raw", ls.NewFunction(func(ls *lua.LState) int {
			if options.disableRawSQL {
				ls.RaiseError("db.sql.raw(): raw SQL is disabled")
				return 0
			}
			query := ls.CheckString(1)
			args := collectArgs(ls, 2)
			r := resolveDB(ls, db)

			if isRawSelectQuery(query) {
				rows, err := r.Query(query, args...)
				if err != nil {
					ls.RaiseError("db.sql.raw(): %v", err)
					return 0
				}
				defer rows.Close()
				tbl, err := rowsToTable(ls, rows)
				if err != nil {
					ls.RaiseError("db.sql.raw(): %v", err)
					return 0
				}
				ls.Push(tbl)
				return 1
			}

			result, err := r.Exec(query, args...)
			if err != nil {
				ls.RaiseError("db.sql.raw(): %v", err)
				return 0
			}
			affected, _ := result.RowsAffected()
			ls.Push(lua.LNumber(affected))
			return 1
		}))
		tbl.RawSetString("sql", sqlTbl)

		rawget := ls.NewFunction(func(ls *lua.LState) int {
			key := ls.CheckString(2)
			if key == "raw" || key == "sql" || key == "transaction" || key == "begin" {
				ls.RaiseError("cannot use reserved name '%s' as a model", key)
				return 0
			}

			cached := ls.GetField(modelCache, key)
			if cached != lua.LNil {
				ls.Push(cached)
				return 1
			}

			tableName := pascalToSnakePlural(key)
			model := buildModel(ls, db, tableName, options.maxResults)

			ls.SetField(modelCache, key, model)
			ls.Push(model)
			return 1
		})

		mt := ls.NewTable()
		mt.RawSetString("__index", rawget)
		ls.SetMetatable(tbl, mt)
		dbMeta = mt

		ls.Push(tbl)
		return 1
	}
}

func newTxTable(ls *lua.LState, tx *sql.Tx, committed *bool, dbTable, dbMeta *lua.LTable) *lua.LTable {
	txTable := ls.NewTable()
	if dbMeta != nil {
		ls.SetMetatable(txTable, dbMeta)
	}
	if dbTable != nil {
		// raw/sql are resolved through the active transaction via resolveDB.
		txTable.RawSetString("raw", dbTable.RawGetString("raw"))
		txTable.RawSetString("sql", dbTable.RawGetString("sql"))
	}

	txTable.RawSetString("commit", ls.NewFunction(func(ls *lua.LState) int {
		if *committed {
			return 0
		}
		*committed = true
		clearStateTx(ls, tx)
		if err := tx.Commit(); err != nil {
			ls.RaiseError("tx.commit(): %v", err)
			return 0
		}
		return 0
	}))

	txTable.RawSetString("rollback", ls.NewFunction(func(ls *lua.LState) int {
		if *committed {
			return 0
		}
		*committed = true
		clearStateTx(ls, tx)
		if err := tx.Rollback(); err != nil {
			ls.RaiseError("tx.rollback(): %v", err)
			return 0
		}
		return 0
	}))

	return txTable
}

func collectArgs(ls *lua.LState, start int) []any {
	n := ls.GetTop()
	if n < start {
		return nil
	}
	args := make([]any, 0, n-start+1)
	for i := start; i <= n; i++ {
		args = append(args, luaToGo(ls.Get(i)))
	}
	return args
}

func isRawSelectQuery(query string) bool {
	q := strings.ToUpper(stripLeadingSQLComments(strings.TrimSpace(query)))
	verb := firstSQLWord(q, 0)
	if verb == "WITH" {
		verb = cteStatementVerb(q)
	}
	switch verb {
	case "SELECT", "VALUES", "TABLE", "PRAGMA", "SHOW", "EXPLAIN", "DESCRIBE":
		return true
	}
	return false
}

func isSQLWordChar(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func firstSQLWord(q string, i int) string {
	for i < len(q) && !isSQLWordChar(q[i]) {
		i++
	}
	start := i
	for i < len(q) && isSQLWordChar(q[i]) {
		i++
	}
	return q[start:i]
}

func sqlWordAt(q string, i int, word string) bool {
	if !strings.HasPrefix(q[i:], word) {
		return false
	}
	end := i + len(word)
	return end >= len(q) || !isSQLWordChar(q[end])
}

func skipSQLSpace(q string, i int) int {
	for i < len(q) && (q[i] == ' ' || q[i] == '\t' || q[i] == '\n' || q[i] == '\r') {
		i++
	}
	return i
}

// cteStatementVerb returns the verb of the statement that follows a WITH
// clause, so "WITH x AS (...) INSERT ..." is executed rather than queried.
func cteStatementVerb(q string) string {
	i := skipSQLSpace(q, len("WITH"))
	if sqlWordAt(q, i, "RECURSIVE") {
		i = skipSQLSpace(q, i+len("RECURSIVE"))
	}

	for {
		start := i
		for i < len(q) && isSQLWordChar(q[i]) {
			i++
		}
		if i == start {
			return ""
		}
		i = skipSQLSpace(q, i)
		if i < len(q) && q[i] == '(' {
			i = skipSQLSpace(q, skipSQLBalanced(q, i))
		}
		if !sqlWordAt(q, i, "AS") {
			return ""
		}
		i = skipSQLSpace(q, i+len("AS"))
		if sqlWordAt(q, i, "NOT") {
			i = skipSQLSpace(q, i+len("NOT"))
		}
		if sqlWordAt(q, i, "MATERIALIZED") {
			i = skipSQLSpace(q, i+len("MATERIALIZED"))
		}
		if i >= len(q) || q[i] != '(' {
			return ""
		}
		i = skipSQLSpace(q, skipSQLBalanced(q, i))
		if i < len(q) && q[i] == ',' {
			i = skipSQLSpace(q, i+1)
			continue
		}
		break
	}
	return firstSQLWord(q, i)
}

func skipSQLBalanced(q string, i int) int {
	depth := 0
	for i < len(q) {
		switch q[i] {
		case '\'', '"', '`':
			i = skipSQLQuoted(q, i)
			continue
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(q)
}

func skipSQLQuoted(q string, i int) int {
	quote := q[i]
	i++
	for i < len(q) {
		if q[i] == quote {
			if quote == '\'' && i+1 < len(q) && q[i+1] == '\'' {
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return i
}

// stripLeadingSQLComments removes -- and /* */ comments before the first
// keyword so a commented query is still classified correctly.
func stripLeadingSQLComments(q string) string {
	for {
		q = strings.TrimSpace(q)
		switch {
		case strings.HasPrefix(q, "--"):
			i := strings.IndexByte(q, '\n')
			if i < 0 {
				return ""
			}
			q = q[i+1:]
		case strings.HasPrefix(q, "/*"):
			i := strings.Index(q, "*/")
			if i < 0 {
				return ""
			}
			q = q[i+2:]
		default:
			return q
		}
	}
}

func buildModel(ls *lua.LState, db *database.Engine, table string, maxResults int) *lua.LTable {
	model := ls.NewTable()

	model.RawSetString("_table", lua.LString(table))

	model.RawSetString("all", ls.NewFunction(func(ls *lua.LState) int {
		qb := db.Table(table).WithExecutor(resolveDB(ls, db))
		limit := optionalLimit(ls)
		if maxResults > 0 && (limit < 0 || limit > maxResults) {
			limit = maxResults
		}
		if limit >= 0 {
			qb = qb.Limit(limit)
		}
		exists, _ := softDeleteColumnExists(resolveDB(ls, db), db.Driver(), table)
		if exists {
			qb = qb.WhereNull("deleted_at")
		}
		result, err := qb.Rows()
		if err != nil {
			ls.RaiseError("db.%s.all(): %v", table, err)
			return 0
		}
		defer result.Close()
		tbl, err := rowsToTable(ls, result)
		if err != nil {
			ls.RaiseError("db.%s.all(): %v", table, err)
			return 0
		}
		ls.Push(tbl)
		return 1
	}))

	model.RawSetString("find", ls.NewFunction(func(ls *lua.LState) int {
		id := ls.CheckInt64(1)
		qb := db.Table(table).WithExecutor(resolveDB(ls, db)).Where("id", id)
		row, err := qb.First()
		if err != nil {
			ls.Push(lua.LNil)
			return 1
		}
		rt := rowToTable(ls, row)
		attachSave(ls, rt, db, table)
		attachRelations(ls, rt, db)
		ls.Push(rt)
		return 1
	}))

	model.RawSetString("create", ls.NewFunction(func(ls *lua.LState) int {
		data := ls.CheckTable(1)
		goData := tableToGoMap(data)
		qb := db.Table(table).WithExecutor(resolveDB(ls, db))
		result, err := qb.Insert(goData)
		if err != nil {
			ls.RaiseError("db.%s.create(): %v", table, err)
			return 0
		}
		if id, ok := goData["id"]; ok {
			qb2 := qb.Where("id", id)
			row, err := qb2.First()
			if err == nil {
				rt := rowToTable(ls, row)
				attachSave(ls, rt, db, table)
				attachRelations(ls, rt, db)
				ls.Push(rt)
				return 1
			}
		}
		lastID, err := result.LastInsertId()
		if err == nil && lastID > 0 {
			qb2 := db.Table(table).WithExecutor(resolveDB(ls, db)).Where("id", lastID)
			row, err := qb2.First()
			if err == nil {
				rt := rowToTable(ls, row)
				attachSave(ls, rt, db, table)
				attachRelations(ls, rt, db)
				ls.Push(rt)
				return 1
			}
		}
		ls.Push(ls.NewTable())
		return 1
	}))

	model.RawSetString("update", ls.NewFunction(func(ls *lua.LState) int {
		id := ls.CheckInt64(1)
		data := ls.CheckTable(2)
		goData := tableToGoMap(data)
		result, err := db.Table(table).WithExecutor(resolveDB(ls, db)).Where("id", id).Update(goData)
		if err != nil {
			ls.RaiseError("db.%s.update(%d): %v", table, id, err)
			return 0
		}
		affected, _ := result.RowsAffected()
		ls.Push(lua.LNumber(affected))
		return 1
	}))

	model.RawSetString("first", ls.NewFunction(func(ls *lua.LState) int {
		row, err := db.Table(table).WithExecutor(resolveDB(ls, db)).First()
		if err != nil {
			ls.Push(lua.LNil)
			return 1
		}
		rt := rowToTable(ls, row)
		attachSave(ls, rt, db, table)
		attachRelations(ls, rt, db)
		ls.Push(rt)
		return 1
	}))

	model.RawSetString("where", ls.NewFunction(func(ls *lua.LState) int {
		field := ls.CheckString(1)
		value := luaToGo(ls.Get(2))
		qp := buildQueryProxy(ls, db, table)
		addWhereClause(ls, qp, field, "=", value, "AND")
		executeQueryProxyGet(ls, qp, db, table)
		return 1
	}))

	model.RawSetString("orWhere", ls.NewFunction(func(ls *lua.LState) int {
		field := ls.CheckString(1)
		value := luaToGo(ls.Get(2))
		qp := buildQueryProxy(ls, db, table)
		addWhereClause(ls, qp, field, "=", value, "OR")
		executeQueryProxyGet(ls, qp, db, table)
		return 1
	}))

	model.RawSetString("order_by", ls.NewFunction(func(ls *lua.LState) int {
		column := ls.CheckString(1)
		direction := "ASC"
		if ls.GetTop() >= 2 {
			direction = ls.CheckString(2)
		}
		qp := buildQueryProxy(ls, db, table)
		orders := qp.RawGetString("_orders").(*lua.LTable)
		entry := ls.NewTable()
		entry.RawSetString("column", lua.LString(column))
		entry.RawSetString("direction", lua.LString(direction))
		orders.RawSetInt(orders.Len()+1, entry)
		executeQueryProxyGet(ls, qp, db, table)
		return 1
	}))

	model.RawSetString("orderBy", ls.NewFunction(func(ls *lua.LState) int {
		column := ls.CheckString(1)
		direction := "ASC"
		if ls.GetTop() >= 2 {
			direction = ls.CheckString(2)
		}
		qp := buildQueryProxy(ls, db, table)
		orders := qp.RawGetString("_orders").(*lua.LTable)
		entry := ls.NewTable()
		entry.RawSetString("column", lua.LString(column))
		entry.RawSetString("direction", lua.LString(direction))
		orders.RawSetInt(orders.Len()+1, entry)
		executeQueryProxyGet(ls, qp, db, table)
		return 1
	}))

	model.RawSetString("limit", ls.NewFunction(func(ls *lua.LState) int {
		n := ls.CheckInt(1)
		qp := buildQueryProxy(ls, db, table)
		qp.RawSetString("_limit", lua.LNumber(n))
		executeQueryProxyGet(ls, qp, db, table)
		return 1
	}))

	model.RawSetString("offset", ls.NewFunction(func(ls *lua.LState) int {
		n := ls.CheckInt(1)
		qp := buildQueryProxy(ls, db, table)
		qp.RawSetString("_offset", lua.LNumber(n))
		executeQueryProxyGet(ls, qp, db, table)
		return 1
	}))

	model.RawSetString("count", ls.NewFunction(func(ls *lua.LState) int {
		qp := buildQueryProxy(ls, db, table)
		qb := applyQueryProxyToBuilder(ls, qp, db, table)
		n, err := qb.Count("")
		if err != nil {
			ls.Push(lua.LNumber(0))
			return 1
		}
		ls.Push(lua.LNumber(n))
		return 1
	}))

	model.RawSetString("exists", ls.NewFunction(func(ls *lua.LState) int {
		qp := buildQueryProxy(ls, db, table)
		qb := applyQueryProxyToBuilder(ls, qp, db, table)
		exists, err := qb.Exists()
		if err != nil {
			ls.Push(lua.LBool(false))
			return 1
		}
		ls.Push(lua.LBool(exists))
		return 1
	}))

	model.RawSetString("query", ls.NewFunction(func(ls *lua.LState) int {
		qp := buildQueryProxy(ls, db, table)
		ls.Push(qp)
		return 1
	}))

	model.RawSetString("withTrashed", ls.NewFunction(func(ls *lua.LState) int {
		qp := buildQueryProxy(ls, db, table)
		qp.RawSetString("_with_trashed", lua.LBool(true))
		ls.Push(qp)
		return 1
	}))

	model.RawSetString("onlyTrashed", ls.NewFunction(func(ls *lua.LState) int {
		qp := buildQueryProxy(ls, db, table)
		qp.RawSetString("_only_trashed", lua.LBool(true))
		ls.Push(qp)
		return 1
	}))

	model.RawSetString("forceDelete", ls.NewFunction(func(ls *lua.LState) int {
		id := ls.CheckInt64(1)
		result, err := db.Table(table).WithExecutor(resolveDB(ls, db)).Where("id", id).Delete()
		if err != nil {
			ls.RaiseError("db.%s.forceDelete(%d): %v", table, id, err)
			return 0
		}
		affected, _ := result.RowsAffected()
		ls.Push(lua.LNumber(affected))
		return 1
	}))

	model.RawSetString("delete", ls.NewFunction(func(ls *lua.LState) int {
		id := int64(0)
		if ls.Get(1).Type() == lua.LTTable {
			self := ls.CheckTable(1)
			if v := self.RawGetString("id"); v.Type() == lua.LTNumber {
				id = int64(v.(lua.LNumber))
			}
		} else {
			id = ls.CheckInt64(1)
		}
		exists, _ := softDeleteColumnExists(resolveDB(ls, db), db.Driver(), table)
		qb := db.Table(table).WithExecutor(resolveDB(ls, db))
		if exists {
			result, err := qb.Where("id", id).Update(map[string]any{
				"deleted_at": fmt.Sprintf("%d", timeNow()),
			})
			if err != nil {
				ls.RaiseError("db.%s.delete(%d): %v", table, id, err)
				return 0
			}
			affected, _ := result.RowsAffected()
			ls.Push(lua.LNumber(affected))
			return 1
		}
		result, err := qb.Where("id", id).Delete()
		if err != nil {
			ls.RaiseError("db.%s.delete(%d): %v", table, id, err)
			return 0
		}
		affected, _ := result.RowsAffected()
		ls.Push(lua.LNumber(affected))
		return 1
	}))

	model.RawSetString("restore", ls.NewFunction(func(ls *lua.LState) int {
		id := ls.CheckInt64(1)
		result, err := db.Table(table).WithExecutor(resolveDB(ls, db)).Where("id", id).Update(map[string]any{
			"deleted_at": nil,
		})
		if err != nil {
			ls.RaiseError("db.%s.restore(%d): %v", table, id, err)
			return 0
		}
		affected, _ := result.RowsAffected()
		ls.Push(lua.LNumber(affected))
		return 1
	}))

	model.RawSetString("truncate", ls.NewFunction(func(ls *lua.LState) int {
		_, err := resolveDB(ls, db).Exec("DELETE FROM " + quoteIdentifier(db.Driver(), table))
		if err != nil {
			ls.RaiseError("db.%s.truncate(): %v", table, err)
			return 0
		}
		return 0
	}))

	model.RawSetString("describe", ls.NewFunction(func(ls *lua.LState) int {
		query, qargs := describeQuery(db.Driver(), table)
		rows, err := resolveDB(ls, db).Query(query, qargs...)
		if err != nil {
			ls.RaiseError("db.%s.describe(): %v", table, err)
			return 0
		}
		defer rows.Close()
		tbl, err := rowsToTable(ls, rows)
		if err != nil {
			ls.RaiseError("db.%s.describe(): %v", table, err)
			return 0
		}
		ls.Push(tbl)
		return 1
	}))

	return model
}

func buildQueryProxy(ls *lua.LState, db *database.Engine, table string) *lua.LTable {
	_, mt := getQueryProto(ls, db, table)

	qp := ls.NewTable()
	qp.RawSetString("_table", lua.LString(table))
	qp.RawSetString("_wheres", ls.NewTable())
	qp.RawSetString("_orders", ls.NewTable())
	qp.RawSetString("_limit", lua.LNumber(-1))
	qp.RawSetString("_offset", lua.LNumber(-1))
	qp.RawSetString("_with_trashed", lua.LBool(false))
	qp.RawSetString("_only_trashed", lua.LBool(false))
	qp.RawSetString("_joins", ls.NewTable())
	qp.RawSetString("_groups", ls.NewTable())
	qp.RawSetString("_select", lua.LNil)

	ls.SetMetatable(qp, mt)

	return qp
}

type queryProtoStore struct {
	mu     sync.Mutex
	protos map[string]*lua.LTable
	metas  map[string]*lua.LTable
}

func getQueryProto(ls *lua.LState, db *database.Engine, table string) (*lua.LTable, *lua.LTable) {
	store := getProtoStore(ls)
	store.mu.Lock()
	proto, ok := store.protos[table]
	if !ok {
		proto = buildQueryProto(ls, db, table)
		mt := ls.NewTable()
		mt.RawSetString("__index", proto)
		store.protos[table] = proto
		store.metas[table] = mt
	}
	mt := store.metas[table]
	store.mu.Unlock()
	return proto, mt
}

func buildQueryProto(ls *lua.LState, db *database.Engine, table string) *lua.LTable {
	proto := ls.NewTable()

	proto.RawSetString("where", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		value := luaToGo(ls.Get(3))
		addWhereClause(ls, self, field, "=", value, "AND")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("orWhere", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		value := luaToGo(ls.Get(3))
		addWhereClause(ls, self, field, "=", value, "OR")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("orderBy", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		column := ls.CheckString(2)
		direction := "ASC"
		if ls.GetTop() >= 3 {
			direction = ls.CheckString(3)
		}
		orders := self.RawGetString("_orders").(*lua.LTable)
		entry := ls.NewTable()
		entry.RawSetString("column", lua.LString(column))
		entry.RawSetString("direction", lua.LString(direction))
		orders.RawSetInt(orders.Len()+1, entry)
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("limit", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		n := ls.CheckInt(2)
		self.RawSetString("_limit", lua.LNumber(n))
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("offset", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		n := ls.CheckInt(2)
		self.RawSetString("_offset", lua.LNumber(n))
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("withTrashed", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		self.RawSetString("_with_trashed", lua.LBool(true))
		self.RawSetString("_only_trashed", lua.LBool(false))
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("onlyTrashed", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		self.RawSetString("_only_trashed", lua.LBool(true))
		self.RawSetString("_with_trashed", lua.LBool(false))
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("whereIn", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		values := luaToGo(ls.Get(3))
		addWhereClause(ls, self, field, "IN", values, "AND")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("whereNotIn", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		values := luaToGo(ls.Get(3))
		addWhereClause(ls, self, field, "NOT IN", values, "AND")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("whereNull", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		addWhereClause(ls, self, field, "IS NULL", nil, "AND")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("whereNotNull", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		addWhereClause(ls, self, field, "IS NOT NULL", nil, "AND")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("orWhereNull", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		addWhereClause(ls, self, field, "IS NULL", nil, "OR")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("orWhereNotNull", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		field := ls.CheckString(2)
		addWhereClause(ls, self, field, "IS NOT NULL", nil, "OR")
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("join", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		tbl := ls.CheckString(2)
		on := ls.CheckString(3)
		joins := self.RawGetString("_joins").(*lua.LTable)
		entry := luaTableFromMap(ls, map[string]any{
			"table": tbl,
			"on":    on,
			"type":  "INNER",
		})
		joins.RawSetInt(joins.Len()+1, entry)
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("leftJoin", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		tbl := ls.CheckString(2)
		on := ls.CheckString(3)
		joins := self.RawGetString("_joins").(*lua.LTable)
		entry := luaTableFromMap(ls, map[string]any{
			"table": tbl,
			"on":    on,
			"type":  "LEFT",
		})
		joins.RawSetInt(joins.Len()+1, entry)
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("rightJoin", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		tbl := ls.CheckString(2)
		on := ls.CheckString(3)
		joins := self.RawGetString("_joins").(*lua.LTable)
		entry := luaTableFromMap(ls, map[string]any{
			"table": tbl,
			"on":    on,
			"type":  "RIGHT",
		})
		joins.RawSetInt(joins.Len()+1, entry)
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("groupBy", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		groups := self.RawGetString("_groups").(*lua.LTable)
		for i := 2; i <= ls.GetTop(); i++ {
			groups.RawSetInt(groups.Len()+1, lua.LString(ls.CheckString(i)))
		}
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("select", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		cols := ls.NewTable()
		for i := 2; i <= ls.GetTop(); i++ {
			cols.RawSetInt(cols.Len()+1, lua.LString(ls.CheckString(i)))
		}
		self.RawSetString("_select", cols)
		ls.Push(self)
		return 1
	}))

	proto.RawSetString("update", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		data := ls.CheckTable(2)
		goData := tableToGoMap(data)
		qb := applyQueryProxyToBuilder(ls, self, db, table)
		result, err := qb.Update(goData)
		if err != nil {
			ls.RaiseError("db.%s:update(): %v", table, err)
			return 0
		}
		affected, _ := result.RowsAffected()
		ls.Push(lua.LNumber(affected))
		return 1
	}))

	proto.RawSetString("delete", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		qb := applyQueryProxyToBuilder(ls, self, db, table)
		result, err := qb.Delete()
		if err != nil {
			ls.RaiseError("db.%s:delete(): %v", table, err)
			return 0
		}
		affected, _ := result.RowsAffected()
		ls.Push(lua.LNumber(affected))
		return 1
	}))

	proto.RawSetString("get", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		qb := applyQueryProxyToBuilder(ls, self, db, table)
		rows, err := qb.Rows()
		if err != nil {
			ls.RaiseError("db.%s:get(): %v", table, err)
			return 0
		}
		defer rows.Close()
		tbl, err := rowsToTable(ls, rows)
		if err != nil {
			ls.RaiseError("db.%s:get(): %v", table, err)
			return 0
		}
		ls.Push(tbl)
		return 1
	}))

	proto.RawSetString("first", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		qb := applyQueryProxyToBuilder(ls, self, db, table)
		row, err := qb.First()
		if err != nil {
			ls.Push(lua.LNil)
			return 1
		}
		rt := rowToTable(ls, row)
		attachSave(ls, rt, db, table)
		attachRelations(ls, rt, db)
		ls.Push(rt)
		return 1
	}))

	proto.RawSetString("count", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		qb := applyQueryProxyToBuilder(ls, self, db, table)
		n, err := qb.Count("")
		if err != nil {
			ls.Push(lua.LNumber(0))
			return 1
		}
		ls.Push(lua.LNumber(n))
		return 1
	}))

	proto.RawSetString("exists", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		qb := applyQueryProxyToBuilder(ls, self, db, table)
		exists, err := qb.Exists()
		if err != nil {
			ls.Push(lua.LBool(false))
			return 1
		}
		ls.Push(lua.LBool(exists))
		return 1
	}))

	return proto
}

func executeQueryProxyGet(ls *lua.LState, qp *lua.LTable, db *database.Engine, table string) {
	qb := applyQueryProxyToBuilder(ls, qp, db, table)
	rows, err := qb.Rows()
	if err != nil {
		ls.RaiseError("db.%s:get(): %v", table, err)
		return
	}
	defer rows.Close()
	tbl, err := rowsToTable(ls, rows)
	if err != nil {
		ls.RaiseError("db.%s:get(): %v", table, err)
		return
	}
	ls.Push(tbl)
}

// optionalLimit reads an optional numeric argument, e.g. Model.all(100) or
// Model:all(100).
func optionalLimit(ls *lua.LState) int {
	for i := 1; i <= ls.GetTop(); i++ {
		if v := ls.Get(i); v.Type() == lua.LTNumber {
			return int(v.(lua.LNumber))
		}
	}
	return -1
}

func addWhereClause(ls *lua.LState, qp *lua.LTable, field, operator string, value any, boolean string) {
	wheres := qp.RawGetString("_wheres").(*lua.LTable)
	idx := wheres.Len() + 1
	entry := luaTableFromMap(ls, map[string]any{
		"field":    field,
		"operator": operator,
		"value":    value,
		"boolean":  boolean,
	})
	wheres.RawSetInt(idx, entry)
}

func luaTableFromMap(ls *lua.LState, m map[string]any) *lua.LTable {
	tbl := ls.NewTable()
	for k, v := range m {
		tbl.RawSetString(k, goToLuaValue(ls, v))
	}
	return tbl
}

func applyQueryProxyToBuilder(ls *lua.LState, qp *lua.LTable, db *database.Engine, table string) *database.QueryBuilder {
	qb := db.Table(table).WithExecutor(resolveDB(ls, db))

	if withTrashed, ok := luaToGo(qp.RawGetString("_with_trashed")).(bool); ok && withTrashed {
	} else if onlyTrashed, ok := luaToGo(qp.RawGetString("_only_trashed")).(bool); ok && onlyTrashed {
		qb = qb.WhereNotNull("deleted_at")
	} else {
		exists, _ := softDeleteColumnExists(resolveDB(ls, db), db.Driver(), table)
		if exists {
			qb = qb.WhereNull("deleted_at")
		}
	}

	if sel := qp.RawGetString("_select"); sel.Type() == lua.LTTable {
		cols := make([]string, 0)
		sel.(*lua.LTable).ForEach(func(_, v lua.LValue) {
			cols = append(cols, string(v.(lua.LString)))
		})
		qb = qb.Select(cols...)
	}

	wheres := qp.RawGetString("_wheres").(*lua.LTable)
	for i := 1; ; i++ {
		entry := wheres.RawGetInt(i)
		if entry == lua.LNil {
			break
		}
		tbl := entry.(*lua.LTable)
		field := string(tbl.RawGetString("field").(lua.LString))
		operator := string(tbl.RawGetString("operator").(lua.LString))
		value := luaToGo(tbl.RawGetString("value"))
		boolean := string(tbl.RawGetString("boolean").(lua.LString))

		switch {
		case operator == "IS NULL":
			if boolean == "OR" {
				qb = qb.OrWhereNull(field)
			} else {
				qb = qb.WhereNull(field)
			}
		case operator == "IS NOT NULL":
			if boolean == "OR" {
				qb = qb.OrWhereNotNull(field)
			} else {
				qb = qb.WhereNotNull(field)
			}
		case operator == "IN":
			qb = qb.WhereIn(field, normalizeInValues(value))
		case operator == "NOT IN":
			qb = qb.WhereNotIn(field, normalizeInValues(value))
		default:
			if boolean == "OR" {
				qb = qb.OrWhere(field, operator, value)
			} else {
				qb = qb.Where(field, operator, value)
			}
		}
	}

	orders := qp.RawGetString("_orders").(*lua.LTable)
	for i := 1; ; i++ {
		entry := orders.RawGetInt(i)
		if entry == lua.LNil {
			break
		}
		tbl := entry.(*lua.LTable)
		column := string(tbl.RawGetString("column").(lua.LString))
		direction := string(tbl.RawGetString("direction").(lua.LString))
		qb = qb.OrderBy(column, direction)
	}

	if v := qp.RawGetString("_limit"); v.Type() == lua.LTNumber {
		n := int(v.(lua.LNumber))
		if n >= 0 {
			qb = qb.Limit(n)
		}
	}

	if v := qp.RawGetString("_offset"); v.Type() == lua.LTNumber {
		n := int(v.(lua.LNumber))
		if n >= 0 {
			qb = qb.Offset(n)
		}
	}

	joins := qp.RawGetString("_joins").(*lua.LTable)
	for i := 1; ; i++ {
		entry := joins.RawGetInt(i)
		if entry == lua.LNil {
			break
		}
		tbl := entry.(*lua.LTable)
		joinTbl := string(tbl.RawGetString("table").(lua.LString))
		on := string(tbl.RawGetString("on").(lua.LString))
		joinType := string(tbl.RawGetString("type").(lua.LString))
		switch joinType {
		case "LEFT":
			qb = qb.LeftJoin(joinTbl, on)
		case "RIGHT":
			qb = qb.RightJoin(joinTbl, on)
		default:
			qb = qb.Join(joinTbl, on)
		}
	}

	groups := qp.RawGetString("_groups").(*lua.LTable)
	groupCols := make([]string, 0)
	for i := 1; ; i++ {
		entry := groups.RawGetInt(i)
		if entry == lua.LNil {
			break
		}
		groupCols = append(groupCols, string(entry.(lua.LString)))
	}
	if len(groupCols) > 0 {
		qb = qb.GroupBy(groupCols...)
	}

	return qb
}

func attachSave(ls *lua.LState, row *lua.LTable, db *database.Engine, table string) {
	mt := ls.NewTable()
	mt.RawSetString("save", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		goData := tableToGoMap(self)
		id, hasID := goData["id"]
		if !hasID {
			ls.RaiseError("save(): row has no id field")
			return 0
		}
		delete(goData, "id")
		_, err := db.Table(table).WithExecutor(resolveDB(ls, db)).Where("id", id).Update(goData)
		if err != nil {
			ls.RaiseError("save(): %v", err)
			return 0
		}
		ls.Push(lua.LBool(true))
		return 1
	}))

	mt.RawSetString("__index", row)
	ls.SetMetatable(row, mt)
}

func attachRelations(ls *lua.LState, row *lua.LTable, db *database.Engine) {
	mt := ls.GetMetatable(row)
	if mt == nil || mt == lua.LNil {
		mt = ls.NewTable()
		ls.SetMetatable(row, mt)
	}
	mtTbl := mt.(*lua.LTable)
	mtTbl.RawSetString("__index", row)

	mtTbl.RawSetString("hasMany", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		relatedName := ls.CheckString(2)
		relatedTable := pluralizeSimple(console.NewStr(relatedName).Snake().String())
		foreignKey := singularize(relatedTable) + "_id"
		parentID := luaToGo(self.RawGetString("id"))
		qp := buildQueryProxy(ls, db, relatedTable)
		addWhereClause(ls, qp, foreignKey, "=", parentID, "AND")
		ls.Push(qp)
		return 1
	}))

	mtTbl.RawSetString("belongsTo", ls.NewFunction(func(ls *lua.LState) int {
		self := ls.CheckTable(1)
		parentName := ls.CheckString(2)
		parentTable := pluralizeSimple(console.NewStr(parentName).Snake().String())
		foreignKey := singularize(parentTable) + "_id"
		foreignVal := luaToGo(self.RawGetString(foreignKey))
		qp := buildQueryProxy(ls, db, parentTable)
		addWhereClause(ls, qp, "id", "=", foreignVal, "AND")
		row, err := applyQueryProxyToBuilder(ls, qp, db, parentTable).First()
		if err != nil {
			ls.Push(lua.LNil)
			return 1
		}
		rt := rowToTable(ls, row)
		attachSave(ls, rt, db, parentTable)
		attachRelations(ls, rt, db)
		ls.Push(rt)
		return 1
	}))
}

var softDelCacheMu sync.Mutex
var softDelCache = make(map[string]softDelCacheEntry)

type softDelCacheEntry struct {
	exists bool
	ts     int64
}

func describeQuery(driver, table string) (string, []any) {
	switch driver {
	case "postgres":
		// Table name is user data here, so bind it instead of interpolating.
		return "SELECT column_name, data_type, is_nullable, column_default FROM information_schema.columns WHERE table_name = $1 ORDER BY ordinal_position", []any{table}
	case "mysql":
		return "SHOW COLUMNS FROM " + quoteIdentifier(driver, table), nil
	default:
		return "PRAGMA table_info(" + quoteIdentifier(driver, table) + ")", nil
	}
}

// quoteIdentifier quotes a SQL identifier for the given driver.
func quoteIdentifier(driver, name string) string {
	if driver == "mysql" {
		return "`" + strings.ReplaceAll(name, "`", "``") + "`"
	}
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func singularize(table string) string {
	s := table
	if s == "" {
		return s
	}
	if len(s) > 3 && s[len(s)-3:] == "ies" {
		return s[:len(s)-3] + "y"
	}
	if len(s) > 2 && s[len(s)-2:] == "es" {
		if len(s) > 2 && (s[len(s)-3] == 's' || s[len(s)-3] == 'x' || s[len(s)-3] == 'h') {
			return s[:len(s)-2]
		}
	}
	if s[len(s)-1] == 's' && s != "s" {
		return s[:len(s)-1]
	}
	return s
}

var timeNow = func() int64 {
	return time.Now().Unix()
}

func softDeleteColumnExists(exec database.Executor, driver, table string) (bool, error) {
	key := driver + ":" + table
	softDelCacheMu.Lock()
	if entry, ok := softDelCache[key]; ok {
		if entry.ts > timeNow()-300 {
			softDelCacheMu.Unlock()
			return entry.exists, nil
		}
	}
	softDelCacheMu.Unlock()

	query, qargs := describeQuery(driver, table)
	rows, err := exec.Query(query, qargs...)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	result, err := database.NewResultFromRows(rows)
	if err != nil {
		return false, err
	}

	exists := false
	for _, row := range result.Rows {
		name := getStringField(row, "name", "Field", "column_name")
		if name == "deleted_at" {
			exists = true
			break
		}
	}

	softDelCacheMu.Lock()
	softDelCache[key] = softDelCacheEntry{exists: exists, ts: timeNow()}
	softDelCacheMu.Unlock()
	return exists, nil
}

func getStringField(row database.Row, keys ...string) string {
	for _, k := range keys {
		if v, ok := row[k]; ok {
			return fmt.Sprintf("%v", v)
		}
	}
	return ""
}

func tableToGoMap(tbl *lua.LTable) map[string]any {
	result := make(map[string]any)
	tbl.ForEach(func(key lua.LValue, val lua.LValue) {
		k := lvToString(key)
		v := luaToGo(val)
		result[k] = v
	})
	return result
}

func lvToString(v lua.LValue) string {
	switch val := v.(type) {
	case lua.LString:
		return string(val)
	default:
		return v.String()
	}
}

func luaToGo(v lua.LValue) any {
	switch val := v.(type) {
	case *lua.LNilType:
		return nil
	case lua.LBool:
		return bool(val)
	case lua.LNumber:
		return float64(val)
	case lua.LString:
		return string(val)
	case *lua.LTable:
		if tblIsArray(val) {
			var arr []any
			i := 1
			for {
				elem := val.RawGetInt(i)
				if elem == lua.LNil {
					break
				}
				arr = append(arr, luaToGo(elem))
				i++
			}
			return arr
		}
		m := make(map[string]any)
		val.ForEach(func(k lua.LValue, v lua.LValue) {
			m[lvToString(k)] = luaToGo(v)
		})
		return m
	default:
		return v.String()
	}
}

// tblIsArray reports whether tbl holds a Lua sequence. A single element is
// still a sequence: treating it as a map silently turned whereIn({x}) into a
// dropped filter and returned every row.
func tblIsArray(tbl *lua.LTable) bool {
	i := 1
	for {
		if tbl.RawGetInt(i) == lua.LNil {
			break
		}
		i++
	}
	return i > 1
}

// normalizeInValues coerces a Lua value into a slice for IN clauses. Empty or
// non-table values become an empty slice so the builder emits a clause that
// matches nothing (IN) or everything (NOT IN) instead of dropping the filter.
func normalizeInValues(value any) []any {
	switch v := value.(type) {
	case []any:
		return v
	case map[string]any:
		if len(v) == 0 {
			return nil
		}
	}
	return nil
}

// rowsToTable converts a result set into a Lua array, one row at a time, so a
// large SELECT is not buffered twice (once as Go maps, once as Lua tables).
func rowsToTable(ls *lua.LState, rows database.Rows) (*lua.LTable, error) {
	tbl := ls.NewTable()
	if rows == nil {
		return tbl, nil
	}

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}

	values := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}

	n := 0
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		rowTbl := ls.NewTable()
		for i, col := range cols {
			rowTbl.RawSetString(col, goToLuaValue(ls, values[i]))
		}
		n++
		tbl.RawSetInt(n, rowTbl)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return tbl, nil
}

func rowToTable(ls *lua.LState, row database.Row) *lua.LTable {
	tbl := ls.NewTable()
	if row == nil {
		return tbl
	}
	for k, v := range row {
		tbl.RawSetString(k, goToLuaValue(ls, v))
	}
	return tbl
}

func goToLuaValue(ls *lua.LState, v any) lua.LValue {
	switch val := v.(type) {
	case nil:
		return lua.LNil
	case string:
		return lua.LString(val)
	case int64:
		return lua.LNumber(val)
	case float64:
		return lua.LNumber(val)
	case int:
		return lua.LNumber(val)
	case bool:
		return lua.LBool(val)
	case []byte:
		return lua.LString(string(val))
	case []any:
		tbl := ls.NewTable()
		for i, item := range val {
			tbl.RawSetInt(i+1, goToLuaValue(ls, item))
		}
		return tbl
	case map[string]any:
		tbl := ls.NewTable()
		for k, v := range val {
			tbl.RawSetString(k, goToLuaValue(ls, v))
		}
		return tbl
	default:
		return lua.LString(fmt.Sprintf("%v", val))
	}
}

func pascalToSnakePlural(s string) string {
	return pluralizeSimple(console.NewStr(s).Snake().String())
}

func pluralizeSimple(s string) string {
	str := console.NewStr(s)
	if str.EndsWith("s") || str.EndsWith("x") || str.EndsWith("ch") || str.EndsWith("sh") {
		return s + "es"
	}
	if str.EndsWith("y") && len(s) > 1 {
		before := s[len(s)-2]
		if !isVowel(before) {
			return s[:len(s)-1] + "ies"
		}
	}
	return s + "s"
}

func isVowel(r byte) bool {
	return r == 'a' || r == 'e' || r == 'i' || r == 'o' || r == 'u'
}

func NewModelGlobal(db *database.Engine, opts ...DBModuleOption) lua.LGFunction {
	options := newDBModuleOptions(opts...)
	return func(ls *lua.LState) int {
		modelCache := ls.NewTable()
		tbl := ls.NewTable()

		tbl.RawSetString("new", ls.NewFunction(func(ls *lua.LState) int {
			tableName := ls.CheckString(2)
			model := buildModel(ls, db, tableName, options.maxResults)
			ls.Push(model)
			return 1
		}))

		tbl.RawSetString("from", ls.NewFunction(func(ls *lua.LState) int {
			tableName := ls.CheckString(2)
			model := buildModel(ls, db, tableName, options.maxResults)
			ls.Push(model)
			return 1
		}))

		rawget := ls.NewFunction(func(ls *lua.LState) int {
			key := ls.CheckString(2)
			if key == "new" || key == "from" {
				ls.Push(ls.NewTable())
				return 1
			}
			cached := ls.GetField(modelCache, key)
			if cached != lua.LNil {
				ls.Push(cached)
				return 1
			}
			tableName := pascalToSnakePlural(key)
			model := buildModel(ls, db, tableName, options.maxResults)
			ls.SetField(modelCache, key, model)
			ls.Push(model)
			return 1
		})

		mt := ls.NewTable()
		mt.RawSetString("__index", rawget)
		ls.SetMetatable(tbl, mt)
		ls.Push(tbl)
		return 1
	}
}
