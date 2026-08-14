---
name: A failover stalls the running execution for tens of seconds
description: >-
  Client calls are forwarded without interruption, but an
  in-flight workflow pauses 30-60s across a promotion
type: project
---

# A failover stalls the running execution for tens of seconds

Promoting a cluster interrupts a workflow that is already
running. Measured on the two kind clusters with the
heartbeat workflow (one activity a second): the tick counter
freezes for **roughly 30 to 60 seconds**, varying run to run,
then resumes. Tick numbering stays continuous — nothing is
lost, but the service does stop.

This is distinct from the client path. `QueryWorkflow` and
the other state-effecting APIs are forwarded to the active
cluster throughout, so a client keeps getting answers. It is
the *execution* that pauses.

After an unplanned failover, the last activity's completion
may not have replicated, so the promoted cluster reschedules
that tick and it runs a second time. The heartbeat records
this as a re-executed tick, observed through
`activity.GetInfo(ctx).Attempt > 1`.

Two levers shorten the stall, and neither has been applied:

- `StartToClose` on the tick activity is 10s for an activity
  that sleeps 1s, so a promotion landing mid-tick waits for
  that timeout before rescheduling.
- The namespace cache refresh on the server side keeps its
  default. `system.clusterMetadataRefreshInterval` is already
  5s in `deploy/temporal/helmrelease.yaml`, and it governs
  cluster metadata rather than the namespace cache.

**Why:** the demo's value is that it shows what a failover
actually costs. Presenting a promotion as free for a running
execution would be the one claim the screen cannot support,
and the ribbon draws this stall as a real gap.

**How to apply:** state the client case and the execution
case separately whenever documenting failover cost. Before
tuning either lever, measure — the stall varies enough that
a single run proves nothing.
