# Tunnel, Grafana and database images of 2026-12-22 run on the stable instance

Plan: U3 in `docs/plan/mvp-followups/README.md`; source: Dependabot #695 (ngrok 3.39.14, `grafana/otel-lgtm` 0.43.0) and #699 (UI packages), and #701 (the Postgres image under an exact tag, same digest). CI starts neither the `tunnel` nor the `obs` profile, and opens no existing database volume. Runs on the owner's Mac stable instance, on a tag that holds these changes.

1. Upgrade the stable instance to that tag, with the `ui`, `tunnel` and `obs` profiles it runs.
2. Run `scripts/stable.sh compose --profile ui --profile tunnel --profile obs ps`.
3. Call the `status` tool of the remote door from claude.ai, through the tunnel.
4. Repeat the requests of [A7-grafana-login](A7-grafana-login.md) and open the Task timeline dashboard for a task older than the upgrade.
5. Open the web UI: the first page and Chat of one project.

Expect: step 2 shows every long-running service up, `postgres` on `pgvector/pgvector:0.8.7-pg18-bookworm`, and the tasks from before the upgrade are still in the book. Step 3 answers. Step 4 gives 401, 401, 200 and 401, and the dashboard shows data from before the upgrade. Step 5 loads without an error in the browser console.

Where: stack
Status: passed 2026-12-22 on e74bece (`factory-stable-2026-12-22`), `~/nightshift-evals/2026-12-22/` on the Mac: `postgres` on the exact tag with the same digest, 86 tasks before and after (`U3-step2-ps.txt`), the remote door answered through the tunnel, Grafana 401, 401, 200 and 401 (`U3-step4-grafana.txt`), the timeline of a task from before the upgrade read through the Grafana API, not in a browser (`U3-step4-timeline.txt`), the web UI without console errors. The upgrade left `tunnel` on the old ngrok image; it was recreated by hand for step 3, fix: U4
