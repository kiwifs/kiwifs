package dataview

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
)

// Executor runs DQL queries against a SQLite database.
type Executor struct {
	db           *sql.DB
	indexer      *AutoIndexer
	maxScanRows  int
	queryTimeout time.Duration
}

// NewExecutor creates an executor using the given read-only database connection.
func NewExecutor(db *sql.DB) *Executor {
	return &Executor{db: db}
}

// SetAutoIndexer enables auto-indexing for frequently queried fields.
func (e *Executor) SetAutoIndexer(ai *AutoIndexer) {
	e.indexer = ai
}

// SetLimits configures resource limits for query execution.
func (e *Executor) SetLimits(maxRows int, timeout time.Duration) {
	e.maxScanRows = maxRows
	e.queryTimeout = timeout
}

// Query parses DQL, compiles to SQL, executes, and returns a QueryResult.
func (e *Executor) Query(ctx context.Context, dql string, limitOverride, offsetOverride int) (*QueryResult, error) {
	plan, err := ParseQuery(dql)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if limitOverride > 0 {
		plan.Limit = limitOverride
		if plan.Limit > maxLimit {
			plan.Limit = maxLimit
		}
	}
	if offsetOverride > 0 {
		plan.Offset = offsetOverride
	}
	result, err := e.Execute(ctx, plan)
	// The auto-indexer generates columns on file_meta, so it has nothing to
	// offer a record-grain query.
	if err == nil && e.indexer != nil && !isRecordGrain(plan.Source) {
		for _, field := range CollectFields(plan) {
			e.indexer.EnsureIndex(ctx, field)
		}
	}
	return result, err
}

// Execute runs a pre-parsed QueryPlan and returns results.
func (e *Executor) Execute(ctx context.Context, plan *QueryPlan) (*QueryResult, error) {
	if e.maxScanRows > 0 && (plan.Limit == 0 || plan.Limit > e.maxScanRows) {
		// Copy wholesale so a new QueryPlan field can never be silently
		// dropped by the row cap.
		capped := *plan
		capped.Limit = e.maxScanRows
		plan = &capped
	}
	if e.queryTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.queryTimeout)
		defer cancel()
	}

	start := time.Now()
	var sqlStr string
	var args []any
	var err error
	if e.indexer != nil {
		sqlStr, args, err = CompileSQLWithIndexer(plan, e.indexer)
	} else {
		sqlStr, args, err = CompileSQL(plan)
	}
	if err != nil {
		return nil, fmt.Errorf("compile: %w", err)
	}

	var result *QueryResult
	switch plan.Type {
	case "count":
		result, err = e.execCount(ctx, sqlStr, args)
	case "distinct":
		result, err = e.execDistinct(ctx, sqlStr, args, plan)
	case "task":
		result, err = e.execTask(ctx, sqlStr, args, plan)
	case "table", "list", "json", "calendar", "":
		if plan.GroupBy != "" {
			result, err = e.execGroupBy(ctx, sqlStr, args, plan)
		} else {
			result, err = e.execSelect(ctx, sqlStr, args, plan)
		}
	default:
		return nil, fmt.Errorf("unknown query type %q", plan.Type)
	}

	if elapsed := time.Since(start); elapsed > time.Second {
		log.Printf("dataview: slow query (%s): %s", elapsed, sqlStr)
	}
	// Clients expect an array here, and a nil slice is encoded as null.
	if result != nil && result.Rows == nil {
		result.Rows = []map[string]any{}
	}
	return result, err
}

func (e *Executor) execCount(ctx context.Context, sqlStr string, args []any) (*QueryResult, error) {
	var cnt int
	if err := e.db.QueryRowContext(ctx, sqlStr, args...).Scan(&cnt); err != nil {
		return nil, fmt.Errorf("count: %w", err)
	}
	return &QueryResult{
		Columns: []string{"count"},
		Rows:    []map[string]any{{"cnt": int64(cnt)}},
		Total:   cnt,
	}, nil
}

