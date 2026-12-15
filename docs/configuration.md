# Configuration and retention

Use a trusted tenant ID from the authenticated application. Never let a request supply repository metadata. IDs must be positive int64 values. Key, TenantColumn and DeletedColumn default to id, tenant_id and deleted_at. Identifiers must match [a-z_][a-z0-9_]{0,62}. Include all policy columns in Columns. The key, tenant, deletion timestamp, hold and scope columns cannot be writable.

Supply Scan, DB, Table, Columns and Tenant. Clock defaults to time.Now. Set UniqueViolation to laravel.UniqueViolation for pgx, modernc SQLite and go-sql-driver/mysql to map restore collisions to ErrRestoreConflict. Without a classifier the original driver error propagates. Scope values support string, int, int64, bool, float64 and time.Time. Use Removable only for display preferences. Keep sensitive fields out of projections.

PurgePermit carries a subject claim. Authorize must independently authenticate it against context and check action, tenant and ID. ReviewRetention uses ID zero for a tenant-wide review. ForceDeleted checks each candidate independently. Missing authorization fails closed. HoldColumn must name a non-null boolean for retention. The SQL hold check excludes held records from the report. Held counts additional policy vetoes. External holds require independent synchronization or a database flag updated atomically. Do not reuse primary keys.

## Operator command

The sample runner accepts the SQLite items table with id, tenant_id, deleted_at and held. Use a controlled service account with a protected environment and a trusted absolute file path. The operator has direct database access. Environment variables are deployment configuration and cannot authenticate a remote user.

```sh
RETENTION_FILE=/srv/data/items.sqlite RETENTION_SUBJECT=operator RETENTION_TENANT=7 \
go run ./cmd/purge -tenant 7 -before 2025-01-01T00:00:00Z -limit 100 -batch 25
```

Review JSON lines. Execution additionally requires RETENTION_EXECUTE=yes and -execute. The cutoff is exclusive and in the past. Limit ranges from 1 to 10000. Batch ranges from 1 to 256. Execution rechecks cutoff, tenant, state and hold at deletion. Audit attempt precedes deletion. Errors stop processing. Earlier autocommitted rows remain deleted. Inside an outer transaction audit outcomes are provisional until commit. Persist audit records in a protected sink and reconcile interrupted attempts. Adapt the library policy for other schemas.

## Upgrade

Start with a schema migration and verify existing rows remain active. Populate tenant ownership and hold flags before enabling writes. Replace all guarded access paths, including route lookups. Compare counts, rehearse restore conflicts and run dry runs before enabling retention. Pin each upgrade, review the changelog and repeat service tests. Roll back application changes only with an equivalent active-row filter. Older unscoped code can expose deleted records.
