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


-- CIJobSamples gives, per job and kind of run (pr or main), the durations of the last 45
-- successful first attempts, oldest first. Pushes to other branches are left out.
-- name: CIJobSamples :many
SELECT repo, workflow, job, kind, secs FROM (
    SELECT repo, workflow, job, kind, secs, completed_at,
           row_number() OVER (PARTITION BY repo, workflow, job, kind ORDER BY completed_at DESC) AS rn
    FROM (
        SELECT repo, workflow, job, completed_at,
               CASE WHEN event LIKE 'pull_request%' THEN 'pr' WHEN on_default THEN 'main' ELSE '' END AS kind,
               extract(epoch FROM completed_at - started_at)::float8 AS secs
        FROM book.ci_jobs
        WHERE tenant = @tenant AND run_created_at >= @since AND run_attempt = 1 AND conclusion = 'success'
    ) a
    WHERE kind <> ''
) b
WHERE rn <= 45
ORDER BY repo, workflow, job, kind, completed_at;

-- CIRunWaits gives, per workflow, how long the last 45 pull request runs took from the first job
-- start to the last job end of the first attempt, when every job of it passed; oldest first.
-- name: CIRunWaits :many
SELECT repo, workflow, wait FROM (
    SELECT repo, workflow, run_id,
           extract(epoch FROM max(completed_at) - min(started_at))::float8 AS wait,
           max(run_created_at) AS created,
           row_number() OVER (PARTITION BY repo, workflow ORDER BY max(run_created_at) DESC, run_id DESC) AS rn
    FROM book.ci_jobs
    WHERE tenant = @tenant AND run_created_at >= @since AND run_attempt = 1 AND event LIKE 'pull_request%'
    GROUP BY repo, workflow, run_id
    HAVING bool_and(conclusion IN ('success', 'neutral'))
) x
WHERE rn <= 45
ORDER BY repo, workflow, created, run_id;

-- CIJobAttempts gives every attempt of a job in its last 30 runs, to find a job that failed and
-- then passed in a later attempt of the same run.
-- name: CIJobAttempts :many
SELECT repo, workflow, job, run_id, conclusion FROM (
    SELECT j.repo, j.workflow, j.job, j.run_id, j.run_attempt, j.conclusion,
           dense_rank() OVER (PARTITION BY j.repo, j.workflow, j.job ORDER BY j.run_created_at DESC, j.run_id DESC) AS rk
    FROM book.ci_jobs j
    WHERE j.tenant = @tenant AND j.run_created_at >= @since
) x
WHERE rk <= 30
ORDER BY repo, workflow, job, run_id, run_attempt;

-- name: CIRunCounts :many
SELECT repo, count(*) AS runs FROM book.ci_runs
WHERE tenant = @tenant AND run_created_at >= @since
GROUP BY repo;

-- name: CISources :many
SELECT repo, last_ok_at, last_error FROM book.ci_sources WHERE tenant = @tenant ORDER BY repo;

-- name: CISignalsSince :many
SELECT payload FROM book.events
WHERE tenant = @tenant AND kind = 'ci.signal' AND created_at >= @since
ORDER BY id;