func (e *Executor) execDistinct(ctx context.Context, sqlStr string, args []any, plan *QueryPlan) (*QueryResult, error) {
	rows, err := e.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("distinct: %w", err)
	}
	defer rows.Close()

	field := ""
	if len(plan.Fields) > 0 {
		field = plan.Fields[0].Expr
	}
	result := &QueryResult{
		Columns: []string{field},
	}
	for rows.Next() {
		var val any
		if err := rows.Scan(&val); err != nil {
			return nil, err
		}
		result.Rows = append(result.Rows, map[string]any{field: val})
	}
	result.Total = len(result.Rows)
	return result, rows.Err()
}

func (e *Executor) execGroupBy(ctx context.Context, sqlStr string, args []any, plan *QueryPlan) (*QueryResult, error) {
	rows, err := e.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("group by: %w", err)
	}
	defer rows.Close()

	fieldNames := plan.FieldNames()
	displayNames := make([]string, len(plan.Fields))
	for i, fs := range plan.Fields {
		if fs.Alias != "" {
			displayNames[i] = fs.Alias
		} else {
			displayNames[i] = fs.Expr
		}
	}

	cols := append([]string{plan.GroupBy}, displayNames...)
	if !plan.WithoutID {
		cols = append([]string{plan.GroupBy, "_path"}, displayNames...)
	}

	groups := make(map[string]*GroupResult)
	var groupOrder []string

	for rows.Next() {
		var grp any
		fieldVals := make([]any, len(fieldNames))
		fieldPtrs := make([]any, len(fieldNames))
		for i := range fieldVals {
			fieldPtrs[i] = &fieldVals[i]
		}
		var path string
		var fmRaw string

		scanDest := make([]any, 0, 3+len(fieldNames))
		scanDest = append(scanDest, &grp)
		scanDest = append(scanDest, fieldPtrs...)
		scanDest = append(scanDest, &path, &fmRaw)

		if err := rows.Scan(scanDest...); err != nil {
			return nil, err
		}

		grpStr := fmt.Sprintf("%v", grp)
		if grp == nil {
			grpStr = ""
		}

		g, exists := groups[grpStr]
		if !exists {
			g = &GroupResult{Key: grpStr}
			groups[grpStr] = g
			groupOrder = append(groupOrder, grpStr)
		}
		g.Count++

		row := make(map[string]any)
		if !plan.WithoutID {
			row["_path"] = path
			row["path"] = path
		}
		for i, fs := range plan.Fields {
			val := decodeFieldValue(fs, fieldVals[i])
			name := fs.Expr
			if fs.Alias != "" {
				name = fs.Alias
			}
			row[name] = val
		}
		g.Rows = append(g.Rows, row)
	}

	result := &QueryResult{Columns: cols}
	for _, key := range groupOrder {
		g := groups[key]
		result.Groups = append(result.Groups, *g)
		for _, r := range g.Rows {
			rowWithGroup := make(map[string]any)
			for k, v := range r {
				rowWithGroup[k] = v
			}
			rowWithGroup[plan.GroupBy] = g.Key
			rowWithGroup["count"] = int64(g.Count)
			result.Rows = append(result.Rows, rowWithGroup)
		}
	}
	result.Total = len(result.Groups)
	return result, rows.Err()
}

// decodeFieldValue normalises one scanned column into a row value.
//
// rollup() returns a JSON array as text; decoding it here means consumers
// get a real list instead of a string that happens to look like one. A
// value that fails to decode is passed through unchanged rather than
// dropped.
func decodeFieldValue(fs FieldSpec, val any) any {
	if b, ok := val.([]byte); ok {
		val = string(b)
	}
	if !fieldReturnsJSONArray(fs) {
		return val
	}
	s, ok := val.(string)
	if !ok {
		return val
	}
	var decoded []any
	if err := json.Unmarshal([]byte(s), &decoded); err != nil {
		return val
	}
	return decoded
}

// fieldReturnsJSONArray reports whether a column is a rollup, whose SQL
// value is a json_group_array string.
func fieldReturnsJSONArray(fs FieldSpec) bool {
	fc, ok := fs.Parsed.(*FuncCall)
	return ok && strings.EqualFold(fc.Name, "rollup")
}

