import { Badge, Button, Card, Flex, Grid, Heading, Text, TextArea, TextField } from "@radix-ui/themes";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { type FormEvent, useEffect, useRef, useState } from "react";
import { $api } from "../api";
import type { components } from "../api.gen";
import { Digest } from "../components/Digest";
import { StateBadge } from "../components/StateBadge";
import { DoorError, door, signIn } from "../door";
import { ago, when } from "../format";

type Entry = components["schemas"]["ChatThread"]["entries"][number];

/** The Chat screen (ADR 0039): the tenant's channel of tasks and the open task's conversation. */
export function Chat() {
  const { tenant } = useParams({ from: "/t/$tenant/chat" });
  const { task } = useSearch({ from: "/t/$tenant/chat" });
  const navigate = useNavigate();
  const client = useQueryClient();
  const [signedOut, setSignedOut] = useState(false);
  const channel = $api.useQuery(
    "get",
    "/api/v1/tenants/{tenant}/chat",
    { params: { path: { tenant } } },
    {
      refetchInterval: 5_000,
    },
  );
  const refresh = () => client.invalidateQueries();
  const waiting = channel.data?.threads.filter((th) => th.waiting).length;
  useNotifyWhenMoreWait(tenant, waiting);

  // run sends one write. A 401 shows the sign-in and fails the write with a note, so the composer
  // keeps the text and the owner sends it again once signed in.
  const run = async (write: () => Promise<void>) => {
    try {
      await write();
    } catch (e) {
      if (e instanceof DoorError && e.status === 401) {
        setSignedOut(true);
        throw new DoorError(401, "Sign in above, then send it again.");
      }
      throw e;
    } finally {
      await refresh();
    }
  };

  const addTask = (text: string) =>
    run(async () => {
      const r = await door<{ task: number }>(`/door/v1/tenants/${encodeURIComponent(tenant)}/tasks`, {
        text,
      });
      if (r) navigate({ to: "/t/$tenant/chat", params: { tenant }, search: { task: r.task } });
    });

  return (
    <Flex direction="column" gap="4">
      <Heading as="h1" size="6">
        Chat · {tenant}
      </Heading>
      <Text className="muted">Give Lead a task and follow each task's conversation.</Text>
      {signedOut && <SignInCard onDone={() => setSignedOut(false)} />}
      <Grid columns={{ initial: "1", md: "300px 1fr" }} gap="4">
        <section aria-labelledby="threads">
          <Heading as="h2" id="threads" size="4" mb="2">
            Tasks
          </Heading>
          {channel.isPending && <Text>Loading…</Text>}
          {channel.error && <Text color="red">The channel could not be read.</Text>}
          {channel.data?.write && (
            <Composer label="New task for Lead" action="Send to Lead" onSend={addTask} />
          )}
          {channel.data && !channel.data.write && (
            <Text as="p" size="1" className="muted">
              Writing is off for {tenant}: set <code>web: {"{ write: true }"}</code> in its tenant.yaml.
            </Text>
          )}
          {channel.data && channel.data.threads.length === 0 && <Text className="muted">No tasks yet.</Text>}
          <ul className="threads">
            {channel.data?.threads.map((th) => (
              <li key={th.task.id} aria-current={th.task.id === task ? "true" : undefined}>
                <Link to="/t/$tenant/chat" params={{ tenant }} search={{ task: th.task.id }}>
                  #{th.task.id} {th.task.title}
                </Link>
                <Flex gap="2" align="center" wrap="wrap">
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
          {channel.data && channel.data.messages.length > 0 && (
            <section aria-labelledby="own">
              <Heading as="h3" id="own" size="3" mt="3" mb="1">
                From Nightshift
              </Heading>
              <ol className="messages">
                {channel.data.messages.map((m) => (
                  <li key={m.key} className="message factory">
                    <Text size="1" className="muted">
                      {when(m.at)}
                    </Text>
                    <Digest text={m.text} />
                  </li>
                ))}
              </ol>
            </section>
          )}
        </section>
        {task ? (
          <Thread tenant={tenant} task={task} run={run} />
        ) : (
          <Text className="muted">Pick a task to read its conversation.</Text>
        )}
      </Grid>
    </Flex>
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
      mt="2"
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
  if (isPending) return <Text>Loading…</Text>;
  if (error || !data) return <Text color="red">The conversation could not be read.</Text>;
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
    <section aria-labelledby="thread">
      <Flex justify="between" align="center" gap="3" wrap="wrap" mb="2">
        <Heading as="h2" id="thread" size="4">
          #{data.task.id} {data.task.title}
        </Heading>
        <Flex gap="3" align="center">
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
      <ol className="messages">
        {data.entries.map((e) => (
          <Message key={e.key} e={e} decide={data.write ? decide : undefined} />
        ))}
      </ol>
      {data.write && data.open && <Composer label="Reply to Lead" action="Reply" onSend={reply} />}
      {!data.open && (
        <Text as="p" size="1" className="muted">
          This task is finished and reads no more messages; give Lead a new task instead.
        </Text>
      )}
    </section>
  );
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
    <li className={`message ${e.who}`}>
      <Text size="1" className="muted">
        <strong>{who[e.who]}</strong> · {when(e.at)}
        {e.source && ` · via ${e.source}`}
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
}: {
  label: string;
  action: string;
  onSend: (text: string) => Promise<void>;
}) {
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState("");
  const submit = async (ev: FormEvent) => {
    ev.preventDefault();
    if (text.trim() === "") return;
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
  return (
    <form onSubmit={submit} aria-label={label} className="composer">
      <TextArea
        aria-label={label}
        placeholder={label}
        value={text}
        onChange={(e) => setText(e.target.value)}
      />
      <Flex gap="3" align="center" mt="2" wrap="wrap">
        <Button type="submit" disabled={busy}>
          {action}
        </Button>
        {refused && (
          <Text size="2" color="red" role="alert">
            {refused}
          </Text>
        )}
      </Flex>
    </form>
  );
}

function SignInCard({ onDone }: { onDone: () => void }) {
  const [token, setToken] = useState("");
  const [refused, setRefused] = useState("");
  const submit = async (ev: FormEvent) => {
    ev.preventDefault();
    try {
      await signIn(token.trim());
      onDone();
    } catch (e) {
      setRefused(e instanceof DoorError && e.status === 401 ? "That token is wrong." : String(e));
    }
  };
  return (
    <Card>
      <form onSubmit={submit} aria-label="Sign in to write">
        <Text as="p" size="2" mb="2">
          Sign in to write: paste the door token from <code>deploy/secrets/ui_door_token</code>. The sign-in
          lasts 12 hours or until Nightshift restarts.
        </Text>
        <Flex gap="3" align="center" wrap="wrap">
          <TextField.Root
            type="password"
            aria-label="Door token"
            value={token}
            onChange={(e) => setToken(e.target.value)}
          />
          <Button type="submit">Sign in</Button>
          {refused && (
            <Text size="2" color="red" role="alert">
              {refused}
            </Text>
          )}
        </Flex>
      </form>
    </Card>
  );
}
