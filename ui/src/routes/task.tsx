import { Flex, Heading, Text } from "@radix-ui/themes";
import { Link, useParams } from "@tanstack/react-router";
import { $api } from "../api";
import { FlowGraph } from "../components/FlowGraph";
import { StateBadge } from "../components/StateBadge";
import { when, words } from "../format";

export function Task() {
  const { tenant, task } = useParams({ from: "/t/$tenant/tasks/$task" });
  const id = Number(task);
  const { data, error, isPending } = $api.useQuery(
    "get",
    "/api/v1/tenants/{tenant}/tasks/{task}",
    { params: { path: { tenant, task: id } } },
    { enabled: Number.isInteger(id) && id > 0 },
  );
  if (!(Number.isInteger(id) && id > 0)) return <Text color="red">This is not a task number.</Text>;
  if (isPending) return <Text>Loading…</Text>;
  if (error || !data) return <Text color="red">This task could not be read.</Text>;
  const t = data.task;
  return (
    <Flex direction="column" gap="5">
      <Link to="/t/$tenant/tasks" params={{ tenant }} search={{ days: 7 }}>
        ← Tasks
      </Link>
      <Flex direction="column" gap="2">
        <Heading as="h1" size="6">
          #{t.id} {t.title}
        </Heading>
        <Flex gap="3" align="center" wrap="wrap">
          <StateBadge state={t.state} />
          <Text size="2">{t.repo}</Text>
          {t.pr && <Text size="2">pull request #{t.pr}</Text>}
        </Flex>
      </Flex>

      <section aria-labelledby="flow">
        <Heading as="h2" id="flow" size="4" mb="2">
          Where it is in the flow
        </Heading>
        <FlowGraph path={data.path.map((p) => p.state)} current={t.state} />
        <ol className="path">
          {data.path.map((p) => (
            <li key={`${p.state}-${p.at}`}>
              {words(p.state)} <span className="muted">{when(p.at)}</span>
            </li>
          ))}
        </ol>
      </section>

      <section aria-labelledby="timeline">
        <Heading as="h2" id="timeline" size="4" mb="2">
          What happened
        </Heading>
        <ul className="timeline">
          {data.timeline.map((e) => (
            <li key={`${e.at}-${e.who}-${e.what}`}>
              <span className="muted">{when(e.at)}</span> <strong>{e.who}</strong> {e.what}
              {e.full && (
                <details>
                  <summary>Whole text</summary>
                  <pre>{e.full}</pre>
                </details>
              )}
            </li>
          ))}
        </ul>
      </section>
    </Flex>
  );
}
