---
name: Comments explain the "why", never the history
description: >-
  Comments explain non-obvious choices as standing
  facts — never the "what", never a prior state
type: feedback
---

# Comments explain the "why", never the history

Add comments in code and configuration files to
explain the *why* behind non-obvious choices —
not the *what* (which the code already shows).

A comment states the present reasoning as a
standing fact. It never describes a prior
configuration, a prior mechanism, or the fact
that something was decided. Banned
constructions: "replaces X", "used to",
"previously", "no longer", "today's X", "the old
X", "now comes from", "moved from", "kept".
Prohibitions are phrased positively — "the
Gateway API CRDs come from a pinned remote base",
not "they are not vendored any more".

A rejected alternative is still worth recording
when it is genuinely instructive, phrased as "the
rejected option is X, because Y" — never as a
sequence of events.

**Why:** YAML manifests and Taskfile entries
contain many tunable knobs; without context,
future contributors (and Claude) cannot tell
whether a value is load-bearing or arbitrary. But
a reader has only the current tree — a comment
about what a file replaced sends them looking for
something that is not there, and the repository
accumulates a changelog that `git log` already
holds. Test: remove the comment from its context;
if a sentence only parses for someone who knows
the prior state, rewrite it.

**How to apply:** when introducing a non-default
value, an unusual annotation, a workaround, or a
constraint imposed by upstream, leave a short
comment above it explaining the rationale. Skip
comments for self-evident code. The same rule
governs the notes under
`.claude/project-memory/`.
