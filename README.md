# Temporal Multi-Cluster Replication on Kubernetes

Runs Temporal in active/passive high availability across two
Kubernetes clusters, so you can trigger a real namespace
failover and watch both sides converge. Built for anyone
evaluating Temporal's multi-cluster replication before
committing to a topology.

> [!WARNING]
> This project is intended for testing and development only.
> It is **not** production-ready. No support is provided.
> Use at your own risk.

## Features

- **Two independent clusters** — two single-node Kind
  clusters, each running its own Temporal deployment and its
  own PostgreSQL. Nothing is shared at the storage layer.
- **Real namespace failover** — promote either side with a
  single command and observe the effect from both.
- **Shared configuration by construction** — both clusters
  pull the same OCI config artifact, so it is byte-identical
  on the two sides; only a cluster's own identity differs,
  and it fits in two ConfigMap keys.
- **Each cluster deploys itself** — Flux CD runs in both
  clusters and reconciles them from that artifact, ordering
  the layers by declared dependency.
- **One command up, one command down** — `task up` builds
  the pair, connects them, creates the replicated namespace
  and starts the demo application.
- **A demo application that watches** — a Go app running
  outside both clusters shows the failover as it happens,
  and every value on its screen is reachable through
  Temporal's public API.

## How it works

Temporal's HA mechanism is **multi-cluster replication**,
historically called XDC (cross-datacenter) and also known as
Global Namespaces. It is the open-source mechanism behind
Temporal Cloud's HA Namespaces. Four properties matter here:

- **The unit of replication is the namespace, not the
  cluster.** A namespace becomes *global* once it is
  registered with more than one cluster. Local namespaces
  stay where they are.
- **Each cluster owns its persistence.** The active cluster
  is the only one advancing workflows; standby clusters
  receive a stream of replication tasks and apply them to
  their own database to stay warm.
- **Replication is asynchronous.** An unplanned failover
  therefore has a lag window in which the most recent
  events may not have arrived yet.
- **Failover is a metadata update.** Promoting a cluster
  raises the namespace's failover version — no data moves
  and nothing is redeployed.

## Prerequisites

- Around 6 GB of free RAM; two single-node Kind clusters run
  side by side
