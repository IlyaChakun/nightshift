import { Card, Flex, Grid, Heading, Table, Text } from "@radix-ui/themes";
import { useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { $api } from "../api";
import { Days } from "../components/Days";
import { usd } from "../format";

type Line = { name: string; cost_usd: number; tokens: number; jobs: number };

export function Spend() {
  const { tenant } = useParams({ from: "/t/$tenant/spend" });
  const { days } = useSearch({ from: "/t/$tenant/spend" });
  const navigate = useNavigate();
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/spend", { params: { query: { days } } });
  return (
    <Flex direction="column" gap="5">
      <Flex justify="between" align="center" wrap="wrap" gap="3">
        <Heading as="h1" size="6">
          Spend
        </Heading>
        <Days
          value={days}
          onChange={(d) => navigate({ to: "/t/$tenant/spend", params: { tenant }, search: { days: d } })}
        />
      </Flex>
      <Text className="muted">
        What agent runs that ended in the period cost, for every tenant of this instance.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The spend could not be read.</Text>}
      {data && (
        <>
          <Grid columns={{ initial: "2", sm: "4" }} gap="3">
            <Stat label={`total, ${data.days} days`} value={usd(data.total.cost_usd)} />
            <Stat label="shipped tasks" value={String(data.shipped.tasks)} />
            <Stat label="median per shipped task" value={usd(data.shipped.median_usd)} />
            <Stat
              label={`on ${data.shipped.lost_tasks} tasks that never shipped`}
              value={usd(data.shipped.lost_usd)}
            />
          </Grid>
          <Breakdown title="By day" first="Day" lines={data.by_day} />
          <Breakdown title="By agent" first="Agent" lines={data.by_role} />
          <Breakdown title="By model" first="Model" lines={data.by_model} />
          <Breakdown title="By tenant" first="Tenant" lines={data.by_tenant} />
          <Breakdown title="Dearest tasks" first="Task" lines={data.by_task} />
        </>
      )}
    </Flex>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <Card>
      <Text as="div" size="6" weight="bold">
        {value}
      </Text>
      <Text as="div" size="2" className="muted">
        {label}
      </Text>
    </Card>
  );
}

function Breakdown({ title, first, lines }: { title: string; first: string; lines: Line[] }) {
  if (lines.length === 0) return null;
  return (
    <section aria-label={title}>
      <Heading as="h2" size="4" mb="2">
        {title}
      </Heading>
      <Table.Root>
        <Table.Header>
          <Table.Row>
            <Table.ColumnHeaderCell>{first}</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell justify="end">Cost</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell justify="end">Tokens</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell justify="end">Runs</Table.ColumnHeaderCell>
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {lines.map((l) => (
            <Table.Row key={l.name}>
              <Table.RowHeaderCell>{l.name}</Table.RowHeaderCell>
              <Table.Cell justify="end">{usd(l.cost_usd)}</Table.Cell>
              <Table.Cell justify="end">{l.tokens.toLocaleString()}</Table.Cell>
              <Table.Cell justify="end">{l.jobs}</Table.Cell>
            </Table.Row>
          ))}
        </Table.Body>
      </Table.Root>
    </section>
  );
}
