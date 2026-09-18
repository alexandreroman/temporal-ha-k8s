---
name: OCI config artifact
description: >-
  The manifests ship as an OCI artifact — public on GHCR,
  or from a local registry on the shared XDC network
type: project
---

# OCI config artifact

The contents of `deploy/` are published as an OCI artifact
and pulled by an `OCIRepository` in each cluster. Two
sources exist:

- **`oci://ghcr.io/alexandreroman/temporal-ha-k8s-config`**,
  tag `stable`, the default. A GitHub Actions workflow
  pushes the immutable `${GITHUB_SHA}` tag and moves
  `stable` onto it. GHCR serves the package publicly, so a
  fresh clone deploys with no credentials and none belongs
  in the cluster configuration.
- **A local `registry:3`** on the shared XDC container
  network at a pinned address, tag `dev`, reached through the
  `ocirepository-dev.yaml` patch. That patch sets
  `insecure: true`, because the registry speaks plain HTTP,
  and carries the registry's address, which is a property of
  a given copy of the stack: `task <cluster>:flux-overlay-dev`
  renders the patch with the address `registry-up` started the
  registry on and applies the result from `.task/render/`, on
  top of the cluster's committed bootstrap overlay. That
  rendered overlay is the only thing that applies the dev
  source: the committed patch is a template whose address is
  the one a single stack on a machine uses, so applying it
  by hand points any other copy of the stack at a registry
  that is not its own. The registry image follows the
  major rather than an exact version: it is a throwaway
  holding nothing that outlives the dev loop, so no
  reproducibility claim rests on that pin.

A mutable tag is sufficient in both cases: Flux re-resolves
the tag and compares the **digest**, so republishing `dev`
is picked up without a version bump.

**Why:** `source-controller` fetches the artifact itself
rather than through containerd, so the registry has to be
reachable from inside the cluster — `localhost` resolves to
the pod. Putting the registry on the same network as the
nodes, at a pinned address, is what makes one registry
serve both clusters. The consequence is two addresses for
one registry: a single stack on a machine pushes from the host
to `127.0.0.1:5001` and pulls from `10.99.0.5:5000` inside the
clusters, and both of those follow the workspace — see
[Per-workspace isolation of everything the host
sees](project_per_workspace_isolation.md). An OCI manifest does
not embed the registry host and the repository path is the
same, so this is sound.

**How to apply:** `task up` tracks the public artifact;
`task up-dev` starts the local registry, pushes `deploy/`
to it and points both clusters at it. Iterate with `task
dev-sync`, which re-pushes and nudges each cluster by
annotating the `OCIRepository` with
`reconcile.fluxcd.io/requestedAt` — the annotation, rather
than `flux reconcile`, is what keeps the `flux` CLI out of
the cluster-side workflow. See [GitOps deployment, no
application code](project_scope.md).
