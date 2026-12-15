package softdelete

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type statement struct {
	db      Executor
	dialect Dialect
	args    []any
}

func (s *statement) name(k string) string {
	quote := "\""
	if s.dialect == MySQL {
		quote = "\x60"
	}
	return quote + k + quote
}
func (s *statement) bind(v any) string {
	s.args = append(s.args, v)
	if s.dialect == Postgres {
		return "$" + strconv.Itoa(len(s.args))
	}
	return "?"
}
func (q Query[T]) start(ctx context.Context) (*statement, error) {
	if q.err != nil {
		return nil, q.err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ex, d, err := q.r.cfg.DB.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	if ex == nil || (d != SQLite && d != Postgres && d != MySQL) {
		return nil, ErrUnsupported
	}
	return &statement{db: ex, dialect: d}, nil
}
func (q Query[T]) filter(s *statement) string {
	c := q.r.cfg
	parts := []string{s.name(c.TenantColumn) + " = " + s.bind(c.Tenant)}
	for _, f := range c.Scopes {
		if !q.omit[f.Name] {
			parts = append(parts, s.name(f.Column)+" = "+s.bind(f.Value))
		}
	}
	switch q.mode {
	case ActiveOnly:
		parts = append(parts, s.name(c.DeletedColumn)+" IS NULL")
	case OnlyTrashed:
		parts = append(parts, s.name(c.DeletedColumn)+" IS NOT NULL")
	}
	for _, g := range q.groups {
		ors := make([]string, len(g))
		for i, e := range g {
			ors[i] = s.name(e.Column) + " = " + s.bind(e.Value)
		}
		parts = append(parts, "("+strings.Join(ors, " OR ")+")")
	}
	if len(q.ids) > 0 {
		a := make([]string, len(q.ids))
		for i, id := range q.ids {
			a[i] = s.bind(id)
		}
		parts = append(parts, s.name(c.Key)+" IN ("+strings.Join(a, ",")+")")
	}
	if q.after > 0 {
		parts = append(parts, s.name(c.Key)+" > "+s.bind(q.after))
	}
	if !q.before.IsZero() {
		parts = append(parts, s.name(c.DeletedColumn)+" < "+s.bind(q.before))
	}
	return " WHERE " + strings.Join(parts, " AND ")
}
func (q Query[T]) rows(ctx context.Context, columns []string, limit, offset int, aggregate string) (*sql.Rows, error) {
	s, err := q.start(ctx)
	if err != nil {
		return nil, err
	}
	c := q.r.cfg
	projection := aggregate
	if aggregate == "" {
		names := make([]string, len(columns))
		for i, k := range columns {
			if !q.r.allowed[k] {
				return nil, ErrInvalid
			}
			names[i] = s.name(k)
		}
		projection = strings.Join(names, ",")
	}
	query := "SELECT " + projection + " FROM " + s.name(c.Table) + q.filter(s)
	if aggregate == "" {
		query += " ORDER BY "
		if q.order != "" {
			query += s.name(q.order)
			if q.desc {
				query += " DESC"
			}
			if q.order != c.Key {
				query += ", "
			}
		}
		if q.order != c.Key {
			query += s.name(c.Key)
		}
	}
	if limit > 0 {
		query += " LIMIT " + strconv.Itoa(limit) + " OFFSET " + strconv.Itoa(offset)
	}
	return s.db.QueryContext(ctx, query, s.args...)
}
func collect[T, U any](ctx context.Context, q Query[T], cols []string, scan func(Scanner) (U, error), limit, offset int) ([]U, error) {
	if len(cols) == 0 || scan == nil {
		return nil, ErrInvalid
	}
	rows, err := q.rows(ctx, cols, limit, offset, "")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []U{}
	for rows.Next() {
		v, e := scan(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func Select[T, U any](ctx context.Context, q Query[T], columns []string, scan func(Scanner) (U, error)) ([]U, error) {
	return collect(ctx, q, columns, scan, 0, 0)
}
func (q Query[T]) Get(ctx context.Context) ([]T, error) {
	return Select(ctx, q, q.r.cfg.Columns, q.r.cfg.Scan)
}
func (q Query[T]) Page(ctx context.Context, limit, offset int) ([]T, error) {
	if limit < 1 || limit > MaxBatch || offset < 0 {
		return nil, ErrInvalid
	}
	return collect(ctx, q, q.r.cfg.Columns, q.r.cfg.Scan, limit, offset)
}
func (q Query[T]) After(ctx context.Context, id int64, limit int) ([]T, error) {
	if id < 0 || q.order != "" {
		return nil, ErrInvalid
	}
	q.after = id
	return q.Page(ctx, limit, 0)
}
func (q Query[T]) First(ctx context.Context) (T, error) {
	var z T
	rows, e := q.Page(ctx, 1, 0)
	if e != nil {
		return z, e
	}
	if len(rows) == 0 {
		return z, sql.ErrNoRows
	}
	return rows[0], nil
}
func (q Query[T]) Count(ctx context.Context) (int64, error) {
	rows, e := q.rows(ctx, nil, 0, 0, "COUNT(*)")
	if e != nil {
		return 0, e
	}
	defer rows.Close()
	if !rows.Next() {
		if rows.Err() != nil {
			return 0, rows.Err()
		}
		return 0, sql.ErrNoRows
	}
	var n int64
	e = rows.Scan(&n)
	return n, e
}
func (q Query[T]) Exists(ctx context.Context) (bool, error) {
	rows, e := q.rows(ctx, nil, 1, 0, "1")
	if e != nil {
		return false, e
	}
	defer rows.Close()
	ok := rows.Next()
	return ok, rows.Err()
}

// Related fetches a batch of children or parents using one scoped query.
func (q Query[T]) Related(ctx context.Context, key string, ids []int64) ([]T, error) {
	if len(ids) == 0 {
		return nil, ErrInvalid
	}
	if len(ids) > MaxBatch {
		return nil, ErrInvalid
	}
	items := make([]Equal, len(ids))
	for i, id := range ids {
		if id <= 0 {
			return nil, ErrInvalid
		}
		items[i] = Equal{key, id}
	}
	return q.AnyOf(items...).Get(ctx)
}

// Find resolves one key with all current tenant, scope and deletion predicates.
// An inaccessible row and an absent row both return sql.ErrNoRows.
func (q Query[T]) Find(ctx context.Context, id int64) (T, error) {
	return q.bounded([]int64{id}).First(ctx)
}

// FindMany loads a bounded set of keys in one scoped query. Repeated keys
// return one row. Ordering follows OrderBy, with the key as tie-breaker.
func (q Query[T]) FindMany(ctx context.Context, ids ...int64) ([]T, error) {
	return q.bounded(ids).Get(ctx)
}
