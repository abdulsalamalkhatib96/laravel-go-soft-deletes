# Explicit migrations

Apply the relevant SQL using the application's migration process. The examples assume items already has id, tenant_id and a non-null email. Resolve active duplicates before indexing. Replace existing unconditional uniqueness only after planning concurrent writes. Test migrations on a copy first.

PostgreSQL:

```sql
ALTER TABLE items ADD COLUMN deleted_at TIMESTAMPTZ(6) NULL;
CREATE UNIQUE INDEX live ON items(tenant_id,email) WHERE deleted_at IS NULL;
```

SQLite with partial index support:

```sql
ALTER TABLE items ADD COLUMN deleted_at TIMESTAMP NULL;
CREATE UNIQUE INDEX live ON items(tenant_id,email) WHERE deleted_at IS NULL;
```

MySQL 8.4 with email VARCHAR(120):

```sql
ALTER TABLE items ADD COLUMN deleted_at DATETIME(6) NULL,
 ADD COLUMN active_email VARCHAR(120)
 GENERATED ALWAYS AS (IF(deleted_at IS NULL,email,NULL)) STORED,
 ADD UNIQUE KEY live(tenant_id,active_email);
```

Shared index and optional retention flag:

```sql
CREATE INDEX items_lifecycle ON items(tenant_id,deleted_at,id);
ALTER TABLE items ADD COLUMN held BOOLEAN NOT NULL DEFAULT FALSE;
```

Match collation, character set and key length to the original column. Nullable emails and multiple NULLs can defeat intended uniqueness. A unique key on email and deleted_at generally allows duplicate active values. Database uniqueness arbitrates racing restores. Resolve conflicts explicitly without overwriting active data. Standardize UTC, MySQL parseTime and consistent SQLite text encoding for timestamps. PostgreSQL can additionally use a partial active index on (tenant_id,id). Compare EXPLAIN plans and write costs. Preserve historical timestamps on rollback.
