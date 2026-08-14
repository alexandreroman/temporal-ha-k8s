---
name: Shared numbers come from the execution, not from process memory
description: >-
  Any value two frontend instances must agree on is derived
  from the workflow history, never accumulated in a field
type: feedback
---

# Shared numbers come from the execution, not from process memory

The two frontend instances are interchangeable: whichever one
Traefik serves, the page shows the same thing. That holds only
for values derived from the heartbeat execution itself.

Gap counters are the worked example. Each tick carries its
time, taken with `workflow.Now(ctx)` and written into the
workflow's history, so it replays verbatim. `gapAnalysis`
computes the gap count and the longest gap from the intervals
between recorded ticks, and two instances reading the same
execution reach the same answer — including one that started
after the outage it reports.

The ribbon follows the same rule. Each of its seconds is drawn
from the retained ticks — a bar where a tick falls, a gap where
the interval bounding that second is silent — so an instance
that just started renders the same window as one that has been
watching for an hour. A restart costs the strip nothing.

A value that genuinely cannot be derived stays local to the
instance and says so on screen. The ribbon's `unknown` state is
the example: it covers the seconds past the newest recorded
tick while reads are failing, which is the one span no history
accounts for.

The cost is bounded memory: a derived number only covers the
ticks the execution still retains (`RetainedTicks`), so a gap
scrolls out of the headline instead of persisting for the
process lifetime.

**Why:** a counter accumulated in a struct field resets when a
process restarts and diverges between the two instances, so
the same page shows two different numbers depending on which
one answered — which contradicts the premise that everything
comes from Temporal.

**How to apply:** before adding a number to the snapshot, ask
which instance could compute it. If both must agree, derive it
from the workflow history. If only one can know it, label it
as that instance's observation. See [The demo UI shows only
measured values](feedback_only_measured_values.md).
