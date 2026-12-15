package main

import (
	"context"
	"fmt"
	sd "github.com/abdulsalamalkhatib96/laravel-go-soft-deletes"
	"github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/laravel"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/model"
	"time"
)

type User struct {
	ID, TenantID int64
	DeletedAt    *time.Time
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func main() {
	d, e := db.Open(db.Config{URL: "sqlite::memory:"}, sqlite.Driver)
	check(e)
	defer d.Close()
	ctx := d.Context(context.Background())
	_, e = d.Exec(ctx, "CREATE TABLE users(id INTEGER PRIMARY KEY,tenant_id INTEGER NOT NULL,deleted_at TIMESTAMP)")
	check(e)
	_, e = d.Exec(ctx, "INSERT INTO users VALUES(1,7,NULL)")
	check(e)
	repo, e := sd.NewRepository(sd.Config[User]{DB: laravel.Backend{}, Table: "users", Tenant: 7, Columns: []string{"id", "tenant_id", "deleted_at"}, Scan: func(s sd.Scanner) (User, error) {
		var u User
		e := s.Scan(&u.ID, &u.TenantID, &u.DeletedAt)
		return u, e
	}, UniqueViolation: laravel.UniqueViolation})
	check(e)
	check(db.Transaction(ctx, func(tx context.Context) error { _, e := repo.SoftDelete(tx, 1); return e }))
	visible, e := repo.Query().Count(ctx)
	check(e)
	native, e := model.Query[User]().Get(ctx)
	check(e)
	if visible != 0 || len(native) != 1 || native[0].DeletedAt == nil {
		panic("unexpected lifecycle")
	}
	fmt.Println("active", visible, "native", len(native))
}