// taskRow is used to parse the JSON tasks column from file_meta.
type taskRow struct {
	Text      string         `json:"text"`
	Completed bool           `json:"completed"`
	Line      int            `json:"line"`
	Tags      []string       `json:"tags,omitempty"`
	Due       string         `json:"due,omitempty"`
	Meta      map[string]any `json:"meta,omitempty"`
}

func (e *Executor) execTask(ctx context.Context, sqlStr string, args []any, plan *QueryPlan) (*QueryResult, error) {
	rows, err := e.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("task query: %w", err)
	}
	defer rows.Close()

	cols := []string{"_path", "text", "completed", "line", "tags", "due"}
	result := &QueryResult{Columns: cols}

	for rows.Next() {
		var path string
		var tasksJSON string
		if err := rows.Scan(&path, &tasksJSON); err != nil {
			return nil, err
		}

		var fileTasks []taskRow
		if err := json.Unmarshal([]byte(tasksJSON), &fileTasks); err != nil {
			continue
		}

		for _, t := range fileTasks {
			// Apply WHERE filter on task-level fields if present
			if plan.Where != nil && !matchTaskWhere(plan.Where, t) {
				continue
			}

			row := map[string]any{
				"_path":     path,
				"path":      path,
				"text":      t.Text,
				"completed": t.Completed,
				"line":      int64(t.Line),
				"due":       t.Due,
			}
			if len(t.Tags) > 0 {
				row["tags"] = t.Tags
			}
			result.Rows = append(result.Rows, row)
		}
	}

	result.Total = len(result.Rows)
	return result, rows.Err()
}

// matchTaskWhere evaluates a WHERE expression against task-level fields.
func matchTaskWhere(expr Expr, t taskRow) bool {
	switch e := expr.(type) {
	case *BinaryExpr:
		switch e.Op {
		case OpAnd:
			return matchTaskWhere(e.Left, t) && matchTaskWhere(e.Right, t)
		case OpOr:
			return matchTaskWhere(e.Left, t) || matchTaskWhere(e.Right, t)
		case OpEq:
			left := evalTaskField(e.Left, t)
			right := evalTaskField(e.Right, t)
			return fmt.Sprintf("%v", left) == fmt.Sprintf("%v", right)
		case OpNeq:
			left := evalTaskField(e.Left, t)
			right := evalTaskField(e.Right, t)
			return fmt.Sprintf("%v", left) != fmt.Sprintf("%v", right)
		case OpLt, OpGt, OpLte, OpGte:
			return compareTaskValues(evalTaskField(e.Left, t), evalTaskField(e.Right, t), e.Op)
		case OpLike:
			left := fmt.Sprintf("%v", evalTaskField(e.Left, t))
			pattern := fmt.Sprintf("%v", evalTaskField(e.Right, t))
			return matchLikePattern(left, pattern)
		case OpNotLike:
			left := fmt.Sprintf("%v", evalTaskField(e.Left, t))
			pattern := fmt.Sprintf("%v", evalTaskField(e.Right, t))
			return !matchLikePattern(left, pattern)
		case OpIn:
			return matchTaskIn(evalTaskField(e.Left, t), e.Right, t)
		case OpNotIn:
			return !matchTaskIn(evalTaskField(e.Left, t), e.Right, t)
		}
	case *UnaryExpr:
		if e.Op == OpNot {
			return !matchTaskWhere(e.Expr, t)
		}
	case *IsNullExpr:
		val := evalTaskField(e.Expr, t)
		isNull := val == nil
		if e.Negate {
			return !isNull
		}
		return isNull
	case *BetweenExpr:
		val := evalTaskField(e.Expr, t)
		low := evalTaskField(e.Low, t)
		high := evalTaskField(e.High, t)
		return compareTaskValues(val, low, OpGte) && compareTaskValues(val, high, OpLte)
	case *FuncCall:
		if strings.ToLower(e.Name) == "contains" && len(e.Args) == 2 {
			slice := evalTaskField(e.Args[0], t)
			needle := fmt.Sprintf("%v", evalTaskField(e.Args[1], t))
			if tags, ok := slice.([]string); ok {
				for _, tag := range tags {
					if tag == needle {
						return true
					}
				}
			}
			return false
		}
	}
	return false
}

