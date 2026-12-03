import { Badge, Flex, Heading, Table, Text } from "@radix-ui/themes";
import { $api } from "../api";

export function Tools() {
  const { data, error, isPending } = $api.useQuery("get", "/api/v1/tools");
  return (
    <Flex direction="column" gap="5">
      <Heading as="h1" size="6">
        Tools
      </Heading>
      <Text className="muted">
        What the MCP door offers, which tools only read and which take a decision, and what each role reaches.
      </Text>
      {isPending && <Text>Loading…</Text>}
      {error && <Text color="red">The tools could not be read.</Text>}
      {data && (
        <>
          <section aria-label="Door tools">
            <Heading as="h2" size="4" mb="2">
              The door's tools
            </Heading>
            <Table.Root>
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeaderCell>Tool</Table.ColumnHeaderCell>
                  <Table.ColumnHeaderCell>Kind</Table.ColumnHeaderCell>
                  <Table.ColumnHeaderCell>Switched off for</Table.ColumnHeaderCell>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {data.tools.map((t) => (
                  <Table.Row key={t.name}>
                    <Table.RowHeaderCell>{t.name}</Table.RowHeaderCell>
                    <Table.Cell>
                      <Badge color={t.kind === "decision" ? "amber" : "gray"} highContrast>
                        {t.kind === "decision" ? "takes a decision" : "reads"}
                      </Badge>
                    </Table.Cell>
                    <Table.Cell>{t.off.length > 0 ? t.off.join(", ") : "nobody"}</Table.Cell>
                  </Table.Row>
                ))}
              </Table.Body>
            </Table.Root>
          </section>
          <section aria-label="What each role reaches">
            <Heading as="h2" size="4" mb="2">
              What each role reaches
            </Heading>
            <Table.Root>
              <Table.Header>
                <Table.Row>
                  <Table.ColumnHeaderCell>Role</Table.ColumnHeaderCell>
                  <Table.ColumnHeaderCell>Repository</Table.ColumnHeaderCell>
                  <Table.ColumnHeaderCell>Skills</Table.ColumnHeaderCell>
                </Table.Row>
              </Table.Header>
              <Table.Body>
                {data.roles.map((r) => (
                  <Table.Row key={r.name}>
                    <Table.RowHeaderCell>{r.name}</Table.RowHeaderCell>
                    <Table.Cell>{r.repository}</Table.Cell>
                    <Table.Cell>{r.skills.length > 0 ? r.skills.join(", ") : "none"}</Table.Cell>
                  </Table.Row>
                ))}
              </Table.Body>
            </Table.Root>
          </section>
        </>
      )}
    </Flex>
  );
}
