import { Badge, Button, Card, Flex, Grid, Heading, Text, TextArea, TextField } from "@radix-ui/themes";
import { useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useParams, useSearch } from "@tanstack/react-router";
import { type FormEvent, useState } from "react";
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
                  <StateBadge state={th.task.state} />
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
  return (
    <section aria-labelledby="thread">
      <Flex justify="between" align="center" gap="3" wrap="wrap" mb="2">
        <Heading as="h2" id="thread" size="4">
          #{data.task.id} {data.task.title}
        </Heading>
        <Flex gap="3" align="center">
          <StateBadge state={data.task.state} />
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
          <Message key={e.key} e={e} />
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

function Message({ e }: { e: Entry }) {
  return (
    <li className={`message ${e.who}`}>
      <Text size="1" className="muted">
        <strong>{who[e.who]}</strong> · {when(e.at)}
        {e.source && ` · via ${e.source}`}
      </Text>
      <Digest text={e.text} />
      {e.card?.waiting && e.card.buttons.length > 0 && (
        <Text as="p" size="1">
          <Badge color="amber" highContrast>
            waits for you
          </Badge>{" "}
          {e.card.buttons.map((b) => b.label).join(", ")}: answer it in chat, the terminal or the MCP door.
        </Text>
      )}
      {e.card?.waiting && e.card.buttons.length === 0 && (
        <Text as="p" size="1">
          <Badge color="amber" highContrast>
            waits for you
          </Badge>{" "}
          Lead asks: reply below.
        </Text>
      )}
      {e.card?.decided && (
        <Text as="p" size="1" className="muted">
          No longer waits.
        </Text>
      )}
    </li>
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