func compareTaskValues(left, right any, op Operator) bool {
	lf, lok := toFloat(left)
	rf, rok := toFloat(right)
	if lok && rok {
		switch op {
		case OpLt:
			return lf < rf
		case OpGt:
			return lf > rf
		case OpLte:
			return lf <= rf
		case OpGte:
			return lf >= rf
		}
	}
	lt, lok := normalizeComparableTime(left)
	rt, rok := normalizeComparableTime(right)
	if lok && rok {
		switch op {
		case OpLt:
			return lt.Before(rt)
		case OpGt:
			return lt.After(rt)
		case OpLte:
			return !lt.After(rt)
		case OpGte:
			return !lt.Before(rt)
		}
	}
	if lok || rok {
		return false
	}
	ls, rs := fmt.Sprintf("%v", left), fmt.Sprintf("%v", right)
	cmp := strings.Compare(ls, rs)
	switch op {
	case OpLt:
		return cmp < 0
	case OpGt:
		return cmp > 0
	case OpLte:
		return cmp <= 0
	case OpGte:
		return cmp >= 0
	}
	return false
}

// normalizeComparableTime parses ISO date or datetime strings for temporal comparisons.
func normalizeComparableTime(v any) (time.Time, bool) {
	s, ok := v.(string)
	if !ok || s == "" {
		return time.Time{}, false
	}
	layouts := []string{time.RFC3339, "2006-01-02T15:04:05Z", "2006-01-02"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case string:
		f, err := strconv.ParseFloat(n, 64)
		return f, err == nil
	}
	return 0, false
}

func matchLikePattern(value, pattern string) bool {
	v := strings.ToLower(value)
	p := strings.ToLower(pattern)
	prefix := strings.HasPrefix(p, "%")
	suffix := strings.HasSuffix(p, "%")
	core := strings.Trim(p, "%")
	if prefix && suffix {
		return strings.Contains(v, core)
	}
	if suffix {
		return strings.HasPrefix(v, core)
	}
	if prefix {
		return strings.HasSuffix(v, core)
	}
	return v == core
}

func matchTaskIn(needle any, listExpr Expr, t taskRow) bool {
	list, ok := listExpr.(*ListExpr)
	if !ok {
		return false
	}
	ns := fmt.Sprintf("%v", needle)
	for _, item := range list.Items {
		if fmt.Sprintf("%v", evalTaskField(item, t)) == ns {
			return true
		}
	}
	return false
}

func evalTaskField(expr Expr, t taskRow) any {
	switch e := expr.(type) {
	case *FieldRef:
		switch {
		case e.Path == "completed":
			return t.Completed
		case e.Path == "text":
			return t.Text
		case e.Path == "due":
			return t.Due
		case e.Path == "line":
			return int64(t.Line)
		case e.Path == "tags":
			return t.Tags
		case strings.HasPrefix(e.Path, "meta."):
			key := strings.TrimPrefix(e.Path, "meta.")
			if t.Meta != nil {
				return t.Meta[key]
			}
			return nil
		}
		return nil
	case *Literal:
		return e.Value
	case *FuncCall:
		return evalFuncCall(e, t)
	}
	return nil
}

func evalFuncCall(fc *FuncCall, t taskRow) any {
	switch strings.ToLower(fc.Name) {
	case "now":
		if len(fc.Args) != 0 {
			return nil
		}
		return time.Now().UTC().Format(time.RFC3339)
	case "date":
		if len(fc.Args) != 1 {
			return nil
		}
		return evalDateLiteral(fc.Args[0], t)
	case "days_ago":
		if len(fc.Args) != 1 {
			return nil
		}
		days, ok := evalNumericArg(fc.Args[0], t)
		if !ok {
			return nil
		}
		return time.Now().UTC().AddDate(0, 0, -int(days)).Format(time.RFC3339)
	default:
		return nil
	}
}

func evalDateLiteral(expr Expr, t taskRow) any {
	raw := evalScalarString(expr, t)
	if raw == "" {
		return nil
	}
	if parsed, ok := normalizeComparableTime(raw); ok {
		return parsed.Format("2006-01-02")
	}
	return nil
}

