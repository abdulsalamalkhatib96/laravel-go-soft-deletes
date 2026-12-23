# ![Laravel Go Soft Deletes • Tenant-scoped SQL records](https://raw.githubusercontent.com/abdulsalamalkhatib96/abdulsalamalkhatib96/main/banners/soft-deletes.png)

[![Tagged v1.0.0](https://img.shields.io/badge/tag-v1.0.0-096879?style=flat-square)](https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/tree/v1.0.0)
[![CI on main](https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/actions/workflows/ci.yml)
[![License MIT](https://img.shields.io/badge/license-MIT-14324c?style=flat-square)](LICENSE)

[Example](#read-and-change-rows) · [All 14 packages](https://github.com/abdulsalamalkhatib96/abdulsalamalkhatib96/blob/main/PACKAGES.md) · [Releases](https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/releases) · [Issues](https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/issues)

| Tagged version | Go module | Laravel Go target | Status |
| --- | --- | --- | --- |
| [v1.0.0](https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/tree/v1.0.0) | 1.27.5+ | v0.3.0 | Stable core · experimental adapter |

Typed, tenant-scoped soft deletion for SQL applications. The core uses database/sql. The experimental [Laravel Go adapter](laravel/backend.go) resolves the current transaction from context at each call.

**v1.0.0 core.** Go 1.27.5+, go.laravel.com v0.3.0. [CI](https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes/actions/workflows/ci.yml) · [Coverage boundaries](COMPATIBILITY.md) · [Security](SECURITY.md)

## Try it

```sh
git clone https://github.com/abdulsalamalkhatib96/laravel-go-soft-deletes.git
cd laravel-go-soft-deletes
go run ./examples/basic
go run ./examples/laravel
go test ./...
```

Both examples create disposable SQLite databases. For a consumer, use `go get github.com/abdulsalamalkhatib96/laravel-go-soft-deletes@v1.0.0`. See LICENSE for MIT terms.

## Read and change rows

Construct a repository per trusted tenant using [the complete Laravel example](examples/laravel/main.go) or [the standalone example](examples/basic/main.go). Supply approved column names and a scanner in the same order. With a configured users repository:

```go
active := repo.Query()
users, err := active.Page(ctx, 25, 0)
if err != nil { return err }
for _, user := range users {
    if _, err := repo.SoftDelete(ctx, user.ID); err != nil { return err }
}
return nil
```

For a single bounded statement use `repo.Query().SoftDelete(ctx, ids...)`. Default reads require deleted_at IS NULL. WithTrashed includes both states. OnlyTrashed requires a deletion timestamp. Every mode retains tenant and mandatory scopes.

| Operation | Contract |
| --- | --- |
| Where, AnyOf, WithoutScope | AND equality groups, grouped OR, removable named scopes only |
| Get, First, Select | Typed collection, first row or sql.ErrNoRows, explicit projection with scanner |
| Exists, Count, Page, After | Same filters, deterministic key tie-breaker, offset page or ascending ID cursor |
| Related | One scoped query for up to 256 positive foreign or primary keys |
| Update | One writable column, explicit IDs, current query mode |
| SoftDelete, Restore | Conditional updates for 1–256 IDs. Restore explicitly targets trashed rows |
| ForceDelete | One trashed ID, injected authorization, optional protected hold flag |
| Purge | Per-tenant retention preview by default, audited execution with explicit policy |

A repeated transition or invisible ID yields NoChange. Driver failures return errors. Check errors before interpreting counts. A post-commit error may accompany an applied change. Read [transaction semantics](docs/architecture.md) before retrying.

**Boundary:** direct ORM access, raw SQL, eager loads and route binding bypass this library. It does not implement transparent global scopes, tenant authentication, data erasure or cascading deletes.

## Operations

- [Configuration, retention and upgrades](docs/configuration.md)
- [Schema and uniqueness](schema/README.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Verification and contributions](CONTRIBUTING.md)
- [Changelog](CHANGELOG.md)

### Route lookups and batch loading

Use `repo.Query().Find(ctx, id)` in a route resolver. Map `sql.ErrNoRows` to 404, including hidden and cross-tenant IDs. Use `repo.Query().FindMany(ctx, ids...)` for a bounded single-query preload of known primary keys, and `Related` for foreign keys. Supply a tenant from the authenticated principal. Neither method installs a global ORM hook.
