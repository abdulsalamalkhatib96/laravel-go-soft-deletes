package main

import (
	"context"
	"database/sql"
	"fmt"
	sd "github.com/abdulsalamalkhatib96/laravel-go-soft-deletes"
	_ "modernc.org/sqlite"
	"time"
)

type Note struct {
	ID, Tenant int64
	DeletedAt  *time.Time
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	ctx := context.Background()
	pool, e := sql.Open("sqlite", ":memory:")
	check(e)
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	_, e = pool.ExecContext(ctx, "CREATE TABLE notes(id INTEGER PRIMARY KEY, tenant_id INTEGER, deleted_at TIMESTAMP); INSERT INTO notes VALUES (1,7,NULL)")
	check(e)
	repo, e := sd.NewRepository(sd.Config[Note]{DB: sd.SQL{Pool: pool, Driver: sd.SQLite}, Tenant: 7, Table: "notes", Columns: []string{"id", "tenant_id", "deleted_at"}, Scan: func(s sd.Scanner) (Note, error) { var n Note; e := s.Scan(&n.ID, &n.Tenant, &n.DeletedAt); return n, e }})
	check(e)
	result, e := repo.SoftDelete(ctx, 1)
	check(e)
	n, e := repo.Query().OnlyTrashed().First(ctx)
	check(e)
	fmt.Println("deleted", result.Affected, "id", n.ID)
	_, e = repo.Restore(ctx, 1)
	check(e)
}
