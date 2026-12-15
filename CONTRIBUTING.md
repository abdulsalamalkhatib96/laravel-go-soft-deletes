# Contributing

Use Go 1.27.5+. Keep the root package independent from Laravel imports. Every new terminal must prove tenant and lifecycle isolation. Test invalid identifiers, grouped OR predicates and transaction rollback.

```sh
test -z "$(gofmt -l .)"
go mod tidy -diff
go vet ./...
go test ./...
go test -race ./...
go test -coverpkg=.,./laravel -coverprofile=coverage.out .
go test -fuzz=FuzzIdentifier -fuzztime=10s .
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
go run ./cmd/scopecheck ./examples/basic
```

The Laravel example deliberately demonstrates a native bypass. Keep it outside guarded lint paths. To run service tests set POSTGRES_URL and MYSQL_URL to dedicated empty disposable databases using Laravel URL syntax. Run `REQUIRE_SQL=1 go test -race -count=1 -v -run '^TestServices$' .`. Fixtures create and drop items. Never use a live database.

Before tagging, require passing CI, clean-consumer verification, release notes, review of public contracts and explicit maintainer approval.
