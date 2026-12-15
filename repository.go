// Package softdelete enforces tenant and lifecycle predicates on explicit SQL operations.
package softdelete

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"time"
)

var (
	ErrInvalid         = errors.New("softdelete: invalid configuration or input")
	ErrDenied          = errors.New("softdelete: authorization denied")
	ErrRestoreConflict = errors.New("softdelete: restore would violate uniqueness")
	ErrUnsupported     = errors.New("softdelete: unsupported operation")
	ErrEvent           = errors.New("softdelete: event dispatch failed")
)

type Dialect string

const (
	SQLite   Dialect = "sqlite"
	Postgres Dialect = "postgres"
	MySQL    Dialect = "mysql"
)
const MaxBatch = 256

type Executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// Backend must resolve the same transaction for SQL and commit hooks.
type Backend interface {
	Resolve(context.Context) (Executor, Dialect, error)
	AfterCommit(context.Context, func(context.Context) error) error
}

// SQL uses a caller-owned pool or transaction. Transactions need a commit scheduler for events.
type SQL struct {
	Pool     *sql.DB
	Tx       *sql.Tx
	Driver   Dialect
	Schedule func(context.Context, func(context.Context) error) error
}

func (s SQL) Resolve(context.Context) (Executor, Dialect, error) {
	if s.Tx != nil {
		return s.Tx, s.Driver, nil
	}
	if s.Pool == nil {
		return nil, "", ErrInvalid
	}
	return s.Pool, s.Driver, nil
}
func (s SQL) AfterCommit(ctx context.Context, f func(context.Context) error) error {
	if s.Tx == nil {
		return f(ctx)
	}
	if s.Schedule == nil {
		return ErrUnsupported
	}
	return s.Schedule(ctx, f)
}

type Scope struct {
	Name, Column string
	Value        any
	Removable    bool
}
type Scanner interface{ Scan(...any) error }
type Config[T any] struct {
	DB                                      Backend
	Table, Key, TenantColumn, DeletedColumn string
	Tenant                                  int64
	Columns, Writable                       []string
	HoldColumn                              string
	Scan                                    func(Scanner) (T, error)
	Scopes                                  []Scope
	Clock                                   func() time.Time
	UniqueViolation                         func(error) bool
	Authorize                               func(context.Context, Request) error
	Publish                                 func(context.Context, Event) error
}
type Repository[T any] struct {
	cfg     Config[T]
	allowed map[string]bool
}

var identifier = regexp.MustCompile("^[a-z_][a-z0-9_]{0,62}$")

func valid(v any) bool {
	switch v.(type) {
	case string, int, int64, bool, float64, time.Time:
		return true
	}
	return false
}
func NewRepository[T any](c Config[T]) (*Repository[T], error) {
	if c.Key == "" {
		c.Key = "id"
	}
	if c.TenantColumn == "" {
		c.TenantColumn = "tenant_id"
	}
	if c.DeletedColumn == "" {
		c.DeletedColumn = "deleted_at"
	}
	if c.Clock == nil {
		c.Clock = time.Now
	}
	if c.DB == nil || c.Scan == nil || c.Tenant <= 0 || !identifier.MatchString(c.Table) || len(c.Columns) == 0 {
		return nil, ErrInvalid
	}
	if ptr, ok := c.DB.(*SQL); ok {
		if ptr == nil {
			return nil, ErrInvalid
		}
		c.DB = *ptr
	}
	if s, ok := c.DB.(SQL); ok && s.Tx != nil && c.Publish != nil && s.Schedule == nil {
		return nil, ErrUnsupported
	}
	cols := map[string]bool{}
	for _, k := range c.Columns {
		if !identifier.MatchString(k) || cols[k] {
			return nil, fmt.Errorf("%w: columns", ErrInvalid)
		}
		cols[k] = true
	}
	protected := map[string]bool{c.Key: true, c.TenantColumn: true, c.DeletedColumn: true}
	if len(protected) != 3 {
		return nil, ErrInvalid
	}
	for k := range protected {
		if !cols[k] {
			return nil, ErrInvalid
		}
	}
	names := map[string]bool{}
	for _, s := range c.Scopes {
		if !identifier.MatchString(s.Name) || names[s.Name] || !cols[s.Column] || !valid(s.Value) {
			return nil, ErrInvalid
		}
		names[s.Name] = true
		protected[s.Column] = true
	}
	if c.HoldColumn != "" {
		if !cols[c.HoldColumn] || c.HoldColumn == c.Key || c.HoldColumn == c.TenantColumn || c.HoldColumn == c.DeletedColumn {
			return nil, ErrInvalid
		}
		protected[c.HoldColumn] = true
	}
	for _, k := range c.Writable {
		if !cols[k] || protected[k] {
			return nil, ErrInvalid
		}
	}
	c.Columns = slices.Clone(c.Columns)
	c.Writable = slices.Clone(c.Writable)
	c.Scopes = slices.Clone(c.Scopes)
	return &Repository[T]{c, cols}, nil
}

type TrashMode uint8

const (
	ActiveOnly TrashMode = iota
	WithTrashed
	OnlyTrashed
)

type Equal struct {
	Column string
	Value  any
}
type Query[T any] struct {
	r      *Repository[T]
	mode   TrashMode
	omit   map[string]bool
	groups [][]Equal
	order  string
	desc   bool
	ids    []int64
	after  int64
	before time.Time
	err    error
}

func (r *Repository[T]) Query() Query[T]    { return Query[T]{r: r, omit: map[string]bool{}} }
func (q Query[T]) WithTrashed() Query[T]    { q.mode = WithTrashed; return q }
func (q Query[T]) OnlyTrashed() Query[T]    { q.mode = OnlyTrashed; return q }
func (q Query[T]) WithoutTrashed() Query[T] { q.mode = ActiveOnly; return q }
func (q Query[T]) WithoutScope(name string) Query[T] {
	for _, s := range q.r.cfg.Scopes {
		if s.Name == name && s.Removable {
			q.omit = maps.Clone(q.omit)
			q.omit[name] = true
			return q
		}
	}
	q.err = ErrDenied
	return q
}
func (q Query[T]) Where(k string, v any) Query[T] { return q.AnyOf(Equal{k, v}) }

// AnyOf adds an AND group containing equality alternatives.
func (q Query[T]) AnyOf(items ...Equal) Query[T] {
	if len(items) == 0 || len(items) > MaxBatch {
		q.err = ErrInvalid
		return q
	}
	for _, e := range items {
		if !q.r.allowed[e.Column] || !valid(e.Value) {
			q.err = ErrInvalid
			return q
		}
	}
	q.groups = append(slices.Clip(q.groups), slices.Clone(items))
	return q
}
func (q Query[T]) OrderBy(k string, desc bool) Query[T] {
	if !q.r.allowed[k] {
		q.err = ErrInvalid
	}
	q.order = k
	q.desc = desc
	return q
}
func (q Query[T]) bounded(ids []int64) Query[T] {
	if len(ids) == 0 || len(ids) > MaxBatch {
		q.err = ErrInvalid
	}
	for _, id := range ids {
		if id <= 0 {
			q.err = ErrInvalid
		}
	}
	q.ids = slices.Clone(ids)
	return q
}
