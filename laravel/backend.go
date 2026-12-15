// Package laravel connects the repository to the Laravel Go request transaction.
package laravel

import (
	"context"
	"errors"
	sd "github.com/abdulsalamalkhatib96/laravel-go-soft-deletes"
	"github.com/go-sql-driver/mysql"
	"go.laravel.com/db"
)

type Backend struct{}

func (Backend) Resolve(ctx context.Context) (sd.Executor, sd.Dialect, error) {
	conn := db.From(ctx)
	switch conn.Dialect() {
	case db.Postgres:
		return conn, sd.Postgres, nil
	case db.MySQL:
		return conn, sd.MySQL, nil
	case db.SQLite:
		return conn, sd.SQLite, nil
	}
	return nil, "", sd.ErrUnsupported
}
func (Backend) AfterCommit(ctx context.Context, f func(context.Context) error) error {
	return db.AfterCommit(ctx, f)
}

// UniqueViolation recognizes pgx, modernc SQLite and go-sql-driver/mysql errors.
func UniqueViolation(err error) bool {
	var pg interface{ SQLState() string }
	var lite interface{ Code() int }
	var my *mysql.MySQLError
	return errors.As(err, &pg) && pg.SQLState() == "23505" || errors.As(err, &lite) && (lite.Code() == 2067 || lite.Code() == 1555) || errors.As(err, &my) && my.Number == 1062
}
