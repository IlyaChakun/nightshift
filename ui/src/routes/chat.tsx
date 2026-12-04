import { Badge, Button, Flex, Heading, Text, TextArea } from "@radix-ui/themes";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { type FormEvent, type KeyboardEvent, useEffect, useRef, useState } from "react";
import { $api } from "../api";
import type { components } from "../api.gen";
import { Digest } from "../components/Digest";
import { StateBadge } from "../components/StateBadge";
import { door } from "../door";
import { ago, when } from "../format";

type Entry = components["schemas"]["ChatThread"]["entries"][number];

/** The Chat screen (ADR 0039): the tenant's tasks on the left, the open task's conversation on the right. */
export function Chat() {
  const { tenant } = useParams({ from: "/t/$tenant/chat" });
  const { task } = useSearch({ from: "/t/$tenant/chat" });
  const navigate = useNavigate();
  const client = useQueryClient();
  const channel = $api.useQuery(
    "get",
    "/api/v1/tenants/{tenant}/chat",
    { params: { path: { tenant } } },
    {
      refetchInterval: 5_000,
    },
  );
  const waiting = channel.data?.threads.filter((th) => th.waiting).length;
  useNotifyWhenMoreWait(tenant, waiting);

  // run sends one write, then reads the channel and the thread again.
  const run = async (write: () => Promise<void>) => {
    try {
      await write();
    } finally {
      await client.invalidateQueries();
    }
  };

  const addTask = (text: string) =>
    run(async () => {
      const r = await door<{ task: number }>(`/door/v1/tenants/${encodeURIComponent(tenant)}/tasks`, {
        text,
      });
      if (r) navigate({ to: "/t/$tenant/chat", params: { tenant }, search: { task: r.task } });
    });

  const messages = channel.data?.messages ?? [];
  return (
    <div className="chat" data-open={task ? "thread" : "list"}>
      <section className="chat-side" aria-labelledby="threads">
        <div className="chat-side-head">
          <Heading as="h1" size="4">
            Chat · {tenant}
          </Heading>
          {channel.data?.write && (
            <Composer label="New task for Lead" action="Send to Lead" onSend={addTask} compact />
          )}
          {channel.data && !channel.data.write && (
            <Text as="p" size="1" className="muted">
              Writing is off for {tenant}: set <code>web: {"{ write: true }"}</code> in its tenant.yaml.
            </Text>
          )}
        </div>
        <div className="chat-side-list">
          <Link
            to="/t/$tenant/chat"
            params={{ tenant }}
            search={{}}
            className="chat-feed-link"
            activeOptions={{ exact: true, includeSearch: true }}
            data-on={task ? "false" : "true"}
          >
            <span className="avatar factory" aria-hidden="true">
              N
            </span>
            <span>From Nightshift</span>
            {messages.length > 0 && (
              <Badge color="gray" variant="soft" ml="auto">
                {messages.length}
              </Badge>
            )}
          </Link>
          <Heading as="h2" id="threads" size="1" className="chat-label">
            Tasks
          </Heading>
          {channel.isPending && <Text size="2">Loading…</Text>}
          {channel.error && (
            <Text size="2" color="red">
              The channel could not be read.
            </Text>
          )}
          {channel.data && channel.data.threads.length === 0 && (
            <Text as="p" size="2" className="muted">
              No tasks yet.
            </Text>
          )}
          <ul className="threads">
            {channel.data?.threads.map((th) => (
              <li key={th.task.id} aria-current={th.task.id === task ? "true" : undefined}>
                <Link to="/t/$tenant/chat" params={{ tenant }} search={{ task: th.task.id }}>
                  #{th.task.id} {th.task.title}
                </Link>
                <Flex gap="2" align="center" wrap="wrap" mt="1">
                  <StateBadge state={th.task.state} waits={th.task.waits} />
                  {th.waiting && (
                    <Badge color="amber" highContrast>
                      waits for you
                    </Badge>
                  )}
                  <Text size="1" className="muted">
                    {ago(th.last)}
                  </Text>
                </Flex>
              </li>
            ))}
          </ul>
          <NotifyButton />
        </div>
      </section>
      <div className="chat-main">
        {task ? (
          <Thread key={task} tenant={tenant} task={task} run={run} />
        ) : (
          <section className="chat-pane" aria-labelledby="own">
            <header className="chat-pane-head">
              <Heading as="h2" id="own" size="4">
                From Nightshift
              </Heading>
              <Text size="1" className="muted">
                Digests and notes for {tenant}. Pick a task on the left to read its conversation.
              </Text>
            </header>
            <ol className="messages">
              {messages.length === 0 && (
                <li className="empty muted">Nothing from Nightshift yet. Give Lead a task to start.</li>
              )}
              {messages.map((m) => (
                <Message key={m.key} e={m} />
              ))}
            </ol>
          </section>
        )}
      </div>
    </div>
  );
}

