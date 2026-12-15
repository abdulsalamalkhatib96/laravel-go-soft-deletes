# Troubleshooting

| Symptom | Check |
| --- | --- |
| Missing active row | Verify authenticated tenant and mandatory scopes. Check OnlyTrashed under authorized access. |
| Restore conflict | Resolve the active key collision explicitly. Use errors.Is(err, sd.ErrRestoreConflict) with a configured classifier. |
| DB context panic | Pass a Laravel application or d.Context(ctx), including the callback context inside transactions. |
| SQLite transaction hangs | Avoid querying the outer single-connection pool from inside a transaction. |
| Invalid input | Verify positive IDs, lowercase metadata, supported scalar types, batch bounds and projection order. |
| Unexpected purge result | Inspect the exclusive UTC cutoff, hold flag, additional policy, foreign keys and affected count. |
| Missing notification | Check rollback, publisher errors and outer commit result. Reconcile the outbox before retrying. |
| Native loads include deleted records | Route those paths through a scoped repository. Native loading bypasses repository filters. |
