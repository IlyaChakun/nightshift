import { useEffect, useRef } from "react";
import { $api } from "../api";
import { words } from "../format";

const W = 104;
const GAP = 14;
const NODE_H = 28;
const TOP = 130;
// Moves into these states can come from almost anywhere; drawing them would bury the rest.
const SINKS = new Set(["canceled", "escalated", "rejected"]);

/**
 * The task flow as one row of states in flow order, forward moves as arcs above and moves back
 * as arcs below. States and moves come from the flow route, which derives them from the state
 * machine; nothing here lists a state. `path` marks where the task has been, `current` where it is.
 */
export function FlowGraph({ path = [], current }: { path?: string[]; current?: string }) {
  const { data } = $api.useQuery("get", "/api/v1/flow");
  const box = useRef<HTMLElement>(null);
  const at = data?.states.findIndex((s) => s.name === current) ?? -1;
  // The graph is wider than the page: start with the current state in view, not the first one.
  useEffect(() => {
    const el = box.current;
    if (el && at >= 0) el.scrollLeft = Math.max(0, (at + 0.5) * (W + GAP) - el.clientWidth / 2);
  }, [at]);
  if (!data) return null;
  const index = new Map(data.states.map((s, i) => [s.name, i]));
  const x = (i: number) => i * (W + GAP) + W / 2;
  const seen = new Set<string>();
  const arcs: { from: number; to: number }[] = [];
  for (const m of data.moves) {
    const from = index.get(m.from);
    const to = index.get(m.to);
    if (from === undefined || to === undefined || from === to || SINKS.has(m.to)) continue;
    const key = `${from}>${to}`;
    if (seen.has(key)) continue;
    seen.add(key);
    arcs.push({ from, to });
  }
  const visited = new Set(path);
  const taken = new Set(path.slice(1).map((to, i) => `${path[i]}>${to}`));
  const width = data.states.length * (W + GAP);
  const height = TOP * 2 + NODE_H;
  return (
    <section
      ref={box}
      className="flow"
      aria-label="Task flow diagram"
      // biome-ignore lint/a11y/noNoninteractiveTabindex: a sideways-scrolling area must take focus so the keyboard can scroll it (axe scrollable-region-focusable)
      tabIndex={0}
      style={{ overflowX: "auto" }}
    >
      <svg role="img" aria-label="Task flow" width={width} height={height} viewBox={`0 0 ${width} ${height}`}>
        <title>Task flow</title>
        {arcs.map(({ from, to }) => {
          const forward = to > from;
          const y = forward ? TOP : TOP + NODE_H;
          const lift = Math.min(TOP - 10, 12 + Math.abs(to - from) * 14) * (forward ? -1 : 1);
          const x1 = x(from);
          const x2 = x(to);
          const on = taken.has(`${data.states[from]?.name}>${data.states[to]?.name}`);
          return (
            <path
              key={`${from}>${to}`}
              d={`M${x1},${y} C${x1},${y + lift} ${x2},${y + lift} ${x2},${y}`}
              fill="none"
              stroke={on ? "var(--accent-9)" : "var(--gray-7)"}
              strokeWidth={on ? 2 : 1}
              opacity={on ? 1 : 0.4}
            />
          );
        })}
        {data.states.map((s, i) => {
          const isCurrent = s.name === current;
          const isVisited = visited.has(s.name);
          return (
            <g
              key={s.name}
              data-state={s.name}
              data-visited={isVisited}
              data-current={isCurrent}
              transform={`translate(${i * (W + GAP)},${TOP})`}
            >
              <rect
                width={W}
                height={NODE_H}
                rx={6}
                fill={isCurrent ? "var(--accent-9)" : isVisited ? "var(--accent-4)" : "var(--gray-2)"}
                stroke={isVisited ? "var(--accent-9)" : "var(--gray-7)"}
              />
              <text
                x={W / 2}
                y={NODE_H / 2 + 4}
                textAnchor="middle"
                fontSize={12}
                fill={isCurrent ? "var(--accent-contrast)" : "var(--gray-12)"}
              >
                {words(s.name)}
              </text>
            </g>
          );
        })}
      </svg>
      <p className="muted">
        Moves into canceled, escalated and rejected are left out: any step can end there.
      </p>
    </section>
  );
}
