# Tunnel, Grafana and database images of 2026-12-22 run on the stable instance

Plan: U3 in `docs/plan/mvp-followups/README.md`; source: Dependabot #695 (ngrok 3.39.14, `grafana/otel-lgtm` 0.43.0) and #699 (UI packages), and #701 (the Postgres image under an exact tag, same digest). CI starts neither the `tunnel` nor the `obs` profile, and opens no existing database volume. Runs on the owner's Mac stable instance, on a tag that holds these changes.

1. Upgrade the stable instance to that tag, with the `ui`, `tunnel` and `obs` profiles it runs.
2. Run `scripts/stable.sh compose --profile ui --profile tunnel --profile obs ps`.
3. Call the `status` tool of the remote door from claude.ai, through the tunnel.
4. Repeat the requests of [A7-grafana-login](A7-grafana-login.md) and open the Task timeline dashboard for a task older than the upgrade.
5. Open the web UI: the first page and Chat of one project.

Expect: step 2 shows every long-running service up, `postgres` on `pgvector/pgvector:0.8.7-pg18-bookworm`, and the tasks from before the upgrade are still in the book. Step 3 answers. Step 4 gives 401, 401, 200 and 401, and the dashboard shows data from before the upgrade. Step 5 loads without an error in the browser console.

Where: stack
Status: pending
