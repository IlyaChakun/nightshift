# A Node project without mise.lock installs, and a refused host is named

Plan: `docs/plan/tenants/C14-declared-dependencies.md`, items C14a and C14c; source: the tenant run of 2026-12-02 that stopped on `unofficial-builds.nodejs.org`. Runs on the owner's Mac stable instance, on a tag that holds C14a and C14c.

1. Continue the stopped tenant task, or add a sandbox task whose checkout has `mise.toml` with `[settings] lockfile = true` and `[tools] node = "26.14.0"`, and no `mise.lock`.
2. Read `docker compose logs egress-install` for the install.
3. Temporarily point a sandbox `mise.toml` at a tool whose host is not in `deploy/egress-install-acl.yaml`, run one task, read its card, and revert.
4. Run `nightshift tenant doctor <tenant> --repo-dir <checkout>` on a checkout that has `mise.toml` and no `mise.lock`.

Expect: step 4 warns `toolchain lock` with the `mise lock` fix; step 1 passes the toolchain install; step 2 shows no request to `unofficial-builds.nodejs.org`; step 3 escalates with a card that says "downloads failed from" and names the host. Not proven on fakes: the exact wording of mise's failure lines on a real refusal, which `failedHosts` matches by "fail", "error", "denied" or "refused".

Run 2026-12-03, by the Mac thread's account on `factory-stable-2026-12-03` (02b6283), not read from here (no evidence path reported): steps 1, 2 and 4 passed. Step 4 seen again 2026-12-04 on `factory-stable-2026-12-04.2` (160b376) (the warning `toolchain lock`, by the Mac thread's result file, read by the validation thread; raw output in `~/nightshift-evals/2026-12-04/mvp-validation/` on the Mac, not read). Not run: step 3 (a refused host).

Where: stack
Status: pending
