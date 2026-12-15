package softdelete_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	sd "github.com/abdulsalamalkhatib96/laravel-go-soft-deletes"
	"github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/laravel"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type Item struct {
	ID, TenantID, ParentID int64
	Email                  string
	Held, Visible          bool
	DeletedAt              *time.Time
}

func must(t testing.TB, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func want[T comparable](t testing.TB, a, b T) {
	t.Helper()
	if a != b {
		t.Fatalf("got %v want %v", a, b)
	}
}
func setup(t testing.TB, url string) (context.Context, sd.Config[Item]) {
	t.Helper()
	d, e := db.Open(db.Config{URL: url}, sqlite.Driver, mysql.Driver, postgres.Driver)
	must(t, e)
	t.Cleanup(func() { d.Close() })
	ctx := d.Context(t.Context())
	execute := func(q string) { t.Helper(); _, e := d.Exec(ctx, q); must(t, e) }
	stamp := "TIMESTAMP"
	if d.Dialect() == db.Postgres {
		stamp = "TIMESTAMPTZ"
	} else if d.Dialect() == db.MySQL {
		stamp = "DATETIME(6)"
	}
	execute("CREATE TABLE items(id BIGINT PRIMARY KEY,tenant_id BIGINT NOT NULL,parent_id BIGINT NOT NULL,email VARCHAR(120) NOT NULL,held BOOLEAN NOT NULL,visible BOOLEAN NOT NULL)")
	t.Cleanup(func() { _, _ = d.Exec(d.Context(context.Background()), "DROP TABLE items") })
	execute("INSERT INTO items VALUES(1,7,10,'a',false,true),(2,7,10,'b',false,true),(3,8,10,'a',false,true),(4,7,11,'c',true,true),(5,7,10,'d',false,false)")
	execute("ALTER TABLE items ADD COLUMN deleted_at " + stamp + " NULL")
	execute("CREATE INDEX items_lifecycle ON items(tenant_id,deleted_at,id)")
	if d.Dialect() == db.MySQL {
		execute("ALTER TABLE items ADD COLUMN active_email VARCHAR(120) GENERATED ALWAYS AS (IF(deleted_at IS NULL,email,NULL)) STORED, ADD UNIQUE KEY live(tenant_id,active_email)")
	} else {
		execute("CREATE UNIQUE INDEX live ON items(tenant_id,email) WHERE deleted_at IS NULL")
	}
	return ctx, sd.Config[Item]{DB: laravel.Backend{}, Tenant: 7, Table: "items", Columns: []string{"id", "tenant_id", "parent_id", "email", "held", "visible", "deleted_at"}, Writable: []string{"email"}, HoldColumn: "held", Scopes: []sd.Scope{{Name: "visible", Column: "visible", Value: true}, {Name: "parent", Column: "parent_id", Value: 10, Removable: true}}, Scan: func(s sd.Scanner) (Item, error) {
		var v Item
		e := s.Scan(&v.ID, &v.TenantID, &v.ParentID, &v.Email, &v.Held, &v.Visible, &v.DeletedAt)
		return v, e
	}, UniqueViolation: laravel.UniqueViolation, Authorize: func(_ context.Context, r sd.Request) error {
		if r.Subject != "admin" || r.Tenant != 7 {
			return sd.ErrDenied
		}
		return nil
	}}
}
func repo(t testing.TB, c sd.Config[Item]) *sd.Repository[Item] {
	t.Helper()
	r, e := sd.NewRepository(c)
	must(t, e)
	return r
}
func TestSQLite(t *testing.T) { suite(t, "sqlite::memory:") }
func TestServices(t *testing.T) {
	for _, key := range []string{"POSTGRES_URL", "MYSQL_URL"} {
		t.Run(key, func(t *testing.T) {
			url := os.Getenv(key)
			if url == "" {
				if os.Getenv("REQUIRE_SQL") != "" {
					t.Fatal("missing " + key)
				}
				t.Skip("service not configured")
			}
			suite(t, url)
		})
	}
}
func suite(t *testing.T, url string) {
	ctx, c := setup(t, url)
	var events atomic.Int64
	c.Publish = func(_ context.Context, ev sd.Event) error { events.Add(1); return nil }
	r := repo(t, c)
	q := r.Query()
	count := func(q sd.Query[Item], wantN int64) { t.Helper(); n, e := q.Count(ctx); must(t, e); want(t, n, wantN) }
	count(q, 2)
	count(q.WithoutScope("parent"), 3)
	_, e := q.WithoutScope("visible").Get(ctx)
	want(t, e, sd.ErrDenied)
	group := q.AnyOf(sd.Equal{Column: "id", Value: 3}, sd.Equal{Column: "email", Value: "a"}, sd.Equal{Column: "id", Value: 5})
	count(group.WithTrashed(), 1)
	v, e := q.OrderBy("email", true).Page(ctx, 1, 0)
	must(t, e)
	want(t, v[0].ID, int64(2))
	v, e = q.After(ctx, 1, 1)
	must(t, e)
	want(t, v[0].ID, int64(2))
	m, e := group.SoftDelete(ctx, 3, 5)
	must(t, e)
	want(t, m.Status, sd.NoChange)
	abort := errors.New("rollback")
	e = db.Transaction(ctx, func(tx context.Context) error {
		_, e := r.SoftDelete(tx, 1)
		must(t, e)
		ok, e := q.OnlyTrashed().Exists(tx)
		must(t, e)
		want(t, ok, true)
		return abort
	})
	if !errors.Is(e, abort) {
		t.Fatal(e)
	}
	want(t, events.Load(), int64(0))
	count(q, 2)
	must(t, db.Transaction(ctx, func(tx context.Context) error {
		m, e := r.SoftDelete(tx, 1)
		must(t, e)
		want(t, m.Status, sd.Applied)
		want(t, events.Load(), int64(0))
		return nil
	}))
	want(t, events.Load(), int64(1))
	count(q, 1)
	count(q.WithTrashed(), 2)
	count(q.OnlyTrashed(), 1)
	row, e := q.OnlyTrashed().First(ctx)
	must(t, e)
	if row.DeletedAt == nil {
		t.Fatal("timestamp missing")
	}
	m, e = r.SoftDelete(ctx, 1)
	must(t, e)
	want(t, m.Status, sd.NoChange)
	_, e = q.Update(ctx, "email", "a", 2)
	must(t, e)
	_, e = r.Restore(ctx, 1)
	if !errors.Is(e, sd.ErrRestoreConflict) {
		t.Fatalf("conflict: %v", e)
	}
	_, e = q.Update(ctx, "email", "b", 2)
	must(t, e)
	_, e = r.Restore(ctx, 1)
	must(t, e)
	m, e = r.Restore(ctx, 1)
	must(t, e)
	want(t, m.Status, sd.NoChange)
	race := func(f func(context.Context, int64) (sd.MutationResult, error)) {
		var wg sync.WaitGroup
		var n atomic.Int64
		for range 8 {
			wg.Go(func() {
				res, e := f(ctx, 1)
				if e != nil {
					t.Error(e)
				}
				n.Add(res.Affected)
			})
		}
		wg.Wait()
		want(t, n.Load(), int64(1))
	}
	race(r.SoftDelete)
	race(r.Restore)
	m, e = q.SoftDelete(ctx, 1, 2, 3, 5)
	must(t, e)
	want(t, m.Affected, int64(2))
	_, e = r.ForceDelete(ctx, 1, sd.PurgePermit{})
	want(t, e, sd.ErrDenied)
	m, e = r.ForceDelete(ctx, 1, sd.PurgePermit{Subject: "admin"})
	must(t, e)
	want(t, m.Affected, int64(1))
	count(q.WithTrashed(), 1)
	_, e = q.First(ctx)
	want(t, e, sql.ErrNoRows)
}

type counter struct {
	laravel.Backend
	n int
}

func (c *counter) Resolve(ctx context.Context) (sd.Executor, sd.Dialect, error) {
	c.n++
	return c.Backend.Resolve(ctx)
}
func TestRelationsAndBounds(t *testing.T) {
	ctx, c := setup(t, "sqlite::memory:")
	b := &counter{}
	c.DB = b
	r := repo(t, c)
	q := r.Query().WithoutScope("parent")
	_, e := r.SoftDelete(ctx, 1)
	must(t, e)
	b.n = 0
	v, e := q.Related(ctx, "parent_id", []int64{10, 11})
	must(t, e)
	want(t, len(v), 2)
	want(t, b.n, 1)
	n, e := q.Where("parent_id", 10).Count(ctx)
	must(t, e)
	want(t, n, int64(1))
	_, e = q.SoftDelete(ctx)
	want(t, e, sd.ErrInvalid)
	_, e = q.Update(ctx, "tenant_id", 8, 1)
	want(t, e, sd.ErrInvalid)
	_, e = q.Where("id OR 1=1", 3).Get(ctx)
	want(t, e, sd.ErrInvalid)
	_, e = q.OnlyTrashed().SoftDelete(ctx, 1)
	want(t, e, sd.ErrUnsupported)
	_, e = q.OrderBy("id", true).After(ctx, 1, 5)
	want(t, e, sd.ErrInvalid)
	_, e = q.AnyOf().Get(ctx)
	want(t, e, sd.ErrInvalid)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, e = q.Get(cancelled)
	want(t, e, context.Canceled)
	c.Table = "bad table"
	_, e = sd.NewRepository(c)
	want(t, e, sd.ErrInvalid)
}
func TestRetention(t *testing.T) {
	ctx, c := setup(t, "sqlite::memory:")
	c.Scopes = c.Scopes[:1]
	now := time.Now().UTC()
	c.Clock = func() time.Time { return now.Add(-48 * time.Hour) }
	_, e := repo(t, c).Query().SoftDelete(ctx, 1, 2, 4)
	must(t, e)
	c.Clock = time.Now
	r := repo(t, c)
	var logs []string
	p := sd.Retention{Permit: sd.PurgePermit{Subject: "admin"}, Before: now.Add(-24 * time.Hour), Limit: 5, Batch: 1, Held: func(_ context.Context, tenant, id int64) (bool, error) { return id == 2, nil }, Audit: func(_ context.Context, a sd.Audit) error { logs = append(logs, a.Outcome); return nil }}
	report, e := r.Purge(ctx, p)
	must(t, e)
	want(t, report, sd.Report{Examined: 2, Eligible: 1, Held: 1})
	p.Execute = true
	report, e = r.Purge(ctx, p)
	must(t, e)
	want(t, report.Deleted, 1)
	want(t, fmt.Sprint(logs), "[preview held attempt deleted held]")
	m, e := r.ForceDelete(ctx, 4, p.Permit)
	must(t, e)
	want(t, m.Affected, int64(0))
	d := db.From(ctx)
	_, e = d.Exec(ctx, "CREATE TABLE refs(item_id BIGINT REFERENCES items(id))")
	must(t, e)
	_, e = d.Exec(ctx, "INSERT INTO refs VALUES(2)")
	must(t, e)
	_, e = r.ForceDelete(ctx, 2, p.Permit)
	if e == nil {
		t.Fatal("foreign key bypass")
	}
}
func BenchmarkRead(b *testing.B) {
	ctx, c := setup(b, "sqlite::memory:")
	q := repo(b, c).Query()
	b.Run("wrapper", func(b *testing.B) {
		for b.Loop() {
			_, e := q.Get(ctx)
			if e != nil {
				b.Fatal(e)
			}
		}
	})
	b.Run("model", func(b *testing.B) {
		for b.Loop() {
			_, e := model.Query[Item]().Where("tenant_id", "=", 7).Where("visible", "=", true).Where("parent_id", "=", 10).WhereNull("deleted_at").OrderBy("id").Get(ctx)
			if e != nil {
				b.Fatal(e)
			}
		}
	})
}

func TestHoldRaceAndPolicy(t *testing.T) {
	ctx, c := setup(t, "sqlite::memory:")
	old := time.Now().UTC().Add(-72 * time.Hour)
	c.Clock = func() time.Time { return old }
	_, e := repo(t, c).SoftDelete(ctx, 1)
	must(t, e)
	c.Clock = time.Now
	p := sd.Retention{Permit: sd.PurgePermit{Subject: "admin"}, Before: old.Add(time.Hour), Limit: 1, Batch: 1, Execute: true, Held: func(context.Context, int64, int64) (bool, error) { return false, nil }, Audit: func(_ context.Context, a sd.Audit) error {
		if a.Outcome == "attempt" {
			_, e := db.Exec(ctx, "UPDATE items SET held=true WHERE id=1")
			return e
		}
		return nil
	}}
	r := repo(t, c)
	out, e := r.Purge(ctx, p)
	must(t, e)
	want(t, out.Deleted, 0)
	p.Permit.Subject = "guest"
	_, e = r.Purge(ctx, p)
	if !errors.Is(e, sd.ErrDenied) {
		t.Fatal(e)
	}
	p.Batch = 0
	_, e = r.Purge(ctx, p)
	want(t, e, sd.ErrInvalid)
	_, e = r.Query().Update(ctx, "held", false, 1)
	want(t, e, sd.ErrInvalid)
}
func TestSQLAndPublishFailure(t *testing.T) {
	ctx, c := setup(t, "sqlite::memory:")
	pool := db.From(ctx).Pool()
	c.DB = sd.SQL{Pool: pool, Driver: sd.SQLite}
	c.Publish = func(context.Context, sd.Event) error { return errors.New("offline") }
	r := repo(t, c)
	res, e := r.SoftDelete(ctx, 1)
	if !errors.Is(e, sd.ErrEvent) || res.Status != sd.Applied {
		t.Fatal(res, e)
	}
	row, e := r.Query().OnlyTrashed().First(ctx)
	must(t, e)
	want(t, row.ID, int64(1))
	tx, e := pool.BeginTx(ctx, nil)
	must(t, e)
	defer tx.Rollback()
	c.DB = &sd.SQL{Tx: tx, Driver: sd.SQLite}
	_, e = sd.NewRepository(c)
	want(t, e, sd.ErrUnsupported)
	c.Publish = nil
	_, e = repo(t, c).Restore(ctx, 1)
	must(t, e)
	must(t, tx.Rollback())
	ok, e := r.Query().OnlyTrashed().Exists(ctx)
	must(t, e)
	want(t, ok, true)
}
func TestNativeBypassAndExplain(t *testing.T) {
	ctx, c := setup(t, "sqlite::memory:")
	r := repo(t, c)
	_, e := r.SoftDelete(ctx, 1)
	must(t, e)
	native, e := model.Query[Item]().Where("id", "=", 1).First(ctx)
	must(t, e)
	if native.DeletedAt == nil {
		t.Fatal("expected native bypass")
	}
	d := db.From(ctx)
	_, e = d.Exec(ctx, "WITH RECURSIVE n(i) AS (SELECT 100 UNION ALL SELECT i+1 FROM n WHERE i<10100) INSERT INTO items(id,tenant_id,parent_id,email,held,visible) SELECT i,i%100,10,'item'||i,false,true FROM n")
	must(t, e)
	_, e = d.Exec(ctx, "ANALYZE")
	must(t, e)
	rows, e := d.QueryContext(ctx, "EXPLAIN QUERY PLAN SELECT id FROM items WHERE tenant_id=? AND deleted_at IS NULL AND id>? ORDER BY id LIMIT 20", 7, 0)
	must(t, e)
	defer rows.Close()
	if !rows.Next() {
		t.Fatal(rows.Err())
	}
	var a, b, x int
	var plan string
	must(t, rows.Scan(&a, &b, &x, &plan))
	t.Log(plan)
}
func FuzzIdentifier(f *testing.F) {
	f.Add("users")
	f.Add("users WHERE 1=1")
	f.Add("a\x00b")
	f.Fuzz(func(t *testing.T, name string) {
		_, err := sd.NewRepository(sd.Config[int]{Table: name, DB: sd.SQL{}, Tenant: 1, Columns: []string{"id", "tenant_id", "deleted_at"}, Scan: func(sd.Scanner) (int, error) { return 0, nil }})
		if err != nil {
			return
		}
		if len(name) < 1 || len(name) > 63 {
			t.Fatal("bad length")
		}
		for i, r := range name {
			if !(r == '_' || r >= 'a' && r <= 'z' || i > 0 && r >= '0' && r <= '9') {
				t.Fatal("bad identifier")
			}
		}
	})
}

func TestScopedKeyResolution(t *testing.T) {
	ctx, c := setup(t, "sqlite::memory:")
	r := repo(t, c)
	q := r.Query()
	_, err := r.SoftDelete(ctx, 1)
	must(t, err)
	for _, id := range []int64{1, 3, 4, 5, 99} {
		if _, err := q.Find(ctx, id); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("id %d: %v", id, err)
		}
	}
	row, err := q.OnlyTrashed().Find(ctx, 1)
	must(t, err)
	want(t, row.ID, int64(1))
	rows, err := q.WithTrashed().FindMany(ctx, 2, 2, 3, 1, 4, 5)
	must(t, err)
	want(t, len(rows), 2)
	want(t, rows[0].ID, int64(1))
	want(t, rows[1].ID, int64(2))
	for _, ids := range [][]int64{nil, {0}, {-1, 2}, make([]int64, sd.MaxBatch+1)} {
		if _, err := q.FindMany(ctx, ids...); !errors.Is(err, sd.ErrInvalid) {
			t.Fatal(err)
		}
	}
}