- [Docker](https://www.docker.com/) or
  [Podman](https://podman.io/) (auto-detected)
- [Kind](https://kind.sigs.k8s.io/)
- [kubectl](https://kubernetes.io/docs/tasks/tools/)
- [Temporal CLI](https://docs.temporal.io/cli)
- [Task](https://taskfile.dev/)

## Getting Started

Bring up both clusters, connect them, create the replicated
namespace, and start the demo application:

```sh
task up
```

The command creates both Kind clusters in parallel, installs
Flux CD on each and points it at the published config
artifact. Flux then reconciles four layers in order — the
Gateway API CRDs, CloudNativePG and Traefik, Temporal and
its database, then the routes. Once both sides are healthy,
Task registers each cluster as the other's replication peer
and creates the global `demo` namespace with `cluster-a`
active. It finishes by building and starting the demo
application, reachable at <http://127.0.0.1:8080>.

Peering and namespace operations sit outside Flux on purpose:
they act across both clusters, and a failover is a deliberate
divergence from the declared state that a reconciler would
undo.

> [!NOTE]
> `task up` pulls the published artifact, so it reflects
> `main`, not your working tree. To run the stack from a
> local checkout instead, use `task up-dev` — see [Deploying
> your own changes](#deploying-your-own-changes).

Print the endpoints at any time:

```sh
task info
```

| Cluster     | Web UI                  | gRPC frontend    |
| ----------- | ----------------------- | ---------------- |
| `cluster-a` | <http://127.0.0.1:8090> | `127.0.0.1:7233` |
| `cluster-b` | <http://127.0.0.1:8091> | `127.0.0.1:7234` |

`cluster-a` owns the standard port 7233, so a client with no
explicit address talks to it by default. `task info` also
reports which cluster currently holds the namespace, read
from whichever side answers — and it prints the ports of the
copy of the stack you are in, which are the ones above unless
you are running several at once; see [Running several copies
side by side](#running-several-copies-side-by-side).

Tear everything down — the demo application below, both
clusters and the shared network:

```sh
task down
```

## Usage

### Observe replication

Start a workflow on the active cluster. Starting it writes a
`WorkflowExecutionStarted` event, and that history is what
replicates:

```sh
task demo-start
```

List the namespace's workflows as each cluster sees them.
The execution appears on both, and stays pending on both —
its task queue has no worker, so no application code takes
part in what you are seeing:

```sh
task demo-list
```

### Fail over

Inspect the namespace's replication state on both sides:

```sh
task status
```

Promote `cluster-b` to active:

```sh
task failover TO=cluster-b
```

Then fail back:

```sh
task failover TO=cluster-a
```

Each failover raises the namespace's failover version, and
both clusters converge on the new active side. Because
`dcRedirectionPolicy` is set to `selected-apis-forwarding`, a
client left pointing at the standby cluster keeps working —
its write calls are forwarded to whichever cluster is active.

Workers are the exception, and it matters as soon as one is
involved. Only the state-effecting client APIs are forwarded
— start, signal, update, cancel, terminate, query — never a
task-queue poll. A worker is therefore handed tasks solely by
the cluster it is connected to, and one left on the standby
side long-polls indefinitely: no error, no work, and every
appearance of being healthy. Run one worker against each
cluster, and let `task info` say which side is live.

The same command covers the unplanned case — the active
cluster is genuinely down and the passive has to take over.
`task failover TO=<cluster>` addresses the cluster being
*promoted*, never a fixed one, so it still works while the
other side is unreachable. Stop `cluster-a`'s node container —
named after its Kind cluster, `temporal-a` — and promote
`cluster-b`:

```sh
docker stop temporal-a-control-plane   # or podman stop
task failover TO=cluster-b
```

`cluster-b` then serves the namespace on its own and accepts
new workflows. Workflow history that replicated before the
outage is on `cluster-b`; the most recent events may not be,
per the replication lag noted above. Nothing has to be
re-run once `cluster-a` comes back: namespace metadata
replicates, so it picks up the new active cluster by itself.

### Watch a failover in the demo application

`app/` holds a small Go application that renders the
failover live. `task up` leaves it running, so open
<http://127.0.0.1:8080>. `task demo-up` rebuilds and
restarts the stack on its own, and `task demo-down` stops
it.

It runs five containers on the clusters' own network: two
frontend instances — one per Temporal cluster, each holding
a single connection to its own — two workers, and Traefik in
front. Traefik serves whichever frontend reports itself
active, so the page follows the namespace from one cluster
to the other.

The screen is read-only: it never promotes a cluster. Drive
the failover with `task failover` and watch it land.

A single durable execution supplies the data. It runs one
activity per second, the ribbon draws one bar per second
coloured by the cluster that executed it, and the bar is
missing when no tick was recorded. A cluster the page cannot
read is drawn as *unknown*, with the reason beside it,
rather than as healthy — the screen never claims a reading
it does not have.

Both the ribbon and the gap figures above it are read back
from that execution, so a restarted application, or the other
frontend taking over, shows the same window of history.

One execution outlives the containers, so a rebuilt image can
meet a heartbeat started by the code it replaced. When the
running execution cannot process its workflow task, Temporal
retries that task indefinitely: the counter stops and queries
go unanswered, which looks exactly like an unreachable
cluster. The page tells the two apart — it reports the
retrying workflow task and its attempt count next to the
durable execution, and says that this is the execution rather
than the cluster.

Terminate the execution so the frontends start a fresh one,
on the code the workers now hold:

```sh
task demo-reset
```

The screen never does this by itself. Destroying a durable
execution is a deliberate act: the application reports the
condition and a human runs the reset.

`task down` stops the application too, before removing the
shared network its containers are attached to.

What the application makes visible:

- **A planned failover does not interrupt client calls.**
  The instance on the passive side keeps answering, because
  Temporal forwards the state-effecting APIs to the active
  cluster.
- **It does interrupt the running execution.** The tick
  counter stops for around fifteen seconds across a
  promotion, and sometimes appreciably longer, then resumes
  where it left off. No tick is lost, and the ribbon draws
  the pause as a real gap.
- **An unplanned failover replays a tick.** The last
  activity's completion may not have replicated, so the
  promoted cluster runs that tick a second time. The log
  marks it as re-executed.
- **The standby worker is idle, not broken.** It polls and
  is handed nothing, which is what a task-queue poll never
  being forwarded looks like from the outside.

### Other tasks

```sh
task                # list every available task
task clusters       # show the peers each side knows about
task a:create       # build just cluster-a
task a:delete       # delete just cluster-a
task demo-logs      # follow the demo application's logs
task demo-build     # rebuild the demo images without starting them
task lint           # yamllint over every YAML file
```

### Deploying your own changes

`task up` pulls the config artifact published to
`ghcr.io/alexandreroman/temporal-ha-k8s-config`, so a local edit
under `deploy/` has no effect on it. To run the stack from
your own checkout instead, use the dev loop, which publishes
the artifact to a registry on the clusters' own network:

```sh
task up-dev
```

Edit anything under `deploy/`, then push it and make both
clusters pull it immediately:

```sh
task dev-sync
```

This is the one mode that requires the
[Flux CLI](https://fluxcd.io/flux/installation/): building an
OCI artifact is a build operation. Nothing on the cluster
side of `task up` uses it — the controllers are installed
with `kubectl apply` and configured with
`kubectl apply -k`.

Watch a reconciliation land. Kind names the context after
the cluster, prefixed with `kind-`:

```sh
kubectl get kustomizations -A --context kind-temporal-a
```

## Configuration

Values that must be identical on both clusters live in the
config artifact under `deploy/`, which both sides pull. A
cluster's own identity comes from the `cluster-config`
ConfigMap in `bootstrap/fluxcd/cluster-a/` and
`bootstrap/fluxcd/cluster-b/`, substituted into the Temporal
values by Flux. Some of these are correctness constraints
rather than preferences.

Shared, and identical on both clusters:

| Setting                    | Constraint                                 |
| -------------------------- | ------------------------------------------ |
| `numHistoryShards`         | A peer with a different count is rejected  |
| `failoverVersionIncrement` | Must exceed every `initialFailoverVersion` |

Per-cluster:

| Setting                  | Constraint                                 |
| ------------------------ | ------------------------------------------ |
| `currentClusterName`     | The cluster's own name                     |
| `masterClusterName`      | Must name the cluster itself, not its peer |
| `initialFailoverVersion` | Must be **unique** per cluster (1 and 2)   |

`masterClusterName` is per-cluster because Temporal validates
it against the cluster information loaded from that cluster's
own database — which, until `task xdc-connect` has run, lists
that cluster and nothing else. A server whose
`masterClusterName` is missing from it refuses to start.

Cross-cluster addressing is pinned in `Taskfile.yml`. Kind
cannot assign node IPs, so each cluster's single node joins a
shared container network at a chosen address — `10.99.0.101`
and `10.99.0.111` on the `10.99.0.0/24` subnet. That keeps each
cluster's peer endpoint a constant in the configuration instead
of a value discovered at deploy time.

### Running several copies side by side

Everything the host sees is declared once, at the top of
`Taskfile.yml`: the six published ports (8080 for the demo
application, 8090/7233 and 8091/7234 for the two clusters, 5001
for the dev registry), the two Kind cluster names, the
replication network and its subnet, and the name of the dev
registry container. Those are the values a plain clone runs on,
and they are host-global — two clones started side by side would
collide on every one of them.

A Casper workspace gets a set of its own. Casper assigns each
workspace a unique `CASPER_PORT` and runs `task worktree-init`
when it creates the workspace; that task derives every
host-global value above from `CASPER_PORT` and writes them to
`.env` at the repository root, which `Taskfile.yml` loads. The
whole stack shifts together — ports, Kind cluster names, network
and subnet, node and registry addresses, and the demo
application's Compose project and image tags — so several
workspaces each run their own pair of clusters and their own
demo application at the same time.

The subnet is derived along with the network name because a
container runtime refuses a network whose subnet overlaps an
existing one: a second copy on `10.99.0.0/24` would not come up
at all. The derived subnet sits in `10.0.0.0/8`, where a VPN or
a corporate route may already send traffic, so that is the
place to look if a workspace reaches the network and the
outside world stops answering.

A few values of `CASPER_PORT` are unusable: those whose six
ports would cover 5000, which the macOS AirPlay Receiver
answers on, or one of the fixed ports above, and the one whose
subnet is the fixed `10.99.0.0/24`. `task worktree-init`
refuses them by name instead of shifting the layout, so
recreating the workspace, which draws another port, is the way
past it.

The Temporal cluster names `cluster-a` and `cluster-b` are the
same in every copy. A cluster name is internal to the XDC group,
addresses nothing on the host, and has to match what the peer
was configured with.

`.env` is untracked, and safe to delete only while the
workspace has started nothing: every task that touches the
stack refuses to run without it rather than fall back to the
fixed values above, which belong to whatever else is running on
the machine. `task worktree-init` writes it again. `task info`
prints the endpoints of the copy it is run from, and in a
Casper workspace it also publishes them to the workspace info
panel, which `task down` clears.

## Architecture

```mermaid
graph LR
    CLI["Temporal CLI<br/>clients"]

    subgraph SA["Kind: temporal-a"]
        TA["Temporal<br/>cluster-a"]
        DA[("PostgreSQL<br/>CloudNativePG")]
        TA --> DA
    end

    subgraph SB["Kind: temporal-b"]
        TB["Temporal<br/>cluster-b"]
        DB[("PostgreSQL<br/>CloudNativePG")]
        TB --> DB
    end

    CLI -->|"client gRPC"| TA
    CLI -.->|"client gRPC, standby"| TB
    TA <==>|"XDC replication"| TB
```

Client traffic reaches each cluster through Traefik and the
Gateway API. Replication deliberately stays off that path and
uses a NodePort on the frontend service instead: a long-lived
replication stream that never traverses the ingress cannot be
interrupted by an ingress restart.

Each cluster deploys itself. Flux CD reconciles the contents
of `deploy/`, published as an OCI artifact, in four layers
chained with `dependsOn` and gated on health:

```text
crds  →  infra  →  temporal  →  routing
```

That chain carries two ordering constraints. CloudNativePG's
defaulting and validating webhooks have to be answering
before its `Cluster` resource is applied, and every route has
to bind to a service that exists. Task keeps what is not a
Kubernetes resource: the Kind clusters, the shared network,
the pinned node addresses, and the cross-cluster Temporal
operations.

| Module                  | Description                                       |
| ----------------------- | ------------------------------------------------- |
| `bootstrap/kind/`       | Kind topology: one template, rendered per cluster |
| `bootstrap/fluxcd/`     | Artifact source, layer definitions and overlays   |
| `deploy/`               | Config artifact: four layers, identical on both   |
| `app/`                  | Demo application: two frontends, two workers      |
| `taskfiles/cluster.yml` | Single deployment procedure, once per cluster     |
| `taskfiles/demo.yml`    | Compose lifecycle of the demo application         |

## Contributing

Contributions are welcome! Feel free to open an issue or
submit a pull request.

## License

This project is licensed under the Apache-2.0 License — see
[LICENSE](LICENSE) for details.
