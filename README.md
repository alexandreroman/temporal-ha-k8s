# temporal-ha-k8s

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
- **No application code required** — replication is
  demonstrated with the Temporal CLI alone, with no worker
  to write or deploy.
- **One command up, one command down** — `task up` builds
  the pair, connects them, and creates the replicated
  namespace.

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
- [Flux CLI](https://fluxcd.io/flux/installation/) — only to
  publish a config artifact from a local checkout, see
  [Deploying your own changes](#deploying-your-own-changes)
- [yamllint](https://github.com/adrienverge/yamllint) — only to
  lint the YAML files in the repository, see `task lint` under
  [Other tasks](#other-tasks)

## Getting Started

Bring up both clusters, connect them, and create the
replicated namespace:

```sh
task up
```

The command creates each Kind cluster, installs Flux CD and
points it at the published config artifact. Flux then
reconciles four layers in order — the Gateway API CRDs,
CloudNativePG and Traefik, Temporal and its database, then
the routes. Once both sides are healthy, Task registers each
cluster as the other's replication peer and creates the
global `demo` namespace with `cluster-a` active.

Peering and namespace operations sit outside Flux on purpose:
they act across both clusters, and a failover is a deliberate
divergence from the declared state that a reconciler would
undo.

> [!NOTE]
> `task up` pulls a published artifact, so it needs the GHCR
> package to be public. To run the stack from a local
> checkout instead, use `task up-dev` — see [Deploying your
> own changes](#deploying-your-own-changes).

Print the endpoints at any time:

```sh
task info
```

| Cluster     | Web UI                  | gRPC frontend    |
| ----------- | ----------------------- | ---------------- |
| `cluster-a` | <http://localhost:8080> | `127.0.0.1:7233` |
| `cluster-b` | <http://localhost:8081> | `127.0.0.1:7234` |

`cluster-a` owns the standard port 7233, so a client with no
explicit address talks to it by default.

Tear everything down, including the shared network:

```sh
task down
```

## Usage

### Observe replication

Start a workflow on the active cluster. No worker is needed
— starting it writes a `WorkflowExecutionStarted` event, and
that history is what replicates:

```sh
task demo-start
```

List the namespace's workflows as each cluster sees them.
The execution appears on both, even though only `cluster-a`
is advancing it:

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

The same command covers the unplanned case — the active
cluster is genuinely down and the passive has to take over.
`task failover TO=<cluster>` addresses the cluster being
*promoted*, never a fixed one, so it still works while the
other side is unreachable. Stop `cluster-a`'s node container
and promote `cluster-b`:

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

### Other tasks

```sh
task                # list every available task
task clusters       # show the peers each side knows about
task a:create       # build just cluster-a
task a:delete       # delete just cluster-a
task lint           # yamllint over every YAML file
```

### Deploying your own changes

`task up` pulls the config artifact published to
`ghcr.io/alexandreroman/temporal-ha-k8s`, so a local edit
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

Watch a reconciliation land:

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
rather than preferences:

| Setting                    | Scope       | Constraint                                            |
| -------------------------- | ----------- | ----------------------------------------------------- |
| `numHistoryShards`         | shared      | Must match; a peer with a different count is rejected |
| `failoverVersionIncrement` | shared      | Must match, and exceed every `initialFailoverVersion` |
| `currentClusterName`       | per-cluster | The cluster's own name                                |
| `masterClusterName`        | per-cluster | Must name the cluster itself, not its peer            |
| `initialFailoverVersion`   | per-cluster | Must be **unique** per cluster (1 and 2)              |

`masterClusterName` is per-cluster because Temporal validates
it against the cluster information loaded from that cluster's
own database — which, until `task xdc-connect` has run, lists
that cluster and nothing else. A server whose
`masterClusterName` is missing from it refuses to start.

Cross-cluster addressing is pinned in `Taskfile.yml`. Kind
cannot assign node IPs, so each cluster's single node joins a
shared container network (`10.99.0.0/24`) at a chosen address.
That keeps each cluster's peer endpoint a constant in the
configuration instead of a value discovered at deploy time.

## Architecture

```mermaid
graph LR
    CLI["Temporal CLI<br/>workers"]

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

    CLI -->|":7233 via Traefik"| TA
    CLI -.->|":7234 via Traefik"| TB
    TA <==>|"XDC replication<br/>NodePort 30733"| TB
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

| Module                  | Description                                                          |
| ----------------------- | -------------------------------------------------------------------- |
| `bootstrap/kind/`       | Kind topology, one file per cluster; they differ only in host ports   |
| `bootstrap/fluxcd/`     | The artifact source and the four layer definitions, plus one overlay per cluster |
| `deploy/`               | The config artifact: the four layers, byte-identical on both clusters |
| `taskfiles/cluster.yml` | The single deployment procedure, included once per cluster            |

No CRD is vendored in this repository. CloudNativePG ships
its own as chart templates, so a chart upgrade upgrades them
too. Traefik's HelmRelease skips the CRDs it bundles: the
`traefik.io` ones go unused here, since routing goes through
the Gateway API, and its copies of the Gateway API CRDs
predate the pinned version. The Gateway API itself has no
chart at all — upstream publishes only
`standard-install.yaml` — so the `crds` layer references that
pinned release asset directly as a Kustomize remote base.

## Contributing

Contributions are welcome! Feel free to open an issue or
submit a pull request.

## License

This project is licensed under the Apache-2.0 License — see
[LICENSE](LICENSE) for details.
