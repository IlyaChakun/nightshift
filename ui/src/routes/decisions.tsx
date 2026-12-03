import { Card, Flex, Heading, Text } from "@radix-ui/themes";
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { $api } from "../api";
import { Days } from "../components/Days";
import { Digest } from "../components/Digest";
import { when, words } from "../format";

export function Decisions() {
  const { tenant } = useParams({ from: "/t/$tenant/decisions" });
  const { days } = useSearch({ from: "/t/$tenant/decisions" });
  const navigate = useNavigate();
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tenants/{tenant}/decisions", {
    params: { path: { tenant }, query: { days } },
  });
  return (
    <Flex direction="column" gap="4">
      <Flex justify="between" align="center" wrap="wrap" gap="3">
        <Heading as="h1" size="6">
          Decisions
        </Heading>
        <Days
          value={days}
          onChange={(d) => navigate({ to: "/t/$tenant/decisions", params: { tenant }, search: { days: d } })}
        />
      </Flex>
      <Text className="muted">What was decided, by whom, and the last digest.</Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The decisions could not be read.</Text>}
      {data?.digest && (
        <Card>
          <Text size="1" className="muted">
            Snapshot from {when(data.digest.at)}. What waits for you now is on Overview.
          </Text>
          <Digest text={data.digest.text} />
        </Card>
      )}
      {data && data.decisions.length === 0 && <Text className="muted">No decisions in this period.</Text>}
      <ul className="timeline">
        {data?.decisions.map((d) => (
          <li key={`${d.at}-${d.task.id}-${d.what}`}>
            <span className="muted">{when(d.at)}</span> <strong>{d.who}</strong> {d.what}: {words(d.from)} →{" "}
            {words(d.to)}{" "}
            <Link to="/t/$tenant/tasks/$task" params={{ tenant, task: String(d.task.id) }}>
              #{d.task.id} {d.task.title}
            </Link>
            {d.link && (
              <>
                {" "}
                <a href={d.link} target="_blank" rel="noreferrer noopener">
                  pull request
                </a>
              </>
            )}
          </li>
        ))}
      </ul>
    </Flex>
  );
}
