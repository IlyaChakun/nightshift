package dispatch_test

import (
	"testing"

	"github.com/ilyachakun/nightshift/internal/control/flow"
	"github.com/ilyachakun/nightshift/internal/data/book/bookdb"
	"github.com/ilyachakun/nightshift/internal/testing/testutil/pgtest"
)

// replayPlan is a synthetic plan in Russian, shaped like the plan of the live task that K2 was
// measured on (2026-12-02: 22 Lead jobs before Builder, ten of them sent back for words of the
// request): a step card with a goal, numbered criteria, an out-of-scope line and a check.
const replayPlan = `# Фаза 1

Порядок шагов: раздел 1.2 README.

### 0.1.1 Каркас и «Состояние системы»

**Цель:** ` + "`docker compose up`" + ` поднимает API, веб и базу; на экране «Состояние системы» видны версии.

**Критерии приёмки:**

1. ` + "`docker compose up`" + ` поднимает API, веб и базу с RLS
2. экран «Состояние системы» показывает версию API и веба
3. ` + "`make verify`" + ` зелёный

**Вне рамок:** плитка статуса CI, наблюдаемость (шаг 0.1.2).

**Проверка:** ` + "`make verify`" + ` и ручной заход на «Состояние системы».

### 0.1.2 Наблюдаемость

**Цель:** метрики видны в Grafana.
`

// replayRequest carries what made the live task loop: a pull request, a README section, an earlier
// task and a path, besides the card. Code must treat them as pointers and the card as the request.
const replayRequest = "Сделай фазу 1 из `docs/plan/phase-1.md` (план поправлен в PR #16, он смержен): шаг #0.1.1. " +
	"Контекст в разделе 1.2 README и в задаче 1030."

// replaySpec fills the spec from the card and adds nothing: what a Lead in card mode is asked for.
const replaySpec = `{"title":"feat: compose skeleton with versions on the system status screen",
 "goal":"` + "`docker compose up`" + ` поднимает API, веб и базу; на экране «Состояние системы» видны версии.",
 "prd_path":"docs/prd/skeleton.md",
 "non_goals":["плитка статуса CI","наблюдаемость (шаг 0.1.2)"],
 "acceptance_criteria":[
  {"id":"AC-1","given":"a clean checkout","when":"docker compose up runs","then":"API, web and the database with RLS start","source_quote":"` + "`docker compose up`" + ` поднимает API, веб и базу с RLS"},
  {"id":"AC-2","given":"the stack runs","when":"the owner opens «Состояние системы»","then":"the API and web versions show","source_quote":"экран «Состояние системы» показывает версию API и веба"},
  {"id":"AC-3","given":"the change","when":"make verify runs","then":"it passes","source_quote":"` + "`make verify`" + ` зелёный"}],
 "tasks":[{"id":"T-1","title":"feat: compose skeleton with versions on the system status screen"}]}`

// K2c: a replay of the live request that took 22 Lead jobs, as a planned step. With the tenant's
// plan in Russian, its labels in project.yaml and planned_autostart on, the task reaches Builder
// after one Lead job: no send-back for the pull request, the section, the earlier task or the path.
func TestTheLiveLoopRequestReachesBuilderAfterOneLeadJob(t *testing.T) {
	r, _ := leadRigAsking(t, pgtest.Start(t), replayRequest)
	r.commit(map[string]string{
		".nightshift/project.yaml": "name: app\nstack: [docs]\nverify: make verify\nprotected: [\"docs/plan/**\"]\n" +
			"plan:\n  cards: [docs/plan/phase-1.md]\n  labels: { goal: [Цель], criteria: [Критерии приёмки], out_of_scope: [Вне рамок], check: [Проверка] }\n",
		"docs/plan/phase-1.md": replayPlan,
	})
	r.tenant.Review.PlannedAutostart = true
	r.advance()
	r.leadSays(specReply(replaySpec))
	r.advance()
	r.advance()
	jobs, err := r.q.ListTaskJobs(t.Context(), bookdb.ListTaskJobsParams{TaskID: r.task.ID, Role: "lead"})
	if err != nil {
		t.Fatal(err)
	}
	if flow.State(r.task.State) != flow.Building || len(jobs) != 1 || r.countEvents("lead.rejected") != 0 || r.countEvents("plan.cards") != 1 {
		t.Fatalf("state %s, %d Lead jobs, %d send-backs, %d plan records",
			r.task.State, len(jobs), r.countEvents("lead.rejected"), r.countEvents("plan.cards"))
	}
}
