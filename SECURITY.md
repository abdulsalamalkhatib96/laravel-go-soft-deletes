# Security policy

Report suspected vulnerabilities privately through GitHub private vulnerability reporting when available, or contact the maintainer privately. Include the commit, dialect, sanitized schema, execution path and expected policy. Do not post credentials or real tenant records.

## Trust model

- Build a repository from trusted metadata and verified tenant identity. Authorize normal reads, writes, restore and trash visibility in the application. Use database grants and row-level security where available.
- Never trust PurgePermit.Subject without verification. Deny unknown actions. Keep hold flags protected from ordinary writes. Physical deletion can trigger foreign-key cascades outside this package.
- Guard native queries separately. Review route bindings, background jobs, eager loading and relations. The optional AST check can miss wrappers and indirect calls.
- Do not expose raw driver errors, audit output or unique constraint details to clients. Preserve backups and test disaster recovery. Soft deletion neither erases personal information nor guarantees retention.
- Use Go 1.27.5 or a later patched version. No stable release or independent security audit has been issued.
