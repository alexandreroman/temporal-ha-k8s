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
- [Comments explain the "why"](references/feedback_explain_why_comments.md) — comment non-obvious choices, never the "what"
- [Use latest stable versions](references/feedback_latest_stable_versions.md) — verify current stable release before adopting any component
- [CloudNativePG PostgreSQL major version](references/feedback_cnpg_postgres_major.md) — keep PostgreSQL at major 16; never bump the major via the image tag
- [CRD installation policy](references/feedback_crd_installation.md) — nothing vendored; charts ship their own, Gateway API from a pinned release asset
- [Cluster existence is probed through the container runtime](references/feedback_kind_podman_provider.md) — `kind get clusters` is unusable on Podman 6

## Project context

- [XDC replication, not shared-database failover](references/project_xdc_over_shared_db.md) — the HA mechanism being demonstrated, and what was rejected
- [Database in-cluster per cluster](references/project_database_in_cluster.md) — CNPG in each cluster, chosen over an external Compose PostgreSQL
- [Single node per cluster with a pinned XDC address](references/project_shared_xdc_network.md) — one kind node each, pinned on a shared network
- [Shared vs per-cluster configuration split](references/project_config_split.md) — what must be identical across an XDC group
- [Temporal XDC bootstrap constraints](references/project_xdc_bootstrap.md) — the startup and convergence rules that shape the peering procedure
- [Global namespace deletion is per-cluster](references/project_global_namespace_deletion.md) — deletion does not replicate; both sides must be cleaned
- [No GitOps, no application code](references/project_scope.md) — deployment is imperative via Task; the repo ships no workflow code
- [Dependency versions are bumped by hand](references/project_no_dependency_bot.md) — no update bot; ask before adding one
