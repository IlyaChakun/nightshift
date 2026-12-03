import { Badge, Card, Flex, Heading, Text } from "@radix-ui/themes";
import { $api } from "../api";

/** A repository is "host/owner/name" or "owner/name" (GitHub). */
export function repoUrl(repo: string): string {
  const host = repo.split("/")[0] ?? "";
  return host.includes(".") ? `https://${repo}` : `https://github.com/${repo}`;
}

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
                <a href={repoUrl(r)} target="_blank" rel="noreferrer noopener">
                  open repository
                </a>
              </li>
            ))}
          </ul>
        </Card>
      ))}
    </Flex>
  );
}
