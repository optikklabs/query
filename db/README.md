# MySQL schema

Hand-applied, numbered DDL. Every statement is `IF NOT EXISTS` / additive, so
the whole set is safe to re-apply:

```sh
for f in db/*.sql; do mysql < "$f"; done
```

The ClickHouse tables this service reads are owned by the `ingest` repository;
apply `ingest/db/*.sql` as described in `ingest/db/README.md`.

## Files

| File | Objects |
|---|---|
| `00_database.sql` | `optikk` database |
| `01_tenant.sql` | `tenant` — tenants and API key hashes (shared contract with `ingest`) |
| `02_users.sql` | `users` — accounts and credentials |
| `03_notification_channels.sql` | `notification_channels` |
| `04_notification_templates.sql` | `notification_templates` |
| `05_notification_policies.sql` | `notification_policies` |
| `06_monitors.sql` | `monitors` |
| `07_monitor_state.sql` | `monitor_state` |
| `08_monitor_events.sql` | `monitor_events` |
| `09_refresh_tokens.sql` | `refresh_tokens` |
| `10_dashboard_pages.sql` | `dashboard_pages` |
| `11_dashboards.sql` | `dashboards` |
| `12_device_codes.sql` | `device_codes` |
| `13_email_verifications.sql` | `email_verifications` |
| `14_llm_prompts.sql` | `llm_prompts`, `llm_prompt_versions` |
| `15_llm_datasets.sql` | `llm_datasets`, `llm_dataset_items`, `llm_experiment_runs`, `llm_experiment_run_items` |
| `16_llm_evaluators.sql` | `llm_evaluators` |
| `17_llm_provider_keys.sql` | `llm_provider_keys` |
| `18_cli_auth_codes.sql` | `cli_auth_codes` |
