-- CI health: the job history of a tenant's repositories (design section 27).

-- CIRunsRead lists the runs of a repository read since a time, with the attempt read.
-- name: CIRunsRead :many
SELECT run_id, run_attempt FROM book.ci_runs
WHERE tenant = @tenant AND repo = @repo AND run_created_at >= @since;

-- CINewestRun is when the newest run read was created; zero runs means the repository was never read.
-- name: CINewestRun :one
SELECT max(run_created_at)::timestamptz AS newest, count(*) AS runs FROM book.ci_runs
WHERE tenant = @tenant AND repo = @repo;

-- name: CIInsertJob :execrows
INSERT INTO book.ci_jobs (tenant, repo, run_id, run_attempt, job_id, workflow, job, event, on_default, head_sha, conclusion, started_at, completed_at, run_created_at)
VALUES (@tenant, @repo, @run_id, @run_attempt, @job_id, @workflow, @job, @event, @on_default, @head_sha, @conclusion, @started_at, @completed_at, @run_created_at)
ON CONFLICT DO NOTHING;

-- name: CIMarkRunRead :exec
INSERT INTO book.ci_runs (tenant, repo, run_id, run_attempt, run_created_at)
VALUES (@tenant, @repo, @run_id, @run_attempt, @run_created_at)
ON CONFLICT (tenant, repo, run_id) DO UPDATE SET run_attempt = EXCLUDED.run_attempt, read_at = now();

-- name: CISourceOK :exec
INSERT INTO book.ci_sources (tenant, repo, last_ok_at) VALUES (@tenant, @repo, now())
ON CONFLICT (tenant, repo) DO UPDATE SET last_ok_at = now(), last_error = '', last_error_at = NULL;

-- name: CISourceFailed :exec
INSERT INTO book.ci_sources (tenant, repo, last_error, last_error_at) VALUES (@tenant, @repo, @last_error, now())
ON CONFLICT (tenant, repo) DO UPDATE SET last_error = EXCLUDED.last_error, last_error_at = now();

-- CIPrune drops what is older than the retention a tenant's history keeps.
-- name: CIPruneJobs :execrows
DELETE FROM book.ci_jobs WHERE tenant = @tenant AND run_created_at < @before;

-- name: CIPruneRuns :execrows
DELETE FROM book.ci_runs WHERE tenant = @tenant AND run_created_at < @before;
