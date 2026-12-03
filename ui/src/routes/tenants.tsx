import { Badge, Card, Flex, Heading, Text } from "@radix-ui/themes";
import { $api } from "../api";

// Repositories that keep the factory's plan files; others simply have no such pages.
const docs = [
  { path: "docs/plan.md", label: "plan" },
  { path: "docs/status.md", label: "status" },
  { path: "docs/live-checks", label: "live checks" },
];

export function Tenants() {
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tenants");
  return (
    <Flex direction="column" gap="4">
      <Heading as="h1" size="6">
        Tenants
      </Heading>
      <Text className="muted">
        The projects this instance works on: their repositories, how work is merged, and which doors are open.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The tenants could not be read.</Text>}
      {data?.tenants.map((t) => (
        <Card key={t.name}>
          <Heading as="h2" size="4" mb="2">
            {t.name}
          </Heading>
          <Flex gap="2" wrap="wrap" align="center" mb="2">
            <Badge color="gray" highContrast>
              {t.profile === "solo" ? "merges itself" : "hands pull requests to people"}
            </Badge>
            <Badge color="gray" highContrast>
              review: {t.review.mode}
              {t.review.sample ? ` (${Math.round(t.review.sample * 100)}%)` : ""}
            </Badge>
            <Badge color="gray" highContrast>
              MCP door {t.door.remote ? "open" : "closed"}
            </Badge>
            {t.chat && (
              <Badge color="gray" highContrast>
                chat: {t.chat}
              </Badge>
            )}
            {t.tracker && (
              <Badge color="gray" highContrast>
                tracker: {t.tracker}
              </Badge>
            )}
          </Flex>
          {t.door.tools_off.length > 0 && (
            <Text as="p" size="2" mb="2">
              Tools switched off: {t.door.tools_off.join(", ")}
            </Text>
          )}
          <ul className="timeline">
            {t.repos.map((r) => (
              <li key={r}>
                <strong>{r}</strong>{" "}
                {docs.map((d, i) => (
                  <span key={d.path}>
                    {i > 0 && " · "}
                    <a
                      href={`https://github.com/${r}/blob/HEAD/${d.path}`}
                      target="_blank"
                      rel="noreferrer noopener"
                    >
                      {d.label}
                    </a>
                  </span>
                ))}
              </li>
            ))}
          </ul>
          <Text size="1" className="muted">
            The plan, status and live-check links open the repository on GitHub, where it keeps them.
          </Text>
        </Card>
      ))}
    </Flex>
  );
}
