---
name: Host ports avoid 5000 on macOS
description: >-
  The AirPlay Receiver owns *:5000 on macOS, so the dev
  registry publishes on 5001 and is addressed as 127.0.0.1
type: feedback
---

# Host ports avoid 5000 on macOS

Any port this project publishes on the host stays clear of
5000, and localhost-bound services are addressed as
`127.0.0.1` rather than `localhost`.

The local OCI registry is the case that matters: it serves
5000 inside its container, is published on host port 5001,
and `task artifact-push` targets
`oci://127.0.0.1:5001/...`. The address the clusters pull
from is unrelated — `10.99.0.5:5000`, the container's pinned
address on the shared network, reached directly by
`source-controller`.

**Why:** on macOS the AirPlay Receiver (`ControlCenter`)
listens on `*:5000` on both IP stacks and answers HTTP with
`403 Forbidden` and a `Server: AirTunes` header. A container
publishing on `127.0.0.1:5000` can still bind, but a client
resolving `localhost` may reach AirPlay instead and hang or
get a 403 that looks nothing like a registry error. Naming
`127.0.0.1` explicitly removes the resolution ambiguity;
choosing 5001 removes the contention.

**How to apply:** when adding a published host port, check
it against the services macOS claims by default, and prefer
an explicit `127.0.0.1` over `localhost` in any URL that has
to reach it. `lsof -nP -iTCP:<port> -sTCP:LISTEN` is what
identifies the holder. See also [Cluster existence is probed
through the container
runtime](feedback_kind_podman_provider.md) for the other
container-runtime quirk this project works around.
