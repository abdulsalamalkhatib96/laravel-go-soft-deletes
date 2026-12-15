# Compatibility and phase-zero findings

Target Go 1.27.0+, module go.laravel.com v0.3.0 (MIT), [source at dd3169b](https://github.com/laravel/go-framework/tree/dd3169b0f6b76af4b5de96b4a7ca2f7c3ba928a8).
The repository was empty at inspection. The adapter is experimental. No compatibility claim for other framework tags.

Before implementation a standalone application opened Laravel SQLite, created users and ran model.Query[User]().WhereNull("deleted_at").Get(ctx). The checked-in Laravel example additionally demonstrates native access to deleted rows and nullable timestamp mapping.

| Path | Coverage |
| --- | --- |
| Repository Get, First, Select, Exists, Count, Page, After | Tenant, scopes, lifecycle and grouped caller restrictions |
| Update, SoftDelete, Restore | Explicit bounded IDs, same predicates, lifecycle transitions enforce source state |
| ForceDelete and retention | Trashed only, positive ID, authorizer, optional hold flag (required by retention) |
| Related, relation count via Where + Count | Explicit child or parent repository, one query per batch, independent mode |
| Native model.Query, With, WithQuery, bindings, raw DB and native updates/deletes | Bypass |
| Aliases, joins, pivots, polymorphic loads, cascading restore, automatic scopes | Unsupported |

Source inspection at the pin:

- model/query.go uses immutable clause builders. Scope and WhereGroup take callbacks. Select returns a DB query. Count, First, Update and Delete are native terminals. No universal policy interception point was identified. Table, keys and scan order are explicit here.
- model/load.go implements native With and WithQuery. They do not enforce our repository policy. No model callbacks are injected.
- db/context.go resolves the current connection through From. db/db.go exposes QueryContext and ExecContext using driver SQL. db/tx.go provides Transaction and AfterCommit. The adapter uses these directly to preserve grouped predicates and transaction identity. No service registration or pool ownership is needed.
- Use a Laravel DB/application context. From panics on a bare context. Avoid AsCommitted in commit-order tests. Reads on replicas may be stale. Use the primary for retention and consistency-sensitive operations.

Only successful service jobs count as dialect validation. A SQLite pass does not validate MySQL or PostgreSQL. No automatic schema changes or guarantee for native paths.
