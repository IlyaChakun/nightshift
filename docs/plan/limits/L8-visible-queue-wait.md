# Say when a job waits for a busy provider

State: proposed

Source: a market-brain task of 2026-11-29: the tenant's first Lead job was queued at 18:30:41 UTC and started at 18:34:05, because a stable upgrade held the single `claude-sub` session (by the Mac thread's account, not read here). The owner saw nothing in that time.

## What to do

When a Lead job of a task with a chat thread waits for a provider for more than a set time, post one line in the thread: that the answer waits for a free session, and why (another job or an upgrade holds it). Record the wait reason in the book, so `task_timeline` shows it (the open part of phase 5 R1).

## How to check

T1 on the fake harness with a provider held busy: one line after the threshold, none before, none twice; then a live run on the Mac during an upgrade.
