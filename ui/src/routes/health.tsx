import { Flex, Heading, Text } from "@radix-ui/themes";
import { useParams } from "@tanstack/react-router";
import { $api } from "../api";
import { ago } from "../format";

export function Health() {
  const { tenant } = useParams({ from: "/t/$tenant/health" });
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tenants/{tenant}/health", {
    params: { path: { tenant } },
  });
  return (
    <Flex direction="column" gap="4">
      <Heading as="h1" size="6">
        Health
      </Heading>
      <Text className="muted">
        What the factory records about itself. This page calls no outside service, so a signal the book does
        not record says so.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The health could not be read.</Text>}
      <ul className="timeline">
        {data?.signals
          .filter((s) => s.recorded)
          .map((s) => (
            <li key={s.name}>
              <strong>{s.name}</strong> {s.text}
              {s.at && <span className="muted"> · {ago(s.at)}</span>}
            </li>
          ))}
      </ul>
      {data?.signals.some((s) => !s.recorded) && (
        <Text size="2" className="muted">
          Not recorded yet:{" "}
          {data.signals
            .filter((s) => !s.recorded)
            .map((s) => s.name)
            .join(", ")}
          .
        </Text>
      )}
    </Flex>
  );
}
