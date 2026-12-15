package softdelete

import (
	"context"
	"errors"
	"time"
)

type Audit struct {
	Tenant, ID int64
	Subject    string
	Cutoff     time.Time
	Outcome    string
}
type Retention struct {
	Permit       PurgePermit
	Before       time.Time
	Limit, Batch int
	Execute      bool
	Held         func(context.Context, int64, int64) (bool, error)
	Audit        func(context.Context, Audit) error
}
type Report struct{ Examined, Held, Eligible, Deleted int }

// Purge inspects a bounded keyset. Execute is false unless explicitly enabled.
// The hold flag is rechecked by the physical DELETE to close the policy read race.
func (r *Repository[T]) Purge(ctx context.Context, p Retention) (Report, error) {
	var out Report
	c := r.cfg
	if p.Before.IsZero() || !p.Before.Before(c.Clock()) || p.Batch < 1 || p.Batch > MaxBatch || p.Limit < 1 || p.Limit > 10000 || p.Audit == nil || p.Held == nil || c.HoldColumn == "" {
		return out, ErrInvalid
	}
	if e := r.authorize(ctx, 0, p.Permit, ReviewRetention); e != nil {
		return out, e
	}
	q := r.Query().OnlyTrashed().Where(c.HoldColumn, false)
	q.before = p.Before.UTC()
	for out.Examined < p.Limit {
		ids, e := collect(ctx, q, []string{c.Key}, func(s Scanner) (int64, error) { var id int64; e := s.Scan(&id); return id, e }, min(p.Batch, p.Limit-out.Examined), 0)
		if e != nil || len(ids) == 0 {
			return out, e
		}
		for _, id := range ids {
			if id <= q.after {
				return out, ErrInvalid
			}
			q.after = id
			out.Examined++
			held, e := p.Held(ctx, c.Tenant, id)
			if e != nil {
				return out, e
			}
			log := func(outcome string) error {
				return p.Audit(ctx, Audit{c.Tenant, id, p.Permit.Subject, q.before, outcome})
			}
			if held {
				out.Held++
				if e = log("held"); e != nil {
					return out, e
				}
				continue
			}
			out.Eligible++
			if !p.Execute {
				if e = log("preview"); e != nil {
					return out, e
				}
				continue
			}
			if e = log("attempt"); e != nil {
				return out, e
			}
			target := q
			target.after = 0
			res, e := target.force(ctx, id, p.Permit)
			out.Deleted += int(res.Affected)
			if e != nil {
				return out, errors.Join(e, log("error"))
			}
			outcome := "unchanged"
			if res.Affected != 0 {
				outcome = "deleted"
			}
			if e = log(outcome); e != nil {
				return out, e
			}
		}
	}
	return out, nil
}
