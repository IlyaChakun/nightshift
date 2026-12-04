import { Flex, Heading, Table, Text } from "@radix-ui/themes";
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { $api } from "../api";
import { Days } from "../components/Days";
import { StateBadge, useGroups } from "../components/StateBadge";
import { ago } from "../format";

const sections = [
  { group: "waiting", title: "Waiting for you" },
  { group: "working", title: "In progress" },
  { group: "idle", title: "Parked" },
  { group: "ended", title: "Ended" },
] as const;

export function Tasks() {
  const { tenant } = useParams({ from: "/t/$tenant/tasks" });
  const { days } = useSearch({ from: "/t/$tenant/tasks" });
  const navigate = useNavigate();
  const groups = useGroups();
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tenants/{tenant}/tasks", {
    params: { path: { tenant }, query: { days } },
  });
  return (
    <Flex direction="column" gap="4">
      <Flex justify="between" align="center" wrap="wrap" gap="3">
        <Heading as="h1" size="6">
          Tasks
        </Heading>
        <Days
          value={days}
          onChange={(d) => navigate({ to: "/t/$tenant/tasks", params: { tenant }, search: { days: d } })}
        />
      </Flex>
      <Text className="muted">
        Open tasks and those that ended in the period, grouped by who has the next step.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The tasks could not be read.</Text>}
      {data && data.tasks.length === 0 && <Text className="muted">No tasks in this period.</Text>}
      {data &&
        sections.map(({ group, title }) => {
          const rows = data.tasks.filter(
            (t) => (t.waits ? "waiting" : (groups[t.state] ?? "idle")) === group,
          );
          if (rows.length === 0) return null;
          return (
            <section key={group} aria-label={title}>
              <Heading as="h2" size="4" mb="2">
                {title}
              </Heading>
              <Table.Root>
                <Table.Header>
                  <Table.Row>
                    <Table.ColumnHeaderCell>Task</Table.ColumnHeaderCell>
                    <Table.ColumnHeaderCell>State</Table.ColumnHeaderCell>
                    <Table.ColumnHeaderCell>Repository</Table.ColumnHeaderCell>
                    <Table.ColumnHeaderCell>PR</Table.ColumnHeaderCell>
                    <Table.ColumnHeaderCell>Updated</Table.ColumnHeaderCell>
                  </Table.Row>
                </Table.Header>
                <Table.Body>
                  {rows.map((t) => (
                    <Table.Row key={t.id}>
                      <Table.RowHeaderCell>
                        <Link to="/t/$tenant/tasks/$task" params={{ tenant, task: String(t.id) }}>
                          #{t.id} {t.title}
                        </Link>
                      </Table.RowHeaderCell>
                      <Table.Cell>
                        <StateBadge state={t.state} waits={t.waits} />
                      </Table.Cell>
                      <Table.Cell>{t.repo}</Table.Cell>
                      <Table.Cell>{t.pr ? `#${t.pr}` : ""}</Table.Cell>
                      <Table.Cell>{ago(t.updated)}</Table.Cell>
                    </Table.Row>
                  ))}
                </Table.Body>
              </Table.Root>
            </section>
          );
        })}
    </Flex>
  );
}
