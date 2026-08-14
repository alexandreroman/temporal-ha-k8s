# Demo application design

A companion application that makes Temporal's namespace failover
visible: that the service is not interrupted for the app, and that
the switch is transparent for workers.

It is deployed **outside** the Kubernetes clusters, with Docker
Compose, and reads everything from Temporal's public API.

## Goals

- Show a namespace failover as it happens, planned and unplanned.
- Show that a planned failover costs the app nothing.
- Show that workers are never redirected: one worker per cluster,
  the standby one polls and is handed nothing.

## Non-goals

- Production readiness. The clusters themselves are already
  labelled test-and-development only.
- Driving the failover. The screen is read-only; promotion stays
  in `task failover`.
- Any privileged channel. Nothing on screen may come from a side
  channel the viewer could not reproduce with the `temporal` CLI.

## Topology

Five containers in `app/compose.yaml`, all attached to the
existing `temporal-xdc` network as `external: true`:

| Service      | Role                                | Talks to               |
| ------------ | ----------------------------------- | ---------------------- |
| `traefik`    | routes HTTP to a healthy frontend   | the two frontends      |
| `frontend-a` | UI + API, pinned to cluster-a       | `10.99.0.101:30723`    |
| `frontend-b` | UI + API, pinned to cluster-b       | `10.99.0.111:30723`    |
| `worker-a`   | worker, pinned to cluster-a         | `10.99.0.101:30723`    |
| `worker-b`   | worker, pinned to cluster-b         | `10.99.0.111:30723`    |

Each component holds exactly one Temporal connection, to its own
cluster. `30723` is the NodePort of the *client* path, served by
Traefik inside the cluster; `30733` stays reserved for
replication.

Only HTTP crosses the load balancer. No Temporal gRPC traffic is
balanced, which is what makes the topology sound: task tokens,
task-queue polls and sticky queues are all cluster-bound, and a
balancer in front of a Temporal frontend would break them.

## The workflow is the data source

`HeartbeatWorkflow` is a single durable execution, workflow ID
`heartbeat`. It loops: run `TickActivity`, which sleeps one
second, then increment a counter held in workflow state. It calls
continue-as-new periodically to bound its history.

The counter and the recent ticks are read back with
`QueryWorkflow`. That choice is deliberate: **queries are
forwarded** to the active cluster, so both frontends answer the
same thing. History reads are not forwarded, which is why they
serve a different purpose below.

One tick exists only if a worker was handed the activity. A
missing tick is therefore a real gap in service, drawn as a gap
rather than inferred.

Both frontends start the workflow at boot with
`WorkflowIDConflictPolicy: USE_EXISTING`, so neither has to know
whether the other got there first.

## What the screen shows, and where each field comes from

Every field is reachable by a third party from the public API.

| Field                       | Source                                            |
| --------------------------- | ------------------------------------------------- |
| Active cluster, roles        | `DescribeNamespace.replication_config`             |
| Failover version             | `DescribeNamespace.failover_version`               |
| Failover markers, timestamps | `DescribeNamespace.failover_history`               |
| Peer link state              | `OperatorService.ListClusters`                     |
| Tick counter, recent ticks   | `QueryWorkflow` on `heartbeat`                     |
| Which cluster ran a tick     | `HistoryEvent.version`, resolved with `GetClusterInfo` |
| History freshness            | `GetWorkflowExecutionHistory`, `now - event_time`  |
| Poller presence              | `DescribeTaskQueue{report_stats}.pollers[]`        |
| Client call outcome          | the frontend's own `QueryWorkflow` result and latency |

`HistoryEvent.version` maps to a cluster through
`version % failover_version_increment == initial_failover_version`,
both constants coming from `GetClusterInfo`.

No API reports replication lag, so the screen does not claim one.
It reports history freshness, measured the way any observer would
measure it.

## Reading the peer

Read APIs are never forwarded, so a frontend only sees its own
cluster's task queue. To fill the other card it fetches the peer
frontend's `/api/state` over HTTP — application to application,
not Temporal gRPC, so the one-connection rule holds.

When the peer does not answer, the card says the poller is
invisible from here. It never says the worker is gone: that is
not a thing the frontend can know.

## Health check

`/healthz` answers on the predicate **"my cluster is the active
one"**, so Traefik serves exactly one instance at a time:

1. The local Temporal API does not answer → 503.
2. `active_cluster_name` is this cluster → 200.
3. Otherwise, ask the peer's `/healthz` with a short timeout.
   If it answers 200, return 503. If it does not, return 200.

Step 3 exists because of the unplanned case: the active cluster
is gone, so no instance can claim to be active, and without it
both would report 503 and the UI would answer 503 at the one
moment worth watching. The survivor takes the traffic instead.

This makes the **UI** available, not the **service**: with the
active cluster down, writes still fail until a promotion. The
README must say so plainly.

## API

`GET /api/state` returns the whole snapshot; the page polls it
once a second. Polling rather than SSE keeps both sides simple,
and a missed poll is not a broken stream.

The page keeps the last good snapshot on a failed poll and shows
a reconnecting state with the age of what it displays. Blanking
the screen during the failover would hide the very moment the
demo exists to show.

`GET /healthz` is the Traefik probe, checked every second with a
500 ms timeout. Traefik has no failure-threshold setting, so one
failed probe removes a server from rotation; the switch is
therefore observed in about 1.5 s.

## Interface

Dark theme aligned with temporal.io: surface `#141414`, cluster-a
violet `#b664ff`, cluster-b `#12a56f` — a pair validated for
colour-vision deficiency against that surface. Body text uses ink
tokens only; colour carries cluster identity and nothing else.

Three panels:

1. **The ribbon.** One bar per second, coloured by the cluster
   that executed that tick, with failover markers on the time
   axis. The headline is the longest gap between two ticks.
2. **Two cluster cards.** Role, failover version, history
   freshness, peer link, measured client-call outcome, and the
   worker's poller state.
3. **The durable execution.** The recent ticks, with a separator
   where a failover landed, and re-executed ticks marked as such.

A line under the title reports which instance Traefik is serving,
which cluster it reads, and the age of the data.

Tailwind v4, built by its standalone binary at image build time.
Assets are embedded with `embed.FS` so the frontend ships as one
binary. The page must stay responsive down to a phone.

## Testing

- Workflow and activity with the Go SDK test environment.
- Snapshot assembly and the health-check decision as unit tests,
  including the both-clusters-down case.
- An end-to-end smoke target that requires both clusters running.

Replication itself is never simulated; a fake would prove
nothing.

## Layout

```text
app/
  compose.yaml
  Dockerfile
  cmd/frontend/
  cmd/worker/
  internal/temporalx/    connection, per-cluster reads
  internal/state/        snapshot assembly
  internal/web/          handlers, templates, embed
  web/                   Tailwind source, assets
taskfiles/demo.yml       task demo-up / demo-down
```

`app/` becomes a fourth top-level module beside `bootstrap/`,
`deploy/` and `taskfiles/`.

## Operational notes

`task down` removes the `temporal-xdc` network, which fails while
Compose containers are still attached. `task demo-down` must run
first, and both the README and the task description have to say
so.
