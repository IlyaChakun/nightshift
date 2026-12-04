import { Card, Flex, Heading, Table, Text } from "@radix-ui/themes";
import { Link } from "@tanstack/react-router";
import { $api } from "../api";
import { ago, usd } from "../format";

/** The landing page: the whole factory, one row per tenant. */
export function Instance() {
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/overview");
  if (isPending) return <Text>Loading…</Text>;
  if (error || !data) return <Text color="red">The factory overview could not be read.</Text>;
  if (data.tenants.length === 0) return <Text className="muted">No tenant is configured.</Text>;
  const running = data.tenants.reduce((n, t) => n + t.running, 0);
  const waiting = data.tenants.reduce((n, t) => n + t.waiting, 0);
  return (
    <Flex direction="column" gap="4">
      <Heading as="h1" size="6">
        Factory: all tenants
      </Heading>
      <Text className="muted">
        This is the main screen: every tenant of this instance, what waits for the owner, what runs now and
        the last 24 hours. Pick a tenant in the bar above or in the table to open its tabs: Overview, Tasks,
        Activity, Decisions, Spend, Health and more.
      </Text>
      <Flex gap="3" wrap="wrap">
        <Card>
          <Text as="div" size="6" weight="bold">
            {waiting}
          </Text>
          <Text as="div" size="2" className="muted">
            cards wait for the owner
          </Text>
        </Card>
        <Card>
          <Text as="div" size="6" weight="bold">
            {running}
          </Text>
          <Text as="div" size="2" className="muted">
            agents running now
          </Text>
        </Card>
      </Flex>
      <Table.Root>
        <Table.Header>
          <Table.Row>
            <Table.ColumnHeaderCell>Tenant</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell>Waiting</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell>Running</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell>Tasks, 24 h</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell>Runs, 24 h</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell>
              {data.tenants.some((t) => t.estimated_usd > 0) ? "Cost at API prices, 24 h" : "Cost, 24 h"}
            </Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell>Last activity</Table.ColumnHeaderCell>
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {data.tenants.map((t) => (
            <Table.Row key={t.name}>
              <Table.RowHeaderCell>
                <Link to="/t/$tenant/overview" params={{ tenant: t.name }}>
                  {t.name}
                </Link>
              </Table.RowHeaderCell>
              <Table.Cell>{t.waiting}</Table.Cell>
              <Table.Cell>{t.running}</Table.Cell>
              <Table.Cell>{t.tasks_created}</Table.Cell>
              <Table.Cell>{t.jobs}</Table.Cell>
              <Table.Cell>{usd(t.cost_usd)}</Table.Cell>
              <Table.Cell>{t.last_activity ? ago(t.last_activity) : "never"}</Table.Cell>
            </Table.Row>
          ))}
        </Table.Body>
      </Table.Root>
    </Flex>
  );
}
