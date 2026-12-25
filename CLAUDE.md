# Event Management System

Backend and hosting for Girls Who Code at Hunter College. The frontend is in another repo.

## Layout

- `database/`: MySQL schema, seed, SQL queries and a Go client. Its own Go module. Start with `database/README.md`.
- `api/`: the HTTP API, a Go server. Its own Go module, which uses `database/` through a `replace`. The endpoint docs are here too: start with `api/README.md`.
- `hosting/aws/`: AWS CDK for the websites. Its own Go module.
- `infrastructure/legacy/`: the old backend, being replaced. Don't change it or add CI for it.
- `.github/workflows/backend-ci.yml`: CI. Its `backend-ci` job is the one required check, so list every new job in its `needs`.

## Tests

```sh
# database: start a throwaway MySQL first (database/README.md, "Running the tests")
cd database && EMS_TEST_MYSQL_DSN='root:root@tcp(127.0.0.1:3307)/' go test -race -count=1 ./...

# api: the same MySQL
cd api && EMS_TEST_MYSQL_DSN='root:root@tcp(127.0.0.1:3307)/' go test -race -count=1 ./...

# hosting
cd hosting/aws && go test ./...

# docs: links, anchors, and schema.dbml against the schema
python3 -m unittest discover .github/scripts && python3 .github/scripts/check_docs.py
```

Without `EMS_TEST_MYSQL_DSN` the integration tests skip, so a pass proves little. Every Go module must also pass `gofmt -l .` and `go vet ./...`.

## Rules

- Every branch that changes code, SQL or schema adds or updates tests and CI for what it changed, in the same PR.
- A new query needs an integration test. A schema change also updates the seed and `database/docs/schema.dbml`.
- A new API endpoint needs tests that send real HTTP requests, covering success, bad input, not signed in and not allowed.
- Work out expected test values from the docs and the seed, never from what the code returned. Don't skip or loosen a test to make it pass.
- Branch from `staging` and open PRs into `staging`. A stacked PR is the exception: branch from the branch it builds on, and open the PR into that branch, so it shows only its own changes. CI runs on every PR, whatever its base.
- Never deploy or merge without being asked.
