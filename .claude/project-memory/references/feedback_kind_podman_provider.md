---
name: Cluster existence is probed through the container runtime
description: >-
  `kind get clusters` is unusable on Podman 6, so idempotency
  checks ask the container runtime directly
type: feedback
---

# Cluster existence is probed through the container runtime

The `kind-create` task decides whether a cluster already
exists with `<runtime> container inspect
<cluster>-control-plane`, not with `kind get clusters`.

**Why:** on Podman 6, `kind get clusters` fails outright.
kind asks Podman for a Go-templated label
(`podman ps --format '{{index .Labels "..."}}'`) and Podman
answers `cannot index slice/array with type string`, exit
125. Any `status:` precondition built on that command is
permanently false, so the task loses its idempotency check
and a second `task up` tries to re-create a live cluster.
Inspecting the control-plane container is equivalent, works
on both Docker and Podman, and matches how `net-attach`
already probes the shared network.

**How to apply:** keep runtime-native probes in the
`status:` preconditions of `taskfiles/cluster.yml`. A
`kind get clusters | grep` check reads as more idiomatic and
is a tempting cleanup — it is a regression on Podman. If
kind and Podman ever agree again, verify the command against
a live cluster before switching back.
