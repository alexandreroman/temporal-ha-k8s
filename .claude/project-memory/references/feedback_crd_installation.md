---
name: CRD installation policy
description: >-
  No CRD is vendored; charts ship their own, and the
  Gateway API comes from its pinned release asset
type: feedback
---

# CRD installation policy

No CRD is vendored in this repository, and there is no
`crds/` directory and no vendir.

- **CloudNativePG and Traefik** ship their CRDs with their
  chart. Leave them to the chart; set no `crds.create:
  false` or `--skip-crds` for CNPG.
- **Gateway API** has no chart at all — upstream publishes
  only `standard-install.yaml` and
  `experimental-install.yaml` as release assets, and the
  Traefik chart has no option to install them. It is
  therefore applied with `kubectl apply --server-side -f`
  from the asset URL pinned by `GATEWAY_API_VERSION` in
  `taskfiles/cluster.yml`, tracked by a Renovate custom
  manager.

**Why:** a chart that ships CRDs as *templates* manages
them better than vendoring can. CNPG is the reference case:
its 11 CRDs are templates gated by `crds.create`, so
`helm upgrade` upgrades them, and each carries
`helm.sh/resource-policy: keep` so Helm will not delete
them on uninstall or rollback. Vendoring would trade
automatic upgrades for a hand-curated kustomization index
that silently drops a CRD when upstream adds one.

Vendoring the Gateway API bought nothing either: it added
1.1 MB of generated schemas nobody reads plus vendir as a
prerequisite, to gain an offline-reproducibility property
the project does not have — `task up` already pulls three
Helm charts and a dozen container images.

This diverges from the sibling `temporal-k8s` project,
which vendors everything. That is defensible there because
Flux CD reconciles and rolls back HelmReleases
automatically; here a human runs `helm upgrade`, so the
risk profile is different. Do not copy that convention
back over.

**How to apply:** before installing any new CRD, check
whether its chart already ships it. If yes, do nothing. If
no, pin an upstream release asset in the Taskfile with a
`# renovate:` comment. Do not reintroduce a `crds/`
directory or vendir.
