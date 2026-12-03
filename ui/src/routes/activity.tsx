import { Button, Flex, Heading, Select, Text } from "@radix-ui/themes";
import { useInfiniteQuery } from "@tanstack/react-query";
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { fetchClient } from "../api";
import { when } from "../format";

type Group = "tasks" | "lead" | "jobs" | "memory";
const groups = [
  { value: "all", label: "Everything" },
  { value: "tasks", label: "Task moves" },
  { value: "lead", label: "Lead" },
  { value: "jobs", label: "Agent runs" },
  { value: "memory", label: "Memory" },
] as const;

/** `before` of a next link: the API gives the link, the app only reads the cursor from it. */
function cursor(next: string | undefined): number | undefined {
  if (!next) return undefined;
  const v = new URL(next, "http://x").searchParams.get("before");
  const n = Number(v);
  return Number.isFinite(n) && n > 0 ? n : undefined;
}

export function Activity() {
  const { tenant } = useParams({ from: "/t/$tenant/activity" });
  const { group } = useSearch({ from: "/t/$tenant/activity" });
  const navigate = useNavigate();
  const q = useInfiniteQuery({
    queryKey: ["activity", tenant, group],
    initialPageParam: undefined as number | undefined,
    queryFn: async ({ pageParam }) => {
      const { data, error } = await fetchClient.GET("/api/v1/tenants/{tenant}/activity", {
        params: { path: { tenant }, query: { before: pageParam, group } },
      });
      if (error || !data) throw new Error("activity");
      return data;
    },
    getNextPageParam: (last) => cursor(last.next),
  });
  const events = q.data?.pages.flatMap((p) => p.events) ?? [];
  return (
    <Flex direction="column" gap="4">
      <Flex justify="between" align="center" wrap="wrap" gap="3">
        <Heading as="h1" size="6">
          Activity
        </Heading>
        <Select.Root
          value={group ?? "all"}
          onValueChange={(g) =>
            navigate({
              to: "/t/$tenant/activity",
              params: { tenant },
              search: { group: g === "all" ? undefined : (g as Group) },
            })
          }
        >
          <Select.Trigger aria-label="Kind of event" />
          <Select.Content>
            {groups.map((g) => (
              <Select.Item key={g.value} value={g.value}>
                {g.label}
              </Select.Item>
            ))}
          </Select.Content>
        </Select.Root>
      </Flex>
      <Text className="muted">What happened in this tenant, newest first.</Text>
      {q.isPending && <Text>Loading…</Text>}
      {q.isError && <Text color="red">The activity could not be read.</Text>}
      {q.data && events.length === 0 && <Text className="muted">Nothing happened yet.</Text>}
      <ul className="timeline">
        {events.map((e, i) => (
          // biome-ignore lint/suspicious/noArrayIndexKey: events have no id on screen; the list only grows at the end
          <li key={`${e.at}-${e.who}-${i}`}>
            {e.task && e.task.id !== events[i - 1]?.task?.id && (
              <Text as="div" weight="medium">
                <Link to="/t/$tenant/tasks/$task" params={{ tenant, task: String(e.task.id) }}>
                  #{e.task.id} {e.task.title}
                </Link>
              </Text>
            )}
            {!e.task && events[i - 1]?.task && (
              <Text as="div" weight="medium" className="muted">
                Not about a task
              </Text>
            )}
            <span className="muted">{when(e.at)}</span> <strong>{e.who}</strong> {e.what}
          </li>
        ))}
      </ul>
      {q.hasNextPage && (
        <Button variant="soft" onClick={() => q.fetchNextPage()} disabled={q.isFetchingNextPage}>
          {q.isFetchingNextPage ? "Loading…" : "Older events"}
        </Button>
      )}
    </Flex>
  );
}
