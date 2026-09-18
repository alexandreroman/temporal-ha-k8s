---
name: Per-workspace isolation of everything the host sees
description: >-
  Every host-global value is a Taskfile var with a fixed
  default, derived per workspace from CASPER_PORT into .env
type: project
---

# Per-workspace isolation of everything the host sees

Every value the stack takes from the host — a published port,
a container or network name, a subnet, an image tag — is a var
at the top of the root `Taskfile.yml`, written as
`{{.CASPER_<NAME> | default "<fixed>"}}`. The default is what a
plain checkout runs on, and the derived value is
`CASPER_PORT` plus a fixed offset:

| Value                    | Fixed       | Offset      |
| ------------------------ | ----------- | ----------- |
| Demo application Traefik | 8080        | `+0`        |
| cluster-a Web UI / gRPC  | 8090 / 7233 | `+1` / `+2` |
| cluster-b Web UI / gRPC  | 8091 / 7234 | `+3` / `+4` |
| Dev registry host port   | 5001        | `+5`        |

`Taskfile.yml` loads `.env` from the repository root with
`dotenv:`, and `task worktree-init` writes that file. Casper's
`setup` hook in `.casper.json` runs the task once per
workspace; Casper injects a `CASPER_PORT` unique to the
workspace, and the task derives from it the six host ports
above, the two kind cluster names, the XDC network name and its
subnet, the node and registry addresses inside that subnet, the
registry container name, and the demo application's Compose
project name — which the Compose image tags carry too, an image
tag being host-global like the rest.

The task writes nothing when `CASPER_PORT` is unset, so a
checkout outside a Casper workspace has no `.env` at all and
every var falls back. `copyFiles` in `.casper.json` is empty
for the same reason: Casper otherwise seeds a new workspace
with the root `.env`, which would hand it the ports and names
of the workspace it was created from.

**The subnet is derived, not only the network name.** A
container runtime refuses to create a network whose subnet
overlaps an existing one, so a unique name over a shared
`10.99.0.0/24` would still leave one copy of the stack unable
to come up. Each workspace gets a /24 addressed by the two low
bytes of `CASPER_PORT`, with the node and registry host parts
(`.101`, `.111`, `.5`) unchanged inside it.

**A `CASPER_PORT` the derivation cannot use is refused.**
`worktree-init` fails, naming the offending value, when the
band `CASPER_PORT+0..+5` covers 5000 — the macOS AirPlay
Receiver, see [Host ports avoid 5000 on
macOS](feedback_macos_port_5000.md) — or one of the six fixed
defaults, when it runs past 65535, or when the two low bytes
derive the fixed `10.99.0.0/24`. Shifting the band instead
would put a workspace on a layout nothing else in the
repository describes; a refusal fails the setup hook, which is
where a port that cannot work belongs. The reserved ports are
spelled out in that one task, since the vars hold the
workspace's own values by then and not the defaults.

**A workspace without its `.env` refuses to touch the stack.**
Every task that creates, destroys or mutates something
host-global — the `up` and `down` chains, the registry, the
network, the cluster create and delete tasks, the peering and
namespace tasks, and the demo application's Compose tasks —
calls the internal `workspace-env-check`, whose precondition
holds unless `CASPER_PORT` is set with no `.env` next to
`Taskfile.yml`. The message names `task worktree-init` as the
way out. The file is never regenerated behind the caller: a
guard that healed the state it guards hides which values a run
acted on, and Casper's own rule is that a missing remap is
reported rather than rewritten. Outside a workspace
`CASPER_PORT` is unset and the precondition is a no-op, so a
plain checkout keeps running with no `.env` at all.

The guard is what makes the fixed defaults safe to keep. They
are host-global, so a workspace that lost its `.env` addresses
the clusters, network, registry and Compose project of whatever
else is running — and `task down` is the `teardown` hook, which
runs unattended when a workspace closes. `cluster.yml` carries
its own copy of the guard task, being included under a
namespace rather than flattened, which leaves it no way to
reach a task of the file that includes it.

**The Temporal cluster names are not derived.** `cluster-a`
and `cluster-b` address nothing on the host: they are internal
to the XDC group, each side registers its peer under them, and
a name that disagrees between the two sides is rejected as
invalid. See [Shared vs per-cluster configuration
split](project_config_split.md).

**Anything that reports an endpoint reads the vars, never
`CASPER_PORT`.** The Casper workspace info panel is the case
that matters: `info-publish` builds its table from
`DEMO_HOST_PORT`, the two web ports and the two
`CLUSTER_*_ADDRESS` vars — the same ones the clusters were
created with and `task info` prints — so the panel cannot
disagree with what is listening. A second `CASPER_PORT + N`
derivation at the point of display is how a panel comes to
advertise a port nothing answers on. The panel carries one row
the printed list does not, the dev registry, which it probes
the runtime for and lists while the container is up.
`task info` publishes the
panel as its last step, which is what makes every `task up`
republish it, and `info-clear` empties it from `task down` and
`demo-down`; both are guarded on `CASPER_WORKSPACE_ID` and a
`casper` on `PATH` and end in `|| true`, so they are no-ops in
a plain checkout and never decide the outcome of the task they
hang off.

A per-workspace value never reaches the working tree. The kind
topology (`bootstrap/kind/cluster.yaml`) and the dev bootstrap
overlay are templates rendered into `.task/render/`, which the
task runner owns and Git ignores, and `.env` is ignored too.

**Why:** the stack claims a lot of host-global namespace — six
ports, two kind clusters, a network and its subnet, a registry
container, a Compose project. Deriving all of it from one
injected number is what lets several workspaces run the whole
stack at once, and putting the fixed value in the same
expression is what keeps a plain clone working with no setup
step and nothing to create.

**How to apply:** add a host-global value as a var carrying its
own `{{.CASPER_<NAME> | default ...}}`, and derive it in
`worktree-init` alongside the rest — the offsets live in that
one task, and nothing downstream recomputes them. The prefix on
the key is load-bearing, see [Task ignores a dotenv key named
after the var it
feeds](feedback_task_dotenv_self_reference.md). Deleting `.env`
is safe only while the workspace has started nothing, since
every task that touches the stack then refuses to run;
`task worktree-init` rewrites it whole.
