---
name: Task ignores a dotenv key named after the var it feeds
description: >-
  A var defaulting to a dotenv key of its own name resolves to
  the default, so generated keys carry a distinct prefix
type: feedback
---

# Task ignores a dotenv key named after the var it feeds

A `vars:` entry must never default to a dotenv key of its own
name. With `XDC_NETWORK` set in the file loaded by `dotenv:`,

```yaml
XDC_NETWORK: '{{.XDC_NETWORK | default "temporal-xdc"}}'
```

evaluates to `temporal-xdc`: inside the definition,
`{{.XDC_NETWORK}}` reads the variable being defined rather
than the dotenv entry, the fallback always wins, and the file
is ignored without a warning. Verified on Task 3.53.1.

Every key in the generated `.env` therefore carries a
`CASPER_` prefix, and each var reads the prefixed name —
`{{.CASPER_XDC_NETWORK | default "temporal-xdc"}}` — which no
var is declared under. The prefix also keeps these keys clear
of the `.env` Compose reads next to `app/compose.yaml`.

A value coming from the real process environment is unaffected:
`DEV: '{{.DEV | default "0"}}'` does pick up `DEV=1 task up`.

**Why:** the failure is silent and produces a plausible value —
the whole stack comes up on the fixed defaults while the file
that was supposed to move it says otherwise. Two copies then
collide on ports, names and subnets with nothing in the output
pointing at the cause.

**How to apply:** when adding a value that comes from `.env`,
name the key with a prefix no Taskfile var uses, and assert the
wiring against a real run rather than by reading the template.
`task --dry <task>` prints the commands with the vars already
substituted, which tells a read-back apart from a default for
any value that reaches a command as an argument. It prints the
command line only, so a value handed over through a taskfile
`env:` block — everything `app/compose.yaml` interpolates —
does not appear there at all. Read those back from a real run
instead: a task whose command prints the value — `task info`
for a host port — or, for what Compose interpolates, its own
output naming the project it acts on, and `compose config`
invoked with the environment the taskfile exports rather than
from a plain shell, where the repository root's `.env` is not
loaded at all. See
[Per-workspace isolation of everything the host
sees](project_per_workspace_isolation.md) for what the file
carries.
