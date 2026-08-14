---
name: GitOps deployment, no application code
description: >-
  Each cluster reconciles itself with Flux CD from an OCI
  config artifact; the repo ships no workflow code
type: project
---

# GitOps deployment, no application code

Two standing scope decisions:

- **Deployment is pull-based GitOps.** Each cluster runs
  Flux CD, installed with `kubectl apply -f` from the
  pinned `install.yaml` release asset and configured with
  `kubectl apply -k bootstrap/fluxcd/<overlay>`. Everything
  else is reconciled from an OCI artifact carrying the four
  layers under `deploy/` — `crds`, `infra`, `temporal`,
  `routing` — chained with `dependsOn` and `wait: true`.
  The `flux` CLI is a build-side tool only: it publishes
  the artifact and never touches a cluster. See [OCI config
  artifact](project_oci_artifact.md).
- **No application code.** The repository ships no worker,
  no workflow, no activity. Replication is demonstrated
  with `task demo-start`, which starts a workflow that no
  worker will pick up — the point being that the *history*
  replicates to the standby cluster even with nothing
  executing it.

Task owns everything that is not a Kubernetes resource: the
two kind clusters, the shared container network, the pinned
node addresses, and the cross-cluster Temporal operations
described in [Operations outside
GitOps](project_gitops_boundary.md).

**Why:** the project exists to demonstrate Temporal's
active/passive HA across two Kubernetes clusters. GitOps
earns its place because the deployment order is a
correctness constraint — the CloudNativePG webhooks must
answer before its `Cluster` CR is applied, and routes must
bind to services that exist — which `dependsOn` plus health
gating expresses declaratively. It also makes "identical
across the XDC group" a property of a single artifact rather
than a convention between two files. Sample workflows would
add surface area without adding anything to the
demonstration.

**How to apply:** resist adding a worker "just to make the
demo complete" — if a demonstration genuinely needs an
executing workflow, raise it with the user first. When
adding a component, decide which of the four layers it
belongs to, and express its ordering with `dependsOn`
rather than a Task step.
