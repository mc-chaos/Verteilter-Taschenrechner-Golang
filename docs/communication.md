# Communication and Handover

[README](../README.md) → [docs/index.md](index.md) → **communication.md**

Agent bus, context usage and handover on context loss.

## 1. Agent bus

The agent bus is the shared store for messages between the orchestrator
sessions (workroot and projects) and for exchanging documents. It is
asynchronous: a message waits until the target session reads it. It connects
projects and the workroot without a session having to be started in another
or a human having to pass things along.

A message with the subject "Ping" is always answered with the subject "Pong",
including a short confirmation that the bus is reachable. A "Pong" is not
answered: the round trip ends with the Pong. The orchestrator checks the bus
at the start of each round and before the end of the round with `bus_recv`
and handles new messages.

### Using the bus sparingly

Messages stay short: the recipient reads only subject and core and replies
briefly. Large content does not belong in the message but as a document in
the repository; the message only points to the path. Bus documents created
via `bus_put_doc` live in `.bus/` as runtime state and are not versioned; for
durable content, the repository is the store. Broadcasts reach all sessions
and occupy all mailboxes, so they are used rarely. The binding rule is in
[AGENTS.md](../AGENTS.md) section 0, subsection "Kontext sparsam halten".

### Message to the human

The human is reachable via `bus_send` with `to: "Mensch"`. The message lands
in `.bus/inbox/Mensch/` and additionally as an **ntfy notification on the
phone**.

- **Ticket ID is mandatory**, in the `subject` or in the `text` (e.g.
  "TASK-12: Question about …"), and for `kind: task` or `kind: event`
  additionally in the `task` field.
- Formulate **short and decidable**.
- **No secrets** – the notification leaves the machine.

Only messages to "Mensch" are delivered; broadcasts (`to: "*"`) and normal
project messages do not trigger a notification.

### Council

When the orchestrator faces a question that the human would otherwise have
to answer, it can consult the other bus sessions as a Council instead of
asking the human. The broadcast goes via `bus_send` with `to: "*"`,
`kind: message`; there is no separate broadcast tool. Delivery happens via
`inbox/_all/` and the sender's own mailbox; the sender skips its own
broadcast. Replies go individually into the questioner's mailbox, with the
subject `Re: Council <question ID>: ja|nein|enthaltung`. Broadcasts occupy
all mailboxes, so they are used sparingly. The binding rule is in
[AGENTS.md](../AGENTS.md) section 4; only the bus mechanism is described
here.

### Bus automation `Bus-Poll`

Where the automation tool is available, one automation `Bus-Poll` is created
per project (interval 15 minutes). It runs a code action that polls the bus
and only sends a prompt into the session when there are new messages:

```js
const r = await tools.bus.bus_recv({});
const messages = r.messages ?? [];
if (messages.length === 0) return;
return { send: { prompt: "Der Agent-Bus hat neue Nachrichten (JSON):\n" + JSON.stringify(messages, null, 2) + "\n\nBitte im Kontext bearbeiten und bei Bedarf mit bus_send antworten." } };
```

Prompt to create it: "Create the automation `Bus-Poll` in the current project
if it is missing (check `automation.list`): trigger every 15 minutes, action
Code Mode with exactly the script from `docs/communication.md`. Automations
are runtime state of the session and are not copied with the project."

## 2. Context and handover

- After every epic and every milestone, the orchestrator runs `compact`.
- It estimates its own context usage; at the limit it does not keep working
  but writes the handover.
- The handover is `docs/uebergabe.md`, not chat text: state per task, next
  steps, open decisions, known pitfalls, verifying commands.
- It explicitly reports that it is handing over and stops working.

Back reference: [AGENTS.md](../AGENTS.md).
