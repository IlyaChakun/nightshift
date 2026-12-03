import { Card, Flex, Grid, Heading, Switch, Table, Text } from "@radix-ui/themes";
import { useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { $api } from "../api";
import { Days } from "../components/Days";
import { usd } from "../format";

type Line = { name: string; cost_usd: number; tokens: number; jobs: number };

export function Spend() {
  const { tenant } = useParams({ from: "/t/$tenant/spend" });
  const { days, all } = useSearch({ from: "/t/$tenant/spend" });
  const navigate = useNavigate();
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/spend", {
    params: { query: { days, tenant: all ? undefined : tenant } },
  });
  return (
    <Flex direction="column" gap="5">
      <Flex justify="between" align="center" wrap="wrap" gap="3">
        <Heading as="h1" size="6">
          Spend
        </Heading>
        <Days
          value={days}
          onChange={(d) => navigate({ to: "/t/$tenant/spend", params: { tenant }, search: { days: d, all } })}
        />
      </Flex>
      <Flex gap="2" align="center">
        <Switch
          checked={!!all}
          aria-label="All tenants"
          onCheckedChange={(on) =>
            navigate({
              to: "/t/$tenant/spend",
              params: { tenant },
              search: { days, all: on ? true : undefined },
            })
          }
        />
        <Text size="2">All tenants</Text>
      </Flex>
      <Text className="muted">
        What agent runs that ended in the period cost, for {all ? "every tenant of this instance" : tenant}.
        Runs on a subscription show the API price of their tokens, not a charge.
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
          <Providers lines={data.by_provider} />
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
              <Table.RowHeaderCell>{l.name === "unknown" ? "no model reported" : l.name}</Table.RowHeaderCell>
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

function Providers({ lines }: { lines: (Line & { subscription: boolean })[] }) {
  if (lines.length === 0) return null;
  return (
    <section aria-label="By provider">
      <Heading as="h2" size="4" mb="2">
        By provider
      </Heading>
      <Table.Root>
        <Table.Header>
          <Table.Row>
            <Table.ColumnHeaderCell>Provider</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell>Billed as</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell justify="end">Cost</Table.ColumnHeaderCell>
            <Table.ColumnHeaderCell justify="end">Runs</Table.ColumnHeaderCell>
          </Table.Row>
        </Table.Header>
        <Table.Body>
          {lines.map((l) => (
            <Table.Row key={l.name}>
              <Table.RowHeaderCell>{l.name}</Table.RowHeaderCell>
              <Table.Cell>
                {l.subscription ? "subscription (API-price estimate)" : "charged per use"}
              </Table.Cell>
              <Table.Cell justify="end">{usd(l.cost_usd)}</Table.Cell>
              <Table.Cell justify="end">{l.jobs}</Table.Cell>
            </Table.Row>
          ))}
        </Table.Body>
      </Table.Root>
    </section>
  );
}
