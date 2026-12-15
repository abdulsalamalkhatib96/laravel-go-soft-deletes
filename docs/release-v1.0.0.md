# v1.0.0 · Scoped SQL soft deletion

The v1 contract covers explicit tenant-scoped queries, Find and FindMany, bounded mutations, conflict-aware restore and audited retention on SQLite, MySQL and PostgreSQL. Use the application principal for tenant selection. Raw SQL and ORM calls bypass the repository. No schema is changed automatically.

Install with `go get github.com/abdulsalamalkhatib96/laravel-go-soft-deletes@v1.0.0` using a patched Go 1.27.5 or newer compatible toolchain. If upgrading from a pseudo-version, review go.mod and rerun the application tests. The stable contract covers the documented core. The Laravel Go v0.3.0 integration remains experimental while upstream is pre-1.0. This is not an independent security certification.

MIT applies to repository code. Third-party dependencies retain their own licenses.
