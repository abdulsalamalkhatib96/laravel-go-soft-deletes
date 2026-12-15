# Architecture

Repository construction copies the column, scope and writable lists. Each query is a value. Branches copy changed collections and every terminal builds fresh driver SQL. Dependencies supplied by the caller must be concurrency-safe. Each statement uses validated quoted identifiers and driver-bound scalar values. PostgreSQL uses numbered placeholders. SQLite and MySQL use question marks.

The filter compiler combines tenant equality, all retained scopes, lifecycle state, parenthesized disjunctions and optional ID/cursor/cutoff bounds with AND. For example:

```go
q := repo.Query().AnyOf(
    sd.Equal{Column: "email", Value: email},
    sd.Equal{Column: "id", Value: id},
)
```

SQL shape: tenant_id = ? AND deleted_at IS NULL AND (email = ? OR id = ?). No caller-provided SQL or builder replacement. Every participating table needs a non-null positive integer key unique within the tenant. Enforce this in the schema. Configuration validates names only.

## Writes and delivery

A delete sets a UTC timestamp with microsecond precision. Restore clears it. Neither transition reads before writing. The database determines concurrent write order. Add a Where equality on an application version when stale writes must fail. This library does not increment versions. Zero affected rows intentionally combine missing, unauthorized by scope, stale and already transitioned records. Ordinary Update counts may mean matched or changed rows depending on driver flags.

SoftDeleted, Restored and ForceDeleted notifications run only for affected statements. Multi-ID operations emit one event with ID zero and an affected count. An immediate publisher failure wraps ErrEvent. With Laravel transactions the outer commit can return db.AfterCommitError. Never retry a mutation merely because notification delivery failed. For durable delivery insert an outbox row inside the same transaction using the mutation result. Never use a post-commit callback as the only durable record.

Use db.Transaction and pass its callback context to all Laravel operations. In standalone SQL mode pass the transaction as SQL.Tx and supply Schedule for publishers. The scheduler must enqueue until successful commit and discard on rollback. Pool mode assumes autocommit. The caller closes pools and commits or rolls back transactions. No package goroutines, implicit network connections or retained request contexts.

## Relationships

Fetch parents with a scoped repository, deduplicate their IDs, then call children.Query().Related(ctx, "parent_id", ids) once per nonempty batch. Group by parent_id in memory. Reverse the direction using the parent key for belongs-to. Filter each side explicitly. Count a single relation with Where("parent_id", id).Count(ctx). Use a consistent snapshot where concurrent changes matter. Native joins and automatic eager loading are outside this API. Keep foreign keys enabled and reason about physical cascades before granting purge authority.

## Measurements

Local Linux amd64, Go 1.27.5, in-memory SQLite, five fixture rows, two selected. One 300 ms sample measured 42.2 µs/op and 101 allocations for the wrapper versus 84.0 µs/op and 70 allocations for a fresh native builder. Different mapping work and small samples limit comparison. Reproduce using `go test -bench=BenchmarkRead -benchmem -count=5 .`. The SQLite EXPLAIN test with 10,006 rows reported a covering search on items_lifecycle for the ID cursor. Recheck plans on production-shaped data.
