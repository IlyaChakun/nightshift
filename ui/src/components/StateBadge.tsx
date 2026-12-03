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

export function StateBadge({ state }: { state: string }) {
  const group = useGroups()[state] ?? "idle";
  return (
    <Badge color={colors[group]} highContrast>
      {words(state)}
    </Badge>
  );
}
