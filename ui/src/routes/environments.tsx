import { Badge, Flex, Heading, Table, Text } from "@radix-ui/themes";
import { Link, useParams } from "@tanstack/react-router";
import { $api } from "../api";
import type { components } from "../api.gen";
import { ago, when } from "../format";

type Deployed = components["schemas"]["Deployed"];

const stateWords: Record<string, string> = {
  waiting: "waits",
  held: "held",
  promote: "promoted, deploying",
};

const smokeWords: Record<string, string> = {
  passed: "passed",
  rolled_back: "failed, rolled back",
  failed: "failed, nothing to return to",
};

/** What runs where: each environment's live revision, read only; Promote and Hold stay in chat. */
export function Environments() {
  const { tenant } = useParams({ from: "/t/$tenant/environments" });
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tenants/{tenant}/environments", {
    params: { path: { tenant } },
  });
  const revision = (d: Deployed) => (
    <>
      <code>{d.revision}</code>
      {d.task && (
        <>
          {" "}
          <Link to="/t/$tenant/tasks/$task" params={{ tenant, task: String(d.task.id) }}>
            #{d.task.id} {d.task.title}
          </Link>
        </>
      )}
    </>
  );
  return (
    <Flex direction="column" gap="4">
      <Heading as="h1" size="6">
        Environments
      </Heading>
      <Text className="muted">
        What runs where for {tenant}, in the order a merged change goes. Promote and Hold are buttons in chat.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The environments could not be read.</Text>}
      {data && data.environments.length === 0 && (
        <Text>This tenant has no environment and no deployment yet.</Text>
      )}
      {data && data.environments.length > 0 && (
        <Table.Root>
          <Table.Header>
            <Table.Row>
              <Table.ColumnHeaderCell>Environment</Table.ColumnHeaderCell>
              <Table.ColumnHeaderCell>Runs</Table.ColumnHeaderCell>
              <Table.ColumnHeaderCell>Since</Table.ColumnHeaderCell>
              <Table.ColumnHeaderCell>Promoted by</Table.ColumnHeaderCell>
              <Table.ColumnHeaderCell>Before</Table.ColumnHeaderCell>
              <Table.ColumnHeaderCell>Last smoke</Table.ColumnHeaderCell>
              <Table.ColumnHeaderCell>Waiting for a person</Table.ColumnHeaderCell>
            </Table.Row>
          </Table.Header>
          <Table.Body>
            {data.environments.map((e) => (
              <Table.Row key={e.name}>
                <Table.RowHeaderCell>
                  {e.name}{" "}
                  {e.production && (
                    <Badge color="red" highContrast>
                      production
                    </Badge>
                  )}{" "}
                  {e.promote && <span className="muted">· {e.promote}</span>}
                </Table.RowHeaderCell>
                <Table.Cell>
                  {e.live ? revision(e.live) : <span className="muted">nothing yet</span>}
                </Table.Cell>
                <Table.Cell>
                  {e.live && <span title={when(e.live.since)}>{ago(e.live.since)}</span>}
                </Table.Cell>
                <Table.Cell>{e.live?.promoted_by === "person" ? "a person" : e.live?.promoted_by}</Table.Cell>
                <Table.Cell>{e.before && <code>{e.before}</code>}</Table.Cell>
                <Table.Cell>
                  {e.last_smoke && (
                    <Badge color={e.last_smoke.result === "passed" ? "green" : "red"} highContrast>
                      {smokeWords[e.last_smoke.result]}
                    </Badge>
                  )}
                  {e.last_smoke && <Text className="muted"> {when(e.last_smoke.at)}</Text>}
                </Table.Cell>
                <Table.Cell>
                  {e.waiting.map((w) => (
                    <div key={w.revision}>
                      {revision(w)} <span className="muted">· {stateWords[w.state]}</span>
                    </div>
                  ))}
                </Table.Cell>
              </Table.Row>
            ))}
          </Table.Body>
        </Table.Root>
      )}
    </Flex>
  );
}
