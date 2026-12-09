import { Select } from "@radix-ui/themes";
import {
  createRootRoute,
  createRoute,
  createRouter,
  Link,
  Outlet,
  redirect,
  useNavigate,
  useParams,
  useRouterState,
} from "@tanstack/react-router";
import { $api } from "./api";
import { Activity } from "./routes/activity";
import { Agents } from "./routes/agents";
import { Chat } from "./routes/chat";
import { Decisions } from "./routes/decisions";
import { Environments } from "./routes/environments";
import { Health } from "./routes/health";
import { Instance } from "./routes/instance";
import { Memory } from "./routes/memory";
import { Overview } from "./routes/overview";
import { Rules } from "./routes/rules";
import { Spend } from "./routes/spend";
import { Task } from "./routes/task";
import { Tasks } from "./routes/tasks";
import { Tenants } from "./routes/tenants";
import { Tools } from "./routes/tools";
import { useTitle } from "./title";

function Shell() {
  const { data } = $api.useQuery("get", "/api/v1/tenants");
  const instance = $api.useQuery("get", "/api/v1/overview");
  const params = useParams({ strict: false });
  const navigate = useNavigate();
  const tenant = params.tenant;
  const path = useRouterState({ select: (s) => s.location.pathname });
  const screen = path.split("/")[3] ?? "";
  useTitle(
    tenant
      ? `${screen ? screen[0]?.toUpperCase() + screen.slice(1) : "Overview"} · ${tenant}`
      : "All tenants",
  );
  return (
    <div className="shell">
      <header>
        <Link to="/" activeOptions={{ exact: true }}>
          <strong>Nightshift</strong>
        </Link>
        {instance.data?.version && (
          <span className="muted" title="Running version">
            {instance.data.version}
          </span>
        )}
        <nav aria-label="Factory">
          <Link to="/" activeOptions={{ exact: true }}>
            All tenants
          </Link>
        </nav>
        {!tenant && (
          <nav aria-label="Tenants">
            {data?.tenants.map((t) => (
              <Link key={t.name} to="/t/$tenant/overview" params={{ tenant: t.name }}>
                {t.name}
              </Link>
            ))}
          </nav>
        )}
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
              <Link to="/t/$tenant/chat" params={{ tenant }} search={{}}>
                Chat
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
              <Link to="/t/$tenant/environments" params={{ tenant }}>
                Environments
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

const indexRoute = createRoute({ getParentRoute: () => rootRoute, path: "/", component: Instance });

const tenantRoute = createRoute({ getParentRoute: () => rootRoute, path: "/t/$tenant" });
// A tenant without a screen opens its Overview (live round of 2026-12-09: it showed an empty page).
const tenantIndexRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "/",
  beforeLoad: ({ params }) => {
    throw redirect({ to: "/t/$tenant/overview", params, replace: true });
  },
});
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
  validateSearch: (s: Record<string, unknown>): { days: number; all?: boolean } => ({
    ...days(s),
    all: s.all === true || s.all === "true" ? true : undefined,
  }),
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
const environmentsRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "environments",
  component: Environments,
});
const rulesRoute = createRoute({ getParentRoute: () => tenantRoute, path: "rules", component: Rules });
const agentsRoute = createRoute({ getParentRoute: () => tenantRoute, path: "agents", component: Agents });
const toolsRoute = createRoute({ getParentRoute: () => tenantRoute, path: "tools", component: Tools });
const tenantsRoute = createRoute({ getParentRoute: () => tenantRoute, path: "tenants", component: Tenants });
const chatRoute = createRoute({
  getParentRoute: () => tenantRoute,
  path: "chat",
  validateSearch: (s: Record<string, unknown>): { task?: number } => {
    const n = Number(s.task);
    return { task: Number.isInteger(n) && n > 0 ? n : undefined };
  },
  component: Chat,
});
const taskRoute = createRoute({ getParentRoute: () => tenantRoute, path: "tasks/$task", component: Task });

const routeTree = rootRoute.addChildren([
  indexRoute,
  tenantRoute.addChildren([
    tenantIndexRoute,
    overviewRoute,
    chatRoute,
    tasksRoute,
    taskRoute,
    activityRoute,
    decisionsRoute,
    spendRoute,
    environmentsRoute,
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
