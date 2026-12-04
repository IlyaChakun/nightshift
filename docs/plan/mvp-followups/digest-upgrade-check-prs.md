# Keep the upgrade check's own pull requests out of "no recorded review"

State: proposed

Source: the V6 rerun of 2026-11-29 on 5c33066, by the Mac thread's account (relayed by the coordinator). The sandbox digest lists the pull requests that the `deploy/upgrade.sh` check stack opens under "Code without a recorded independent review". A reader takes that list for a review gap, but these pull requests are test traffic.

What to do: decide whether to leave those pull requests out of the list or show them under their own label. Then change `FactoryPullRequests` (or the digest block that reads it) and add a regression test.

How to check: run `nightshift digest example-solo` after an upgrade check. No pull request of the check stack appears under "Code without a recorded independent review".