// useNotifyWhenMoreWait shows a browser notification when more cards wait than at the last read,
// while this tab is open and the owner allowed notifications; without the permission it does nothing.
function useNotifyWhenMoreWait(tenant: string, waiting: number | undefined) {
  // The count is kept per tenant: opening another tenant is not a new card.
  const last = useRef<{ tenant: string; waiting: number } | undefined>(undefined);
  useEffect(() => {
    if (waiting === undefined) return;
    const before = last.current?.tenant === tenant ? last.current.waiting : undefined;
    last.current = { tenant, waiting };
    if (before === undefined || waiting <= before) return;
    if (typeof Notification === "undefined" || Notification.permission !== "granted") return;
    new Notification(`Nightshift · ${tenant}`, { body: "A card waits for you in the Chat screen." });
  }, [tenant, waiting]);
}

function NotifyButton() {
  const [state, setState] = useState(
    typeof Notification === "undefined" ? "unsupported" : Notification.permission,
  );
  if (state !== "default") return null;
  return (
    <Button
      size="1"
      variant="soft"
      m="3"
      onClick={async () => setState(await Notification.requestPermission())}
    >
      Notify me when a card waits
    </Button>
  );
}

function Thread({
  tenant,
  task,
  run,
}: {
  tenant: string;
  task: number;
  run: (w: () => Promise<void>) => Promise<void>;
}) {
  // The open thread asks again every 2 seconds, and not while the tab is hidden.
  const { data, error, isPending } = $api.useQuery(
    "get",
    "/api/v1/tenants/{tenant}/chat/{task}",
    { params: { path: { tenant, task } } },
    { refetchInterval: 2_000 },
  );
  const end = useStickToBottom(data?.entries.length);
  if (isPending)
    return (
      <Text as="p" m="4">
        Loading…
      </Text>
    );
  if (error || !data)
    return (
      <Text as="p" m="4" color="red">
        The conversation could not be read.
      </Text>
    );
  const reply = (text: string) =>
    run(async () => {
      await door(`/door/v1/tenants/${encodeURIComponent(tenant)}/tasks/${task}/reply`, { text });
    });
  const decide = (action: string, card: number, note: string) =>
    run(async () => {
      await door(`/door/v1/tenants/${encodeURIComponent(tenant)}/tasks/${task}/decide`, {
        action,
        card,
        note,
      });
    });
  return (
    <section className="chat-pane" aria-labelledby="thread">
      <header className="chat-pane-head">
        <Link to="/t/$tenant/chat" params={{ tenant }} search={{}} className="chat-back">
          ← Tasks
        </Link>
        <Flex justify="between" align="center" gap="3" wrap="wrap">
          <Heading as="h2" id="thread" size="4">
            #{data.task.id} {data.task.title}
          </Heading>
          <Flex gap="3" align="center" wrap="wrap">
            <StateBadge state={data.task.state} waits={data.task.waits} />
            <Link to="/t/$tenant/tasks/$task" params={{ tenant, task: String(task) }}>
              details
            </Link>
            {data.pr_url && (
              <a href={data.pr_url} target="_blank" rel="noreferrer noopener">
                pull request
              </a>
            )}
          </Flex>
        </Flex>
      </header>
      <ol className="messages" ref={end}>
        {data.entries.map((e) => (
          <Message key={e.key} e={e} decide={data.write ? decide : undefined} />
        ))}
      </ol>
      <footer className="chat-pane-foot">
        {data.write && data.open && <Composer label="Reply to Lead" action="Reply" onSend={reply} />}
        {!data.open && data.task.waits && (
          <Text as="p" size="1" className="muted">
            The change is merged and waits for Promote or Hold before {data.task.waits} above. Lead reads no
            more messages here; give Lead a new task for anything else.
          </Text>
        )}
        {!data.open && !data.task.waits && (
          <Text as="p" size="1" className="muted">
            This task is finished and reads no more messages; give Lead a new task instead.
          </Text>
        )}
      </footer>
    </section>
  );
}

