# Project Memory

> When a new decision **contradicts** an existing
> memory note, do NOT silently override it.
> Instead: surface the conflict, quote the
> existing memory, explain how the new decision
> differs, and ask for explicit confirmation
> before updating. **Do NOT take any action** —
> no tool calls, no file writes — until confirmed.

> Memory records decisions, not history. No dates, no
> narration of how a decision was reached. Write the
> present state and its rationale; keep rejected
> alternatives as "the rejected option is X, because Y".

## Conventions

- [English-only output](references/feedback_english_only.md) — all generated text/code in English regardless of chat language
- [Line length limits](references/feedback_line_length.md) — 80 cols text/Markdown, 120 cols code/YAML
- [Markdown style conventions](references/feedback_markdown_style.md) — blank lines around headings/lists, fenced blocks with language tag
- [Comments explain the "why", never the history](references/feedback_explain_why_comments.md) — non-obvious choices as standing facts, not history
- [The demo UI shows only measured values](references/feedback_only_measured_values.md) — unmeasured reads as unknown, never blank or invented
- [Shared numbers come from the execution](references/feedback_shared_values_from_execution.md) — read from workflow history, not from process state
- [The web assets are embedded from the module root](references/feedback_go_embed_web_assets.md) — `app/assets.go` embeds `app/web/` from the root
- [Use latest stable versions](references/feedback_latest_stable_versions.md) — verify current stable release before adopting any component
- [CloudNativePG PostgreSQL major version](references/feedback_cnpg_postgres_major.md) — keep PostgreSQL at major 16, never via the image tag
- [CRD installation policy](references/feedback_crd_installation.md) — nothing vendored; charts ship their own, Gateway API as a pinned remote base
- [Cluster existence is probed through the container runtime](references/feedback_kind_podman_provider.md) — `kind get clusters` fails on Podman 6
- [Host ports avoid 5000 on macOS](references/feedback_macos_port_5000.md) — the AirPlay Receiver owns `*:5000`; address host ports as `127.0.0.1`
- [Task ignores a dotenv key named after the var it feeds](references/feedback_task_dotenv_self_reference.md) — the default silently wins

## Project context

- [XDC replication, not shared-database failover](references/project_xdc_over_shared_db.md) — the HA mechanism demonstrated, and the rejected one
- [Database in-cluster per cluster](references/project_database_in_cluster.md) — CNPG in each cluster, chosen over an external Compose PostgreSQL
- [Single node per cluster with a pinned XDC address](references/project_shared_xdc_network.md) — one kind node each, pinned on a shared network
- [Both clusters are created and deleted in parallel](references/project_parallel_cluster_creation.md) — concurrent `create` and `delete` chains
- [Per-workspace isolation of everything the host sees](references/project_per_workspace_isolation.md) — all derived from `CASPER_PORT`
- [Shared vs per-cluster configuration split](references/project_config_split.md) — what must be identical across an XDC group
- [Temporal XDC bootstrap constraints](references/project_xdc_bootstrap.md) — the startup and convergence rules that shape the peering procedure
- [Global namespace deletion is per-cluster](references/project_global_namespace_deletion.md) — deletion does not replicate; clean both sides
- [GitOps deployment, application code outside the artifact](references/project_scope.md) — Flux CD reconciles four layers from an OCI artifact
- [Demo application](references/project_demo_app.md) — two frontends and two workers on Compose; `/healthz` means "my cluster is active"
- [A failover stalls the running execution](references/project_failover_stalls_execution.md) — clients keep being served; the execution pauses
- [OCI config artifact](references/project_oci_artifact.md) — public GHCR tag `stable`, or a local registry on the XDC network for dev
- [Operations outside GitOps](references/project_gitops_boundary.md) — peering, namespace creation and failover stay imperative in Task
- [Workers bind to one cluster, clients do not](references/project_worker_cluster_binding.md) — task-queue polls are never forwarded
- [Dependency versions are bumped by hand](references/project_no_dependency_bot.md) — no update bot; ask before adding one
