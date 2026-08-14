---
name: CRD installation policy
description: >-
  No CRD is vendored; charts ship their own, and the
  Gateway API is a pinned kustomize remote base
type: feedback
---

# CRD installation policy

No CRD is vendored in this repository, and there is no
vendir.

- **CloudNativePG** ships its CRDs as chart templates.
  Leave them to the chart: set no `crds.create: false`, and
  no `crds: Skip` on its HelmRelease.
- **Traefik** also bundles CRDs, and its HelmRelease sets
  both `install.crds: Skip` and `upgrade.crds: Skip`. Those
  are the `traefik.io` CRDs the project never uses — it
  routes exclusively through the Gateway API — plus Gateway
  API CRDs older than the pinned ones, which the
  `safe-upgrades` ValidatingAdmissionPolicy in Gateway API
  v1.5+ rejects outright.
- **Gateway API** has no chart at all: upstream publishes
  only `standard-install.yaml` and
  `experimental-install.yaml` as release assets. The
  `deploy/crds/` layer references the asset URL directly as
  a kustomize remote base, with the version pinned in the
  URL.

**Why:** a chart that ships CRDs as *templates* manages them
better than vendoring can. CloudNativePG is the reference
case: its CRDs are templates gated by `crds.create`, so a
chart upgrade upgrades them, and each carries
`helm.sh/resource-policy: keep` so Helm will not delete them
on uninstall or rollback. Vendoring would trade automatic
upgrades for a hand-curated kustomization index that
silently drops a CRD when upstream adds one — and for the
Gateway API it would add roughly 1.1 MB of generated schemas
nobody reads plus vendir as a prerequisite, to gain an
offline-reproducibility property the project does not have,
since a deploy already pulls three Helm charts and a dozen
container images.

A remote base has one real cost, accepted knowingly:
`kustomize-controller` fetches it on every build, so the
layer needs egress and a GitHub outage stalls every layer
behind it. Flux leaves remote bases enabled by default —
`--no-remote-bases` is not set by the release manifest.

**How to apply:** before installing any new CRD, check
whether its chart already ships it. If yes, do nothing, and
check with `helm pull --untar` whether it bundles anything
the `deploy/crds/` layer already owns — if so, add both
`install.crds: Skip` and `upgrade.crds: Skip` with a
co-located reason. If no chart ships it, add a pinned remote
base to `deploy/crds/`. Do not adopt vendir.