// useStickToBottom scrolls the list to its newest message when one arrives, unless the owner has
// scrolled up to read an older one.
function useStickToBottom(count: number | undefined) {
  const ref = useRef<HTMLOListElement>(null);
  const stuck = useRef(true);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const onScroll = () => {
      stuck.current = el.scrollHeight - el.scrollTop - el.clientHeight < 48;
    };
    el.addEventListener("scroll", onScroll);
    return () => el.removeEventListener("scroll", onScroll);
  });
  useEffect(() => {
    const el = ref.current;
    if (el && count !== undefined && stuck.current) el.scrollTop = el.scrollHeight;
  }, [count]);
  return ref;
}

const who: Record<Entry["who"], string> = { owner: "You", lead: "Lead", factory: "Nightshift" };

type Decide = (action: string, card: number, note: string) => Promise<void>;

// The buttons the chat door answers; edit and revisit need the owner's note, reject takes one.
const answered = new Set([
  "approve",
  "edit",
  "reject",
  "continue",
  "revisit",
  "cancel_task",
  "promote",
  "hold",
]);
const noteFor: Record<string, "required" | "optional"> = {
  edit: "required",
  revisit: "required",
  reject: "optional",
};

function Message({ e, decide }: { e: Entry; decide?: Decide }) {
  const card = e.card;
  const buttons =
    card?.waiting && decide && !card.production && card.buttons.every((b) => answered.has(b.action));
  return (
    <li className={`message ${e.who}${card?.waiting ? " waits" : ""}`}>
      <span className={`avatar ${e.who}`} aria-hidden="true">
        {who[e.who][0]}
      </span>
      <div className="message-body">
        <Text as="p" size="1" className="message-meta">
          <strong>{who[e.who]}</strong>{" "}
          <span className="muted">
            {when(e.at)}
            {e.source && ` · via ${e.source}`}
          </span>
        </Text>
        <Digest text={e.text} />
        {card?.waiting && card.buttons.length > 0 && buttons && decide && (
          <Buttons card={card} decide={decide} />
        )}
        {card?.waiting && card.buttons.length > 0 && !buttons && (
          <Text as="p" size="1">
            <Badge color="amber" highContrast>
              waits for you
            </Badge>{" "}
            {card.buttons.map((b) => b.label).join(", ")}: answer it in chat, the terminal or the MCP door
            {card.production ? " (a production environment is promoted only from chat for now)" : ""}.
          </Text>
        )}
        {card?.waiting && card.buttons.length === 0 && (
          <Text as="p" size="1">
            <Badge color="amber" highContrast>
              waits for you
            </Badge>{" "}
            Lead asks: reply below.
          </Text>
        )}
        {card?.decided && (
          <Text as="p" size="1" className="muted">
            No longer waits.
          </Text>
        )}
      </div>
    </li>
  );
}

