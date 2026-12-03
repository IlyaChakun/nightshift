import { Badge, Flex, Heading, Table, Text } from "@radix-ui/themes";
import { $api } from "../api";

export function Rules() {
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/rules");
  return (
    <Flex direction="column" gap="5">
      <Heading as="h1" size="6">
        Rules
      </Heading>
      <Text className="muted">
        The standards cards agents follow, per language, and how often each raised a finding
        {data ? ` in the last ${data.days} days` : ""}.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The rules could not be read.</Text>}
      {data?.stacks.map((s) => (
        <section key={s.stack} aria-label={s.stack}>
          <Heading as="h2" size="4" mb="2">
            {s.stack === "all" ? "Every project" : s.stack}
          </Heading>
          <Table.Root>
            <Table.Header>
              <Table.Row>
                <Table.ColumnHeaderCell>Rule</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell>Enforced by</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell>Severity</Table.ColumnHeaderCell>
                <Table.ColumnHeaderCell justify="end">Findings</Table.ColumnHeaderCell>
              </Table.Row>
            </Table.Header>
            <Table.Body>
              {s.cards.map((c) => (
                <Table.Row key={c.id}>
                  <Table.RowHeaderCell>{c.title}</Table.RowHeaderCell>
                  <Table.Cell>{c.enforcement}</Table.Cell>
                  <Table.Cell>
                    <Badge color={c.severity === "block" ? "red" : "gray"} highContrast>
                      {c.severity}
                    </Badge>
                  </Table.Cell>
                  <Table.Cell justify="end">{c.findings}</Table.Cell>
                </Table.Row>
              ))}
            </Table.Body>
          </Table.Root>
        </section>
      ))}
      {data && data.other.length > 0 && (
        <section aria-label="Rules without a card">
          <Heading as="h2" size="4" mb="1">
            Rules without a card
          </Heading>
          <Text as="p" size="2" className="muted" mb="2">
            These raised findings but no standards card describes them.
          </Text>
          <ul className="timeline">
            {data.other.map((o) => (
              <li key={o.rule}>
                {o.rule} <span className="muted">· {o.findings} findings</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </Flex>
  );
}
