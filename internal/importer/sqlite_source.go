package importer

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"modernc.org/sqlite"
)

// SQLiteSource implements Source for SQLite databases.
type SQLiteSource struct {
	db    *sql.DB
	conn  *sql.Conn
	table string
	query string
}

const sqliteLimitAttached = 7

var selectQueryRe = regexp.MustCompile(`(?is)^\s*(select|with)\b`)

// NewSQLiteSource creates a SQLite source. The database is opened read-only
// with ATTACH disabled and query must be a single SELECT, because the query
// can come from an API caller: ATTACH or VACUUM INTO would otherwise read or
// write arbitrary files on the server.
func NewSQLiteSource(dbPath, table, query string) (*SQLiteSource, error) {
	query = strings.TrimRight(strings.TrimSpace(query), "; \t\r\n")
	if query != "" && (!selectQueryRe.MatchString(query) || strings.Contains(query, ";")) {
		return nil, fmt.Errorf("sqlite query must be a single SELECT statement")
	}
	dsn := (&url.URL{Scheme: "file", OmitHost: true, Path: dbPath, RawQuery: "mode=ro&_pragma=query_only(1)"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(context.Background())
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if _, err := sqlite.Limit(conn, sqliteLimitAttached, 0); err != nil {
		conn.Close()
		db.Close()
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := conn.PingContext(context.Background()); err != nil {
		conn.Close()
		db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	return &SQLiteSource{db: db, conn: conn, table: table, query: query}, nil
}

func (s *SQLiteSource) Name() string { return s.table }

func (s *SQLiteSource) Stream(ctx context.Context) (<-chan Record, <-chan error) {
	records := make(chan Record, 64)
	errs := make(chan error, 1)

	go func() {
		defer close(records)
		defer close(errs)

		q := s.query
		if q == "" {
			q = fmt.Sprintf("SELECT * FROM %s", quoteIdent(s.table))
		}
		rows, err := s.conn.QueryContext(ctx, q)
		if err != nil {
			errs <- fmt.Errorf("query: %w", err)
			return
		}
		defer rows.Close()

		cols, err := rows.ColumnTypes()
		if err != nil {
			errs <- fmt.Errorf("column types: %w", err)
			return
		}

		colNames := make([]string, len(cols))
		for i, c := range cols {
			colNames[i] = c.Name()
		}

		if len(colNames) == 0 {
			errs <- fmt.Errorf("query returned zero columns")
			return
		}

		pk := colNames[0]

		rowIdx := 0
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				errs <- fmt.Errorf("scan: %w", err)
				return
			}

			fields := make(map[string]any, len(cols))
			var pkVal string
			for i, name := range colNames {
				fields[name] = mapSQLiteValue(vals[i])
				if name == pk {
					pkVal = fmt.Sprintf("%v", vals[i])
				}
			}

			rec := Record{
				SourceID:   fmt.Sprintf("sqlite:%s:%s", s.table, pkVal),
				SourceDSN:  "sqlite",
				Table:      s.table,
				Fields:     fields,
				PrimaryKey: pkVal,
			}
			select {
			case records <- rec:
			case <-ctx.Done():
				return
			}
			rowIdx++
		}
		if err := rows.Err(); err != nil {
			errs <- err
		}
	}()
	return records, errs
}

func (s *SQLiteSource) Close() error {
	s.conn.Close()
	return s.db.Close()
}

func mapSQLiteValue(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case time.Time:
		return val.Format(time.RFC3339)
	case []byte:
		return string(val)
	case int64:
		return val
	case float64:
		return val
	case bool:
		return val
	case string:
		return val
	default:
		return fmt.Sprintf("%v", val)
	}
}