func evalScalarString(expr Expr, t taskRow) string {
	switch e := expr.(type) {
	case *Literal:
		if s, ok := e.Value.(string); ok {
			return s
		}
	case *FieldRef:
		if v := evalTaskField(e, t); v != nil {
			return fmt.Sprintf("%v", v)
		}
	}
	return ""
}

func evalNumericArg(expr Expr, t taskRow) (float64, bool) {
	switch e := expr.(type) {
	case *Literal:
		return toFloat(e.Value)
	case *FieldRef:
		return toFloat(evalTaskField(e, t))
	}
	return 0, false
}

func (e *Executor) execSelect(ctx context.Context, sqlStr string, args []any, plan *QueryPlan) (*QueryResult, error) {
	rows, err := e.db.QueryContext(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("select: %w", err)
	}
	defer rows.Close()

	displayNames := make([]string, len(plan.Fields))
	for i, fs := range plan.Fields {
		if fs.Alias != "" {
			displayNames[i] = fs.Alias
		} else {
			displayNames[i] = fs.Expr
		}
	}

	var cols []string
	if !plan.WithoutID {
		cols = append(cols, "_path")
	}
	cols = append(cols, displayNames...)

	result := &QueryResult{Columns: cols}

	var fetched int
	for rows.Next() {
		fetched++
		if fetched > plan.Limit {
			result.HasMore = true
			continue
		}

		fieldVals := make([]any, len(plan.Fields))
		fieldPtrs := make([]any, len(plan.Fields))
		for i := range fieldVals {
			fieldPtrs[i] = &fieldVals[i]
		}
		var path, fmRaw string

		var scanDest []any
		if !plan.WithoutID {
			scanDest = append(scanDest, &path)
		}
		scanDest = append(scanDest, fieldPtrs...)
		scanDest = append(scanDest, &fmRaw)

		if err := rows.Scan(scanDest...); err != nil {
			return nil, err
		}

		row := make(map[string]any)
		if !plan.WithoutID {
			row["_path"] = path
			row["path"] = path
		}
		for i, fs := range plan.Fields {
			val := decodeFieldValue(fs, fieldVals[i])
			name := fs.Expr
			if fs.Alias != "" {
				name = fs.Alias
			}
			row[name] = val
		}
		result.Rows = append(result.Rows, row)
	}

	result.Total = len(result.Rows)
	if result.HasMore {
		result.Total = -1
	}

	return result, rows.Err()
}

// ErrSelectionTooLarge is returned by SelectPaths when more pages match
// than the executor's scan limit allows.
var ErrSelectionTooLarge = fmt.Errorf("selection matches too many pages")

// SelectPaths returns every page path a query selects, unpaged: what a
// bulk edit needs, where a query result normally stops at LIMIT. query is a
// full DQL query (LIST/TABLE … WHERE …) or just a WHERE expression. Only
// page-grain queries select pages.
func (e *Executor) SelectPaths(ctx context.Context, query string) ([]string, error) {
	q := strings.TrimSpace(query)
	upper := strings.ToUpper(q)
	if !strings.HasPrefix(upper, "LIST") && !strings.HasPrefix(upper, "TABLE") {
		q = "LIST WHERE " + q
	}
	plan, err := ParseQuery(q)
	if err != nil {
		return nil, fmt.Errorf("parse: %w", err)
	}
	if isRecordGrain(plan.Source) || plan.WithoutID {
		return nil, fmt.Errorf("a selection must return pages, not records")
	}
	limit := e.maxScanRows
	if limit <= 0 {
		limit = 10000
	}
	plan.Fields = nil
	plan.GroupBy = ""
	plan.Limit = limit
	plan.Offset = 0
	res, err := e.Execute(ctx, plan)
	if err != nil {
		return nil, err
	}
	if res.HasMore {
		return nil, fmt.Errorf("%w (more than %d); narrow the query", ErrSelectionTooLarge, limit)
	}
	out := make([]string, 0, len(res.Rows))
	for _, row := range res.Rows {
		if p, ok := row["_path"].(string); ok && p != "" {
			out = append(out, p)
		}
	}
	return out, nil
}
