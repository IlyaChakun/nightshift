import { Badge, Card, Flex, Heading, Text, TextField } from "@radix-ui/themes";
import { useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { $api } from "../api";
import { when } from "../format";

type Note = { title: string; text: string; at: string; unverified: boolean };

function Notes({ title, hint, notes }: { title: string; hint: string; notes: Note[] }) {
  return (
    <section aria-label={title}>
      <Heading as="h2" size="4" mb="1">
        {title}
      </Heading>
      <Text as="p" size="2" className="muted" mb="2">
        {hint}
      </Text>
      {notes.length === 0 ? (
        <Text className="muted">None yet.</Text>
      ) : (
        <Flex direction="column" gap="2">
          {notes.map((n, i) => (
            // biome-ignore lint/suspicious/noArrayIndexKey: two notes can share a title and a time
            <Card key={`${n.at}-${n.title}-${i}`}>
              <Flex gap="2" align="center" wrap="wrap">
                <Text weight="medium">{n.title}</Text>
                {n.unverified && (
                  <Badge color="amber" highContrast>
                    unverified
                  </Badge>
                )}
                <Text size="1" className="muted">
                  {when(n.at)}
                </Text>
              </Flex>
              <Text as="p" size="2" className="clip">
                {n.text}
              </Text>
            </Card>
          ))}
        </Flex>
      )}
    </section>
  );
}

export function Memory() {
  const { tenant } = useParams({ from: "/t/$tenant/memory" });
  const { q } = useSearch({ from: "/t/$tenant/memory" });
  const navigate = useNavigate();
  const [draft, setDraft] = useState(q ?? "");
  // The box follows the URL: the nav link, back and forward change q without remounting.
  useEffect(() => setDraft(q ?? ""), [q]);
  const memory = $api.useQuery("get", "/api/v1/tenants/{tenant}/memory", { params: { path: { tenant } } });
  const hits = $api.useQuery(
    "get",
    "/api/v1/tenants/{tenant}/search",
    { params: { path: { tenant }, query: { q: q ?? "" } } },
    { enabled: !!q },
  );
  const m = memory.data;
  return (
    <Flex direction="column" gap="5">
      <Heading as="h1" size="6">
        Memory
      </Heading>
      <Text className="muted">
        What the factory keeps about this project, and a search of its earlier work.
      </Text>
      <TextField.Root
        type="search"
        aria-label="Search earlier work"
        placeholder="Search earlier work, then press Enter"
        value={draft}
        maxLength={200}
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !e.nativeEvent.isComposing) {
            navigate({
              to: "/t/$tenant/memory",
              params: { tenant },
              search: { q: draft.trim() || undefined },
            });
          }
        }}
      />
      {q && (
        <section aria-label="Search results">
          <Heading as="h2" size="4" mb="2">
            Results for “{q}”
          </Heading>
          {hits.isPending && <Text>Searching…</Text>}
          {hits.error && <Text color="red">The search failed.</Text>}
          {hits.data && hits.data.hits.length === 0 && <Text className="muted">Nothing found.</Text>}
          <Flex direction="column" gap="2">
            {hits.data?.hits.map((h, i) => (
              // biome-ignore lint/suspicious/noArrayIndexKey: a task outcome and a lesson can share a title and a time
              <Card key={`${h.at}-${h.title}-${i}`}>
                <Flex gap="2" align="center" wrap="wrap">
                  <Text weight="medium">{h.title}</Text>
                  <Badge color="gray" highContrast>
                    {h.kind.replaceAll("_", " ")}
                  </Badge>
                  {h.unverified && (
                    <Badge color="amber" highContrast>
                      unverified
                    </Badge>
                  )}
                </Flex>
                <Text as="p" size="2" className="clip">
                  {h.quote}
                </Text>
              </Card>
            ))}
          </Flex>
        </section>
      )}
      {memory.isPending && <Text>Loading…</Text>}
      {memory.error && <Text color="red">The memory could not be read.</Text>}
      {m && (
        <>
          <section aria-label="Facts">
            <Heading as="h2" size="4" mb="2">
              Facts
            </Heading>
            {m.facts.length === 0 ? (
              <Text className="muted">None yet.</Text>
            ) : (
              <ul className="timeline">
                {m.facts.map((f, i) => (
                  // biome-ignore lint/suspicious/noArrayIndexKey: two facts can read the same
                  <li key={`${f.text}-${i}`}>
                    {f.text} <span className="muted">· {f.source}</span>
                    {f.expires && <span className="muted"> · until {when(f.expires)}</span>}
                  </li>
                ))}
              </ul>
            )}
          </section>
          <Notes title="Task outcomes" hint="How finished tasks ended." notes={m.outcomes} />
          <Notes title="Agent notes" hint="Written by agents; no person has checked them." notes={m.notes} />
          <Notes
            title="Factory lessons"
            hint="What the factory learned from its own runs."
            notes={m.lessons}
          />
        </>
      )}
    </Flex>
  );
}
