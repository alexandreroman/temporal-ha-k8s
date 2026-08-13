---
name: No GitOps, no application code
description: >-
  Deployment is imperative through Task; the repo
  deliberately ships no workflow code
type: project
---

# No GitOps, no application code

Two deliberate scope boundaries:

- **No Flux CD / GitOps.** Unlike the sibling
  `temporal-k8s` project, deployment is imperative:
  `helm upgrade --install` and `kubectl apply -k`, driven
  by `taskfiles/cluster.yml`. Chart versions are pinned in
  that Taskfile rather than in HelmRelease manifests, with
  `# renovate:` comments so Renovate still tracks them.
- **No application code.** The repository ships no
  worker, no workflow, no activity. Replication is
  demonstrated with `task demo-start`, which starts a
  workflow that no worker will pick up — the point being
  that the *history* replicates to the standby cluster
  even with nothing executing it.

**Why:** the project exists to demonstrate Temporal's
active/passive HA across two Kubernetes clusters. GitOps
machinery and sample workflows would both add surface area
without adding anything to that demonstration.

**How to apply:** resist adding a worker "just to make the
demo complete", and resist reintroducing Flux. If a
demonstration genuinely needs an executing workflow, raise
it with the user first rather than adding code.
