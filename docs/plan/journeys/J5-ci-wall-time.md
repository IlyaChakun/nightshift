# J5. CI wall time: no cache upload on pull requests, no cold compile as root

State: open

Source: the owner, 2026-12-02 (speed up CI), after the Mac upgrade of that day found defects only live. Measured on the 30 newest green `verify` runs (GitHub Actions jobs API, 2026-12-02 09:32 to 15:26 UTC):

| Job | Mean | Max |
|---|---|---|
| `test` (sets the wall time) | 143 s | 241 s |
| `engine` | 92 s | 108 s |
| `lint` | 62 s | 98 s |
| `checks` | 40 s | 64 s |

Inside `test`: cache restore 11–24 s (the cache is ~822 MB), `make test` 58–96 s (of it `internal/control/dispatch` 77 s), the root runner tests 13–23 s, mostly a compile from an empty root build cache, and a cache upload of 9–13 s. Every job of a pull request uploaded its cache (up to 26 s in `lint`), which only that pull request's next push could read.

What to do: a pull request restores the newest cache of `main` and saves none; `main` saves one per commit. The root step runs a test binary that the runner user built from the warm `-race` cache.

Check: the `test` job time of the next 10 pull request runs against the table above, recorded here.

- Run of this change (head 3b65acf, 2026-12-02 17:07 UTC): `test` 87 s, below the lowest of the 29 earlier runs (100 s); `lint` 35 s, `checks` 32 s, `engine` 80 s. The root runner tests took 2.6 s (0.5 s build, 2.1 s run) instead of 13–23 s.
- Next three pull request runs (2026-12-02, after #559 merged): `test` 88 s, 91 s and 91 s (#561 and #562 heads), all below the lowest earlier run (100 s).
