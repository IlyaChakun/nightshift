# Verifier acceptance on a real preview

The [phase 6 P5a item](../plan/mvp-followups/P5a-acceptance-leg.md) runs a read-only Verifier job in `acceptance` mode against the task's preview with its hidden scenarios.

On the stable instance with the `deploy` profile on, take one task of a test tenant with a `compose-local` preview and a spec that has hidden scenarios to `acceptance`. Expect: one Verifier job whose prompt names the preview URL; the job opens that URL in Chromium (screenshots in its job directory); `pass` moves the task to `human_review` or `ready`, and a failing scenario sends it to `building` with a finding that quotes no scenario step.

Known risk to check first: the preview listens on the host's 127.0.0.1, and the worker reaches the network only through its egress proxy, so the worker may not reach the preview at all.

Result so far: the `pass` path passed in MVP validation V4 on 2026-11-28 (tasks #1010, #1011, `V4-acceptance-screenshots.md`, by the Mac thread's account). Not run: a failing scenario that sends the task to `building`.

Where: model
Status: pending
