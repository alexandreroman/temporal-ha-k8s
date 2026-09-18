---
name: Demo application
description: >-
  Two frontends and two workers on Docker Compose, one pair
  per Temporal cluster, behind Traefik
type: project
---

# Demo application

`app/` holds a Go application that shows a namespace
failover as it happens. Five containers in
`app/compose.yaml`, attached to the shared XDC network as
`external: true`:

| Service      | Role                            | Temporal address    |
| ------------ | ------------------------------- | ------------------- |
| `traefik`    | routes HTTP, published on 8080  | —                   |
| `frontend-a` | UI + API, reads cluster-a       | `10.99.0.101:30723` |
| `frontend-b` | UI + API, reads cluster-b       | `10.99.0.111:30723` |
| `worker-a`   | worker on cluster-a             | `10.99.0.101:30723` |
| `worker-b`   | worker on cluster-b             | `10.99.0.111:30723` |

`30723` is the NodePort of the client path; `30733` carries
replication and no client traffic.

Everything above that the host holds — the Compose project
name, the published port, the network and the two node
addresses — is interpolated in `app/compose.yaml`, with the
values a single stack on a machine uses as the defaults, and
is exported by `taskfiles/demo.yml` from the set the clusters
alongside it run on. The two image tags carry the project
name, because an image tag is host-global: two stacks sharing
one tag would each rebuild it from their own source and hand
the other whatever was built last. The defaults in the file
are what makes a bare `docker compose up` bring this stack up
on its own. See [Per-workspace isolation of everything the
host sees](project_per_workspace_isolation.md).

Each process holds exactly one Temporal connection, to its
own cluster. Workers expose nothing and receive nothing from
the frontends: a frontend learns what a worker is doing from
`DescribeTaskQueue`, and reads its peer's view over HTTP.

**Only HTTP crosses Traefik.** No Temporal gRPC is
load-balanced — task tokens, task-queue polls and sticky
queues are all cluster-bound, so a balancer in front of a
Temporal frontend breaks them.

`/healthz` answers the predicate "my cluster is the active
one", so Traefik serves one instance at a time. It falls back
to serving traffic when the peer's `/healthz` does not answer:
with the active cluster gone, no instance can claim to be
active, and without that clause both report 503 and the page
disappears at the one moment worth watching. This makes the
UI available, not the service — writes still fail until a
promotion.

`HeartbeatWorkflow` (workflow ID `heartbeat`) is the only
data source: one activity per tick, sleeping a second, with a
counter in workflow state read back through `QueryWorkflow`,
which Temporal forwards. Both frontends start it with
`WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING`.

The frontends start the heartbeat from their poll cycle
whenever the cluster reports none running, so an execution that
ends is picked up again without restarting anything.

`DescribeWorkflowExecution` supplies the execution's own
health: a `pending_workflow_task.attempt` above 1 means the
execution cannot process its workflow task and is therefore not
advancing, which the page states separately from a cluster
failure. An execution whose history the current code cannot
replay presents exactly that way, and `task demo-reset`
terminates it so a fresh one starts. The app never terminates
anything itself — destroying a durable execution is a
deliberate act.

Fonts and the Temporal lockup are vendored under
`app/web/`, so the page renders without reaching any host.

**Why:** the app has to prove the failover rather than take
part in it, so everything on screen is reachable by a third
party through the public API. One connection per process and
no side channel to the workers is what keeps that true.

**How to apply:** `task demo-up` and `task demo-down`.
`task down` stops the stack itself, before removing the
shared XDC network — a network cannot be removed while
Compose containers are attached to it. Adding a reading means
adding a Temporal API call, never a channel between
components.
