import { Select } from "@radix-ui/themes";
import {
  createRootRoute,
  createRoute,
  createRouter,
  Link,
  Navigate,
  Outlet,
  useNavigate,
  useParams,
} from "@tanstack/react-router";
import { $api } from "./api";
import { Activity } from "./routes/activity";
import { Agents } from "./routes/agents";
import { Decisions } from "./routes/decisions";
import { Health } from "./routes/health";
import { Memory } from "./routes/memory";
import { Overview } from "./routes/overview";
import { Rules } from "./routes/rules";
import { Spend } from "./routes/spend";
import { Task } from "./routes/task";
import { Tasks } from "./routes/tasks";
import { Tenants } from "./routes/tenants";
import { Tools } from "./routes/tools";

function Shell() {
  const { data } = $api.useQuery("get", "/api/v1/tenants");
  const params = useParams({ strict: false });
  const navigate = useNavigate();
  const tenant = params.tenant;
  return (
    <div className="shell">
      <header>
        <strong>Nightshift</strong>
        {tenant && (
          <>
            <Select.Root
              value={tenant}
              onValueChange={(t) => navigate({ to: "/t/$tenant/overview", params: { tenant: t } })}
            >
              <Select.Trigger aria-label="Tenant" />
              <Select.Content>
                {data?.tenants.map((t) => (
                  <Select.Item key={t.name} value={t.name}>
                    {t.name}
                  </Select.Item>
                ))}
              </Select.Content>
            </Select.Root>
            <nav aria-label="Screens">
              <Link to="/t/$tenant/overview" params={{ tenant }}>
                Overview
              </Link>
              <Link to="/t/$tenant/tasks" params={{ tenant }} search={{ days: 7 }}>
                Tasks
              </Link>
              <Link to="/t/$tenant/activity" params={{ tenant }} search={{}}>
                Activity
              </Link>
              <Link to="/t/$tenant/decisions" params={{ tenant }} search={{ days: 7 }}>
                Decisions
              </Link>
              <Link to="/t/$tenant/spend" params={{ tenant }} search={{ days: 7 }}>
                Spend
              </Link>
              <Link to="/t/$tenant/health" params={{ tenant }}>
                Health
              </Link>
              <Link to="/t/$tenant/memory" params={{ tenant }} search={{}}>
                Memory
              </Link>
              <Link to="/t/$tenant/rules" params={{ tenant }}>
                Rules
              </Link>
              <Link to="/t/$tenant/agents" params={{ tenant }}>
                Agents
              </Link>
              <Link to="/t/$tenant/tools" params={{ tenant }}>
                Tools
              </Link>
              <Link to="/t/$tenant/tenants" params={{ tenant }}>
                Tenants
              </Link>
            </nav>
          </>
        )}
      </header>
      <main>
        <Outlet />
      </main>
    </div>
  );
}

const rootRoute = createRootRoute({ component: Shell });

function First() {
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tenants");
  if (isPending) return <p className="muted">Loading…</p>;
  if (error) return <p className="muted">The tenants could not be read.</p>;
  const first = data?.tenants[0];
  if (!first) return <p className="muted">No tenant is configured.</p>;
  return <Navigate to="/t/$tenant/overview" params={{ tenant: first.name }} replace />;
}
const indexRoute = createRoute({ getParentRoute: () => rootRoute, path: "/", component: First });

const tenantRoute = createRoute({ getParentRoute: () => rootRoute, path: "/t/$tenant" });
const overviewRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "overview",
  component: Overview,
});
const tasksRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "tasks",
  validateSearch: (s: Record<string, unknown>): { days: number } => ({
    days: s.days === 30 || s.days === "30" ? 30 : 7,
  }),
  component: Tasks,
});
const days = (s: Record<string, unknown>): { days: number } => ({
  days: s.days === 30 || s.days === "30" ? 30 : 7,
});
const activityRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "activity",
  validateSearch: (s: Record<string, unknown>): { group?: "tasks" | "lead" | "jobs" | "memory" } => ({
    group:
      s.group === "tasks" || s.group === "lead" || s.group === "jobs" || s.group === "memory"
        ? s.group
        : undefined,
  }),
  component: Activity,
});
const decisionsRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "decisions",
  validateSearch: days,
  component: Decisions,
});
const spendRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "spend",
  validateSearch: days,
  component: Spend,
});
const healthRoute = createRoute({ getParentRoute: () => tenantRoute, path: "health", component: Health });
const memoryRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "memory",
  validateSearch: (s: Record<string, unknown>): { q?: string } => ({
    q: typeof s.q === "string" && s.q.trim() !== "" ? s.q.slice(0, 200) : undefined,
  }),
  component: Memory,
});
const rulesRoute = createRoute({ getParentRoute: () => tenantRoute, path: "rules", component: Rules });
const agentsRoute = createRoute({ getParentRoute: () => tenantRoute, path: "agents", component: Agents });
const toolsRoute = createRoute({ getParentRoute: () => tenantRoute, path: "tools", component: Tools });
const tenantsRoute = createRoute({ getParentRoute: () => tenantRoute, path: "tenants", component: Tenants });
const taskRoute = createRoute({ getParentRoute: () => tenantRoute, path: "tasks/$task", component: Task });

const routeTree = rootRoute.addChildren([
  indexRoute,
  tenantRoute.addChildren([
    overviewRoute,
    tasksRoute,
    taskRoute,
    activityRoute,
    decisionsRoute,
    spendRoute,
    healthRoute,
    memoryRoute,
    rulesRoute,
    agentsRoute,
    toolsRoute,
    tenantsRoute,
  ]),
]);

export const router = createRouter({ routeTree });
declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
