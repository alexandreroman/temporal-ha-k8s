---
name: GitOps deployment, application code outside the artifact
description: >-
  Each cluster reconciles itself with Flux CD from an OCI
  config artifact; the demo app lives in app/ and runs
  outside both clusters
type: project
---

# GitOps deployment, application code outside the artifact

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
- **The OCI artifact carries no application code.** The
  four layers under `deploy/` hold infrastructure and the
  Temporal deployment, nothing else. Workflow, activity and
  worker code lives in `app/`, deployed with Docker Compose
  on the shared XDC network and never inside a cluster. See
  [Demo application](project_demo_app.md).

Task owns everything that is not a Kubernetes resource: the
two kind clusters, the shared container network, the pinned
node addresses, the cross-cluster Temporal operations
described in [Operations outside
GitOps](project_gitops_boundary.md), and the demo app's
Compose lifecycle.

**Why:** the project exists to demonstrate Temporal's
active/passive HA across two Kubernetes clusters. GitOps
earns its place because the deployment order is a
correctness constraint — the CloudNativePG webhooks must
answer before its `Cluster` CR is applied, and routes must
bind to services that exist — which `dependsOn` plus health
gating expresses declaratively. It also makes "identical
across the XDC group" a property of a single artifact rather
than a convention between two files.

Keeping the application outside the artifact preserves that
property: the app observes the failover through Temporal's
public API, so it proves the mechanism rather than
participating in it, and a change to the demo never
reconciles into a cluster.

**How to apply:** when adding a Kubernetes component, decide
which of the four layers it belongs to and express its
ordering with `dependsOn` rather than a Task step. When
adding application behaviour, it belongs in `app/` — never
in `deploy/`.
