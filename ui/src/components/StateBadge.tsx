import { Badge } from "@radix-ui/themes";
import { $api } from "../api";
import { words } from "../format";

type Group = "working" | "waiting" | "ended" | "idle";
const colors: Record<Group, "blue" | "amber" | "green" | "gray"> = {
  working: "blue",
  waiting: "amber",
  ended: "green",
  idle: "gray",
};

/** The group of every state, from the flow route; the app keeps no list of its own. */
export function useGroups(): Record<string, Group> {
  const { data } = $api.useQuery("get", "/api/v1/flow");
  const out: Record<string, Group> = {};
  for (const s of data?.states ?? []) out[s.name] = s.group;
  return out;
}

/** A task's state; a merged task whose revision waits for a Promote reads as waiting, not released. */
export function StateBadge({ state, waits }: { state: string; waits?: string }) {
  const groups = useGroups();
  if (waits) {
    return (
      <Badge color={colors.waiting} highContrast>
        merged, waits for {waits}
      </Badge>
    );
  }
  const group = groups[state] ?? "idle";
  return (
    <Badge color={colors[group]} highContrast>
      {words(state)}
    </Badge>
  );
}
