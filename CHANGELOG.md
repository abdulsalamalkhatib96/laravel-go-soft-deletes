# Changelog

## v1.0.0

The v1 contract covers explicit tenant-scoped queries, Find and FindMany, bounded mutations, conflict-aware restore and audited retention on SQLite, MySQL and PostgreSQL. Use the application principal for tenant selection. Raw SQL and ORM calls bypass the repository. No schema is changed automatically.

- Add tenant-scoped SQL repository, immutable predicates, typed projections and bounded bulk transitions.
- Add experimental Laravel Go v0.3.0 transaction and event integration.
- Add relation batching, audited retention, SQLite operator command and optional AST check.
- Add dialect integration and migration fixtures. Require Go 1.27.5 for fixes to GO-2026-7038 and GO-2026-7052.
