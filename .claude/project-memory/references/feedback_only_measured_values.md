---
name: The demo UI shows only measured values
description: >-
  Every identifier and outcome on the page comes from
  /api/state; an unmeasured value reads as unknown
type: feedback
---

# The demo UI shows only measured values

Every value the demo page displays comes from the
`/api/state` contract — identifiers included. The
workflow ID is `heartbeat` and the contract carries no
run id, so no run id appears on the screen.

A value the backend could not measure reads as `unknown`
or `—`, paired with the detail explaining why. The
backend reports `clientCall.outcome: ""` when the peer
frontend is silent, and the card renders `unknown` over
that detail rather than one of the four real outcomes
(`served here`, `forwarded`, `refused`,
`forward failed`).

**Why:** the page exists to show what the two clusters
actually do during a failover, so an invented identifier
or a fabricated outcome makes the whole screen
untrustworthy — a reader has no way to tell which parts
were observed. A blank value is just as bad: it reads as
a rendering bug and hides the real finding, which is that
the peer never answered.

**How to apply:** when adding a field to a card, source
it from the contract and give it an explicit fallback for
the unmeasured case. State the reason in a short comment
next to the fallback.