function Buttons({ card, decide }: { card: NonNullable<Entry["card"]>; decide: Decide }) {
  const [open, setOpen] = useState<{ action: string; label: string } | null>(null);
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState("");
  const press = async (action: string, text: string) => {
    setBusy(true);
    setRefused("");
    try {
      await decide(action, card.version, text);
      setOpen(null);
      setNote("");
    } catch (err) {
      setRefused(err instanceof Error ? err.message : "The door refused it.");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div>
      <Flex gap="2" mt="2" wrap="wrap" align="center">
        <Badge color="amber" highContrast>
          waits for you
        </Badge>
        {card.buttons.map((b) => (
          <Button
            key={b.action}
            size="1"
            variant={
              b.action === "approve" || b.action === "promote" || b.action === "continue" ? "solid" : "soft"
            }
            disabled={busy}
            onClick={() => (noteFor[b.action] ? setOpen(b) : press(b.action, ""))}
          >
            {b.label}
          </Button>
        ))}
      </Flex>
      {open && (
        <form
          aria-label={`${open.label}: note for Lead`}
          className="composer"
          onSubmit={(ev) => {
            ev.preventDefault();
            press(open.action, note);
          }}
        >
          <TextArea
            aria-label={`${open.label}: note for Lead`}
            placeholder={noteFor[open.action] === "required" ? "What should Lead change?" : "Why (optional)"}
            value={note}
            onChange={(ev) => setNote(ev.target.value)}
          />
          <Flex gap="2" mt="2">
            <Button
              type="submit"
              size="1"
              disabled={busy || (noteFor[open.action] === "required" && note.trim() === "")}
            >
              Send {open.label}
            </Button>
            <Button type="button" size="1" variant="soft" color="gray" onClick={() => setOpen(null)}>
              Back
            </Button>
          </Flex>
        </form>
      )}
      {refused && (
        <Text as="p" size="2" color="red" role="alert">
          {refused}
        </Text>
      )}
    </div>
  );
}

function Composer({
  label,
  action,
  onSend,
  compact,
}: {
  label: string;
  action: string;
  onSend: (text: string) => Promise<void>;
  compact?: boolean;
}) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState("");
  const send = async () => {
    if (text.trim() === "" || busy) return;
    setBusy(true);
    setRefused("");
    try {
      await onSend(text);
      setText("");
    } catch (e) {
      setRefused(e instanceof Error ? e.message : "The door refused it.");
    } finally {
      setBusy(false);
    }
  };
  const submit = (ev: FormEvent) => {
    ev.preventDefault();
    send();
  };
  // Enter sends and Shift+Enter starts a new line, as in a chat app; the Enter that ends an IME
  // composition does not send (Safari reports it as key code 229, not as composing).
  const onKey = (ev: KeyboardEvent<HTMLTextAreaElement>) => {
    if (ev.nativeEvent.isComposing || ev.keyCode === 229) return;
    if (ev.key === "Enter" && !ev.shiftKey) {
      ev.preventDefault();
      send();
    }
  };
  return (
    <form onSubmit={submit} aria-label={label} className={compact ? "composer compact" : "composer"}>
      <TextArea
        aria-label={label}
        placeholder={compact ? "New task for Lead…" : "Reply to Lead…"}
        value={text}
        rows={compact ? 2 : 3}
        resize="vertical"
        onChange={(e) => setText(e.target.value)}
        onKeyDown={onKey}
      />
      <Flex gap="3" align="center" justify="between" mt="2" wrap="wrap">
        <Text size="1" className="muted">
          Enter sends · Shift+Enter for a new line
        </Text>
        <Button type="submit" size={compact ? "1" : "2"} disabled={busy || text.trim() === ""}>
          {action}
        </Button>
      </Flex>
      {refused && (
        <Text as="p" size="2" color="red" role="alert" mt="1">
          {refused}
        </Text>
      )}
    </form>
  );
}
