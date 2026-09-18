---
name: Creation is parallel, deletion is sequential
description: >-
  `task up` creates both clusters concurrently through Task's
  deps; `task down` deletes them in order, kind's kubeconfig
  lock being unsafe under two concurrent deletions
type: project
---

# Creation is parallel, deletion is sequential

`task up` calls `clusters-create`, whose only content is
`deps: [a:create, b:create]`. Task runs deps concurrently, so
the two `create` chains — kind, network attach, Flux install,
Flux bootstrap, Flux reconciliation — overlap. `task down`
calls `clusters-delete`, which is built from `cmds` instead:
`a:delete`, then `b:delete`.

**Why creation overlaps:** the two clusters are independent
until `xdc-ready`. Nothing in one cluster's creation reads
anything from the other: peering, namespace creation and
failover are the only cross-cluster operations, and they all
come later. The wall-clock cost of `task up` is dominated by
the two Flux reconciliations, which overlap this way.

**Why deletion is ordered:** every kind command that creates
or deletes a cluster finishes by editing `~/.kube/config`,
which kind guards with an exclusive `~/.kube/config.lock`
taken without a retry. Deleting a cluster is near-instant, so
two deletions started together reach that edit together and
the loser dies with "failed to lock config file". That
failure takes the rest of `down` with it: `registry-down` and
`net-delete` never run, and the shared network survives with
the registry still attached. `down` is also the `teardown`
hook of a Casper workspace, so nobody is watching it. Two
deletions in a row cost the few seconds a deletion takes.

Swallowing the lock error is the rejected option, because a
teardown that reports success while leaving a network behind
is worse than one that fails.

The same lock is reachable on the way up, and there the race
is accepted: creation takes minutes and the two kubeconfig
writes land at unrelated moments, while serialising the pair
would give up the overlap `clusters-create` exists for. A
comment on `kind-create` in `taskfiles/cluster.yml` records
that risk where it surfaces, with the recovery — `kind export
kubeconfig --name` for the cluster left without a context,
then another `task up`.

The one shared resource is the container network, and
`net-ensure`, the step of the `create` chain that provides
it, is safe to call from both at once. Its `status:` guard
and its `network create` are two steps, so both callers can
find the network missing and both go on to create it; the
create falls back to an existence check, a network that
exists being the end state asked for. `clusters-create` is
therefore sound on its own, as is any other parallel path.

`task up` calls `a:net-ensure` before `clusters-create`
anyway, the same way `up-dev` does before starting the
registry. On that path it is about the output rather than
correctness: the network being there already, both
concurrent copies no-op on their `status:` guard and no
refused create is reported.

Deletion needs no such step up front: `kind delete cluster`
removes only its own cluster's node containers, and the
network is removed after `clusters-delete` by `net-delete`.

**How to apply:** `net-ensure` stays part of the per-cluster
`create` chain in `taskfiles/cluster.yml`, so deploying a
single cluster on its own still works. Everything after
creation — `xdc-ready`, `xdc-connect`, `namespace-create`,
`demo-up`, `info` — is genuinely ordered and stays serial in
`cmds`, and so does the whole of `down`: `demo-down-best-effort`
runs first, `clusters-delete` walks the two clusters in turn,
and `registry-down` precedes `net-delete`.
