# An upgrade recreates a running tunnel

- What: U4 in [mvp-followups](../plan/mvp-followups/README.md); the case of 2026-12-22, when the tunnel stayed on ngrok 3.39.13 after an upgrade that brought 3.39.14.
- Run: on the stable instance with the tunnel running, upgrade to a release whose `deploy/docker-compose.yml` pins a newer ngrok image than the running one. Then stop the tunnel (`scripts/stable.sh compose --profile tunnel stop tunnel`) and upgrade once more.
- Expect: after the first upgrade, `docker inspect` of the tunnel container shows the new image. After the second, no tunnel container runs.
Where: stack
Status: pending
