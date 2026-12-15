// Command purge is a single-tenant SQLite retention runner for the documented items schema.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	sd "github.com/abdulsalamalkhatib96/laravel-go-soft-deletes"
	"github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/laravel"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func run() error {
	tenant := flag.Int64("tenant", 0, "positive tenant ID")
	cutoff := flag.String("before", "", "exclusive RFC3339 timestamp")
	limit := flag.Int("limit", 100, "maximum examined")
	batch := flag.Int("batch", 25, "rows per read")
	execute := flag.Bool("execute", false, "physically delete eligible rows")
	flag.Parse()
	before, e := time.Parse(time.RFC3339, *cutoff)
	if e != nil {
		return e
	}
	subject := os.Getenv("RETENTION_SUBJECT")
	allowed, e := strconv.ParseInt(os.Getenv("RETENTION_TENANT"), 10, 64)
	if e != nil || allowed != *tenant || allowed <= 0 || subject == "" || (*execute && os.Getenv("RETENTION_EXECUTE") != "yes") {
		return sd.ErrDenied
	}
	path := os.Getenv("RETENTION_FILE")
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "?#") {
		return sd.ErrInvalid
	}
	info, e := os.Stat(path)
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return sd.ErrInvalid
	}
	d, e := db.Open(db.Config{URL: "sqlite:" + path}, sqlite.Driver)
	if e != nil {
		return e
	}
	defer d.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx = d.Context(ctx)
	type item struct {
		ID, Tenant int64
		Deleted    *time.Time
		Held       bool
	}
	r, e := sd.NewRepository(sd.Config[item]{Table: "items", DB: laravel.Backend{}, Tenant: *tenant, HoldColumn: "held", Columns: []string{"id", "tenant_id", "deleted_at", "held"}, Scan: func(s sd.Scanner) (item, error) {
		var i item
		e := s.Scan(&i.ID, &i.Tenant, &i.Deleted, &i.Held)
		return i, e
	}, Authorize: func(_ context.Context, req sd.Request) error {
		if req.Tenant == allowed && req.Subject == subject && (req.Action == sd.ReviewRetention || req.Action == sd.ForceDeleted && *execute) {
			return nil
		}
		return sd.ErrDenied
	}})
	if e != nil {
		return e
	}
	enc := json.NewEncoder(os.Stdout)
	report, e := r.Purge(ctx, sd.Retention{Permit: sd.PurgePermit{Subject: subject}, Limit: *limit, Batch: *batch, Before: before, Execute: *execute, Held: func(ctx context.Context, tenant, id int64) (bool, error) {
		return r.Query().OnlyTrashed().Where("id", id).Where("held", true).Exists(ctx)
	}, Audit: func(_ context.Context, a sd.Audit) error { return enc.Encode(a) }})
	if e != nil {
		return e
	}
	return enc.Encode(report)
}
