# optikk query

The DB/query/API layer of the Optikk observability backend. Serves the HTTP
`/api/v1` API (chi), reading ClickHouse (spans/logs/metrics) and MySQL
(users/teams/alerting), plus background workers (`alerting/evaluator`, `billing`).
Owns the **MySQL** schema.

## Layout

```text
query/
├── cmd/query/             # Entrypoint: config, logger, signals, app.New(cfg).Start(ctx)
├── internal/
│   ├── app/               # Wiring, manifest (manifest.go), router, lifecycle, contract_test.go
│   ├── config/            # YAML/env config structs
│   ├── modules/           # API surfaces & workers (1-level domains or <area>/<module>)
│   ├── infra/             # External clients & middleware (database, cursor, email, llmproviders, metrics, middleware, secretbox, token)
│   └── shared/            # Pure cross-module helpers (chargs, contracts, errorcode, errorgroups, filterutil, httputil, infraconsts, metrics, nullable, spanfilter, spanstats, sqljson, timebucket, topology)
├── db/                    # MySQL DDL (numbered SQL, see db/README.md)
└── contract.json          # Snapshot of routes and ValidAttrOps guarded by TestContractSnapshot
```

## Schema

The MySQL DDL lives in [`db`](db) as numbered `.sql` files and is
**applied by hand** — the service does not migrate on boot. Apply it (in lexical
order) at least once before starting `query` against a fresh database, or it will
fail against missing tables. The DDL is idempotent, so re-applying is safe:

```bash
for f in db/*.sql; do mysql < "$f"; done
```

The ClickHouse tables this service reads are owned by `ingest`; apply that
repo's `db` DDL as described in [`../ingest/README.md`](../ingest/README.md).

## Local Development

Infra (ClickHouse + MariaDB + Kafka) is provided by the `ingest` repo's compose
stack, which binds the same host ports:

```bash
(cd ../ingest && docker compose up -d)   # ClickHouse + MariaDB + Kafka
make run                                 # API/health :19090, metrics :19091
```

Configuration is read from `config.yml` (env overrides via the `OPTIKK_` prefix).
`make run` supplies local-only values for `OPTIKK_AUTH_JWT_SECRET` and
`OPTIKK_LLM_KEY_ENCRYPTION_KEY` (base64 of 32 bytes, encrypts stored LLM
provider keys) when the environment does not set them; production must always
provide its own.

## Commands

- `make build` — compile binary to `bin/query`
- `make run` — run `./cmd/query` with dev secrets
- `make fmt` — format with `golangci-lint fmt`
- `make vet` — `go vet ./...`
- `make lint` — `golangci-lint run ./...`
- `make test` — `go test -race ./...`
- `make vulncheck` — run `govulncheck ./...`

## Related Repos

- Ingestion: [`../ingest/README.md`](../ingest/README.md)
- Frontend: [`../web/README.md`](../web/README.md)
