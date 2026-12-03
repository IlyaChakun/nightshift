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
import { Overview } from "./routes/overview";
import { Task } from "./routes/task";
import { Tasks } from "./routes/tasks";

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
  const { data } = $api.useQuery("get", "/api/v1/tenants");
  const first = data?.tenants[0];
  if (!first) return null;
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
const taskRoute = createRoute({ getParentRoute: () => tenantRoute, path: "tasks/$task", component: Task });

const routeTree = rootRoute.addChildren([
  indexRoute,
  tenantRoute.addChildren([overviewRoute, tasksRoute, taskRoute]),
]);

export const router = createRouter({ routeTree });
declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}
