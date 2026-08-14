---
name: A failover stalls the running execution
description: >-
  Client calls are forwarded without interruption, but an
  in-flight workflow pauses for tens of seconds
type: project
---

# A failover stalls the running execution

Promoting a cluster interrupts a workflow that is already
running. Measured on the two kind clusters with the
heartbeat workflow (one activity a second): the tick counter
freezes for **around fifteen seconds**, and sometimes
appreciably longer, then resumes. Tick numbering stays
continuous — nothing is lost, but the service does stop.

This is distinct from the client path. `QueryWorkflow` and
the other state-effecting APIs are forwarded to the active
cluster throughout, so a client keeps getting answers. It is
the *execution* that pauses.

After an unplanned failover, the last activity's completion
may not have replicated, so the promoted cluster reschedules
that tick and it runs a second time. The heartbeat records
this as a re-executed tick, observed through
`activity.GetInfo(ctx).Attempt > 1`.

The tick activity's `StartToCloseTimeout` is 2s, sized just
above the second the activity sleeps, so a promotion landing
mid-tick reschedules promptly. That sizing shortens the
typical stall without removing it: over a handful of runs the
common case falls to about fifteen seconds while an
occasional run still reaches forty, so the remainder is not
this project's configuration.

The namespace cache refresh on the server side keeps its
default and is the standing suspect for the remainder.
`system.clusterMetadataRefreshInterval` is already 5s in
`deploy/temporal/helmrelease.yaml`, and it governs cluster
metadata rather than the namespace cache.

**Why:** the demo's value is that it shows what a failover
actually costs. Presenting a promotion as free for a running
execution would be the one claim the screen cannot support,
and the ribbon draws this stall as a real gap.

**How to apply:** state the client case and the execution
case separately whenever documenting failover cost. The
stall varies enough that a single run proves nothing —
measure several before concluding anything about a change.
