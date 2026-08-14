---
name: Workers bind to one cluster, clients do not
description: >-
  `selected-apis-forwarding` forwards client APIs to the
  active cluster, never a worker's task-queue poll
type: project
---

# Workers bind to one cluster, clients do not

`dcRedirectionPolicy: selected-apis-forwarding` forwards
only the state-effecting client APIs from a standby cluster
to the active one: `StartWorkflowExecution`,
`SignalWorkflowExecution`, `UpdateWorkflowExecution`,
`RequestCancelWorkflowExecution`,
`TerminateWorkflowExecution`, `ResetWorkflowExecution`,
`QueryWorkflow`, and their standalone activity and Nexus
equivalents. The authoritative list is
`selectedAPIsForwardingRedirectionPolicyWhitelistedAPIs` in
`common/rpc/interceptor/dc_redirection_policy.go` of
`temporalio/temporal`.

`PollWorkflowTaskQueue`, `PollActivityTaskQueue` and every
`Respond*` API are absent from that list. A worker is handed
tasks solely by the cluster it connects to, so any
demonstration involving workers runs one against each
cluster, and `task info` reports which side currently holds
the namespace.

The `globalAPIResponses` map in
`common/rpc/interceptor/redirection.go` is a false friend:
it does contain the polls, and read as the forwarding
allowlist it yields the opposite conclusion. It enumerates
the APIs eligible for redirection under
`all-apis-forwarding`, a different policy.

**Why:** a worker on the standby side long-polls
indefinitely — no error, no task, and every appearance of
health — so the symptom is silent and gets attributed to the
wrong layer. Failover is transparent to clients and never to
workers. The distinction costs a trip into the server source
to re-establish, and the false friend makes a confident
wrong answer likely.

**How to apply:** pin a worker to a specific cluster and
expect it to idle for as long as that cluster is standby,
rather than relying on redirection to reach the active side.
When documenting or diagramming failover, state the client
case and the worker case separately — conflating them is the
default mistake. See [Shared vs per-cluster
configuration](project_config_split.md) for where the
policy itself is set.
