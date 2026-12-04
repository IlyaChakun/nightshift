import { Badge, Card, Flex, Heading, Text } from "@radix-ui/themes";
import Markdown from "react-markdown";
import { $api } from "../api";

export function Agents() {
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/agents");
  return (
    <Flex direction="column" gap="4">
      <Heading as="h1" size="6">
        Agents
      </Heading>
      <Text className="muted">
        Each role with its model, limits, skills and the prompt it runs with, as of the running version.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The agents could not be read.</Text>}
      {data?.agents.map((a) => (
        <Card key={a.name}>
          <Heading as="h2" size="4" mb="2">
            {a.name}
          </Heading>
          <Flex gap="2" wrap="wrap" align="center" mb="2">
            <Badge color="gray" highContrast>
              {a.access === "worktree" ? "can change files" : "read only"}
            </Badge>
            {Object.entries(a.model).map(([harness, model]) => (
              <Badge key={harness} color="gray" highContrast>
                {harness}: {model}
              </Badge>
            ))}
            {Object.keys(a.model).length === 0 && (
              <Badge color="gray" highContrast>
                model: the provider's default
              </Badge>
            )}
            {a.effort && (
              <Badge color="gray" highContrast>
                effort {a.effort}
              </Badge>
            )}
            <Text size="2" className="muted">
              up to {a.limits.minutes} min and {a.limits.tokens.toLocaleString()} tokens a run
            </Text>
          </Flex>
          {a.skills.length > 0 && (
            <Text as="p" size="2" mb="2">
              Skills: {a.skills.join(", ")}
            </Text>
          )}
          <details>
            <summary>Prompt</summary>
            <div className="prompt">
              <Markdown>{a.prompt}</Markdown>
            </div>
          </details>
        </Card>
      ))}
    </Flex>
  );
}
