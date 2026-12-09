import { Badge, Card, Flex, Grid, Heading, Link as RLink, Table, Text } from "@radix-ui/themes";
import { Link, useParams } from "@tanstack/react-router";
import { $api } from "../api";
import { Digest } from "../components/Digest";
import { StateBadge } from "../components/StateBadge";
import { ago, usd } from "../format";

export function Overview() {
  const { tenant } = useParams({ from: "/t/$tenant/overview" });
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tenants/{tenant}/overview", {
    params: { path: { tenant } },
  });
  const instance = $api.useQuery("get", "/api/v1/overview");
  if (isPending) return <Text>Loading…</Text>;
  if (error || !data) return <Text color="red">The overview could not be read.</Text>;
  const { day, lead, ci } = data;
  return (
    <Flex direction="column" gap="5">
      <Heading as="h1" size="6">
        Overview · {tenant}
      </Heading>
      <Text className="muted">What needs you, what runs now, and how the last 24 hours went.</Text>

      {day.jobs === 0 && day.tasks_created === 0 && (
        <ElsewhereNote tenant={tenant} rows={instance.data?.tenants} />
      )}

      <section aria-labelledby="waiting">
        <Heading as="h2" id="waiting" size="4" mb="2">
          Waiting for you
        </Heading>
        {data.waiting.length === 0 ? (
          <Text className="muted">Nothing waits for you.</Text>
        ) : (
          <Flex direction="column" gap="2">
            {data.waiting.map((w) => (
              <Card key={w.task.id}>
                <Flex justify="between" align="center" gap="3" wrap="wrap">
                  <Link to="/t/$tenant/tasks/$task" params={{ tenant, task: String(w.task.id) }}>
                    <RLink asChild>
                      <span>
                        #{w.task.id} {w.task.title}
                      </span>
                    </RLink>
                  </Link>
                  <Flex gap="2" align="center">
                    <StateBadge state={w.task.state} waits={w.task.waits} />
                    <Text size="2" className="muted">
                      {ago(w.since)}
                    </Text>
                  </Flex>
                </Flex>
                <Text as="div" size="2" mt="2" className="clip-box">
                  <Digest text={w.text} />
                </Text>
                <Text size="1" className="muted">
                  Answer it in {w.where}, the terminal or the MCP door; this page only reads. The whole text
                  is in{" "}
                  <Link to="/t/$tenant/chat" params={{ tenant }} search={{ task: w.task.id }}>
                    its conversation
                  </Link>
                  .
                </Text>
              </Card>
            ))}
          </Flex>
        )}
      </section>

      <section aria-labelledby="running">
        <Heading as="h2" id="running" size="4" mb="2">
          Running now
        </Heading>
        {data.running.length === 0 ? (
          <Text className="muted">No agent is running.</Text>
        ) : (
          <Table.Root>
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeaderCell>Agent</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell>Task</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell>Since</Table.ColumnHeaderCell>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {data.running.map((r) => (
                <Table.Row key={`${r.role}-${r.task}-${r.since}`}>
                  <Table.RowHeaderCell>{r.role}</Table.RowHeaderCell>
                  <Table.Cell>{r.task}</Table.Cell>
                  <Table.Cell>{ago(r.since)}</Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
        )}
      </section>

      <section aria-labelledby="day">
        <Heading as="h2" id="day" size="4" mb="2">
          Last 24 hours
        </Heading>
        <Grid columns={{ initial: "2", sm: "3" }} gap="3">
          <Stat label="tasks created" value={day.tasks_created} />
          <Stat label="tasks finished" value={day.tasks_finished} />
          <Stat label="agent runs" value={day.jobs} />
          <Stat label="tokens (cache not counted)" value={day.tokens.toLocaleString()} />
          <Stat label={day.estimated_usd > 0 ? "cost at API prices" : "cost"} value={usd(day.cost_usd)} />
          <Stat label="limit hits" value={day.limit_hits} />
        </Grid>
        {day.estimated_usd > 0 && (
          <Text as="p" size="1" mt="2" className="muted">
            {usd(day.estimated_usd)} of it ran on a subscription: that is what the tokens would cost at API
            prices, not a charge.
          </Text>
        )}
      </section>

      <section aria-labelledby="lead">
        <Heading as="h2" id="lead" size="4" mb="2">
          Lead's specs
        </Heading>
        <Text>
          {lead.specs} specs written, {lead.clean} accepted as they were, {lead.edits} edited, {lead.revisits}{" "}
          revisited, {lead.sent_back} sent back.
        </Text>
      </section>

      <section aria-labelledby="ci">
        <Heading as="h2" id="ci" size="4" mb="2">
          CI health
        </Heading>
        {ci.repos.length === 0 ? (
          <Text className="muted">No CI runs recorded yet.</Text>
        ) : (
          <Flex direction="column" gap="2">
            {ci.repos.map((r) => (
              <Flex key={r.repo} gap="2" align="center" wrap="wrap">
                <Text weight="medium">{r.repo}</Text>
                <Text size="2" className="muted">
                  {r.runs} runs
                </Text>
                {r.learning && <Badge color="gray">still learning</Badge>}
                {r.flaky.map((f) => (
                  <Badge key={f} color="amber">
                    flaky: {f}
                  </Badge>
                ))}
                {r.unknown && <Text size="2">{r.unknown}</Text>}
              </Flex>
            ))}
          </Flex>
        )}
        {ci.signals.length > 0 && (
          <Text as="p" size="2" mt="2" className="muted">
            {ci.signals.length} signal{ci.signals.length === 1 ? "" : "s"} from CI.
          </Text>
        )}
      </section>
    </Flex>
  );
}

function Stat({ label, value }: { label: string; value: number | string }) {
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

/** A quiet tenant says where the work is, so zeros are not read as a quiet factory. */
function ElsewhereNote({ tenant, rows }: { tenant: string; rows?: { name: string; jobs: number }[] }) {
  const busy = (rows ?? []).filter((r) => r.name !== tenant && r.jobs > 0);
  const text =
    busy.length > 0
      ? `No work in ${tenant} in the last 24 hours. ${busy.map((r) => `${r.name}: ${r.jobs} runs`).join(", ")}.`
      : `No work in ${tenant} in the last 24 hours.`;
  return (
    <Card>
      <Text>{text}</Text>{" "}
      <Link to="/">
        <RLink asChild>
          <span>See the whole factory</span>
        </RLink>
      </Link>
    </Card>
  );
}
