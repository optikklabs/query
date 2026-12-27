# query

HTTP API (`/api/v1`) for Optikk. Reads ClickHouse and MySQL and runs alerting/billing workers.

## Run

```bash
(cd ../ingest && docker compose up -d)
for f in db/*.sql; do mysql < "$f"; done
make run   # API :19090 · metrics :19091
```

Config: `config.yml` (env overrides with `OPTIKK_`). MySQL schema in [`db/`](db) is idempotent and applied manually.

## Commands

- `make build` · `make run` · `make test` · `make vet` · `make lint`
