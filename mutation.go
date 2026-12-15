package softdelete

import (
	"context"
	"fmt"
	"slices"
	"time"
)

type Action string

const (
	SoftDeleted     Action = "SoftDeleted"
	Restored        Action = "Restored"
	ForceDeleted    Action = "ForceDeleted"
	ReviewRetention Action = "ReviewRetention"
)

type Request struct {
	Subject    string
	Tenant, ID int64
	Action     Action
}
type PurgePermit struct{ Subject string }
type Event struct {
	Action               Action
	Table                string
	Tenant, ID, Affected int64
}
type Status uint8

const (
	NoChange Status = iota
	Applied
)

type MutationResult struct {
	Status   Status
	Affected int64
}

func (r *Repository[T]) SoftDelete(ctx context.Context, id int64) (MutationResult, error) {
	return r.Query().SoftDelete(ctx, id)
}
func (r *Repository[T]) Restore(ctx context.Context, id int64) (MutationResult, error) {
	return r.Query().Restore(ctx, id)
}
func (r *Repository[T]) ForceDelete(ctx context.Context, id int64, p PurgePermit) (MutationResult, error) {
	return r.Query().OnlyTrashed().force(ctx, id, p)
}
func (q Query[T]) force(ctx context.Context, id int64, p PurgePermit) (MutationResult, error) {
	if id < 1 {
		return MutationResult{}, ErrInvalid
	}
	if err := q.r.authorize(ctx, id, p, ForceDeleted); err != nil {
		return MutationResult{}, err
	}
	if k := q.r.cfg.HoldColumn; k != "" {
		q = q.Where(k, false)
	}
	return q.bounded([]int64{id}).mutate(ctx, ForceDeleted, "", nil)
}
func (r *Repository[T]) authorize(ctx context.Context, id int64, p PurgePermit, a Action) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.cfg.Authorize == nil || p.Subject == "" {
		return ErrDenied
	}
	if e := r.cfg.Authorize(ctx, Request{p.Subject, r.cfg.Tenant, id, a}); e != nil {
		return fmt.Errorf("%w: %w", ErrDenied, e)
	}
	return nil
}
func (q Query[T]) SoftDelete(ctx context.Context, ids ...int64) (MutationResult, error) {
	if q.mode == OnlyTrashed {
		return MutationResult{}, ErrUnsupported
	}
	return q.WithoutTrashed().bounded(ids).mutate(ctx, SoftDeleted, "", nil)
}

// Restore always requires a non-null deletion timestamp.
func (q Query[T]) Restore(ctx context.Context, ids ...int64) (MutationResult, error) {
	return q.OnlyTrashed().bounded(ids).mutate(ctx, Restored, "", nil)
}
func (q Query[T]) Update(ctx context.Context, column string, value any, ids ...int64) (MutationResult, error) {
	if !slices.Contains(q.r.cfg.Writable, column) || !valid(value) {
		return MutationResult{}, ErrInvalid
	}
	return q.bounded(ids).mutate(ctx, "", column, value)
}
func (q Query[T]) mutate(ctx context.Context, a Action, k string, v any) (MutationResult, error) {
	var result MutationResult
	s, e := q.start(ctx)
	if e != nil {
		return result, e
	}
	c := q.r.cfg
	if len(q.ids) == 0 {
		return result, ErrInvalid
	}
	query := "UPDATE " + s.name(c.Table) + " SET "
	switch a {
	case SoftDeleted:
		query += s.name(c.DeletedColumn) + " = " + s.bind(c.Clock().UTC().Truncate(time.Microsecond))
	case Restored:
		query += s.name(c.DeletedColumn) + " = NULL"
	case ForceDeleted:
		query = "DELETE FROM " + s.name(c.Table)
	default:
		query += s.name(k) + " = " + s.bind(v)
	}
	res, e := s.db.ExecContext(ctx, query+q.filter(s), s.args...)
	if e != nil {
		if a == Restored && c.UniqueViolation != nil && c.UniqueViolation(e) {
			return result, fmt.Errorf("%w: %w", ErrRestoreConflict, e)
		}
		return result, e
	}
	n, e := res.RowsAffected()
	if e != nil || n == 0 {
		return result, e
	}
	result = MutationResult{Applied, n}
	if c.Publish != nil && a != "" {
		event := Event{Action: a, Table: c.Table, Tenant: c.Tenant, Affected: n}
		if len(q.ids) == 1 {
			event.ID = q.ids[0]
		}
		if e = c.DB.AfterCommit(ctx, func(ctx context.Context) error { return c.Publish(ctx, event) }); e != nil {
			return result, fmt.Errorf("%w: %w", ErrEvent, e)
		}
	}
	return result, nil
}
