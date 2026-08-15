// Package state assembles the snapshot the page renders and holds the health
// decision Traefik probes.
//
// Nothing in here performs I/O: it folds observations into a view, which is why
// the assembly and the health predicate can be tested on their own.
package state

import (
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
)

// Roles a cluster can hold on a card.
const (
	RoleActive      = "active"
	RoleStandby     = "standby"
	RoleUnreachable = "unreachable"
)

// Outcomes of the measured client call.
const (
	OutcomeServedHere    = "served here"
	OutcomeForwarded     = "forwarded"
	OutcomeRefused       = "refused"
	OutcomeForwardFailed = "forward failed"
)

// States a second of the ribbon can be in.
//
// There are three because "no tick" and "no reading" are different findings:
// one says service stopped, the other says the frontend could not tell.
const (
	RibbonTick    = "tick"
	RibbonGap     = "gap"
	RibbonUnknown = "unknown"
)

// RibbonWindow is how much of the recent past the ribbon holds, one slot per
// second. It is the span the execution retains ticks for, because both the
// ribbon and the gap figures shown beside it are drawn from those ticks: a
// second the ribbon still draws has to be a second they still cover.
const RibbonWindow = heartbeat.RetainedWindow

// Snapshot is the whole state of the demo as one frontend sees it. It is the
// body of GET /api/state and the only contract the page depends on.
type Snapshot struct {
	ServedBy       string    `json:"servedBy"`
	ReadingCluster string    `json:"readingCluster"`
	GeneratedAt    time.Time `json:"generatedAt"`
	ActiveCluster  string    `json:"activeCluster"`
	Namespace      string    `json:"namespace"`

	Tick int `json:"tick"`

	// LongestGapMs and Gaps come from the intervals between the ticks the
	// execution still retains, timed by the workflow itself. Both frontends
	// therefore report the same interruption, and a restarted one reports it
	// too — the premise of the screen is that everything on it comes from
	// Temporal, which a counter held in one process would break.
	LongestGapMs int64 `json:"longestGapMs"`
	Gaps         int   `json:"gaps"`

	Failovers int `json:"failovers"`

	// Execution is the heartbeat's own health, which every other reading on
	// this page would otherwise render as an unreachable cluster: an execution
	// that cannot complete its workflow task stops the counter and leaves the
	// query unanswered, exactly as a cluster that is gone does.
	Execution Execution `json:"execution"`

	Ribbon   []RibbonSlot     `json:"ribbon"`
	Ticks    []heartbeat.Tick `json:"ticks"`
	Marks    []Mark           `json:"marks"`
	Clusters []Cluster        `json:"clusters"`
}

// Execution is what the cluster reports about the heartbeat execution itself,
// as opposed to what the execution reports about the service.
type Execution struct {
	// Known separates an execution nobody could read from one that answered:
	// nothing below is a claim unless the read came back.
	Known bool `json:"known"`

	// Running reports an open execution under the heartbeat's workflow ID.
	Running bool `json:"running"`

	// Advancing is false while the workflow task is being retried. The
	// execution cannot process that task, so it records no further tick — a
	// condition only a human clears, by terminating the execution so a fresh
	// one starts.
	Advancing bool `json:"advancing"`

	// WorkflowTaskAttempt is the attempt number of the workflow task waiting to
	// be completed. It is zero when none is pending, and zero on an unread
	// execution, which Known is there to tell apart.
	WorkflowTaskAttempt int32 `json:"workflowTaskAttempt"`
}

// RibbonSlot is one second of the recent past, coloured by the cluster that
// executed that second's tick.
type RibbonSlot struct {
	At time.Time `json:"at"`

	// Cluster names the cluster that executed the tick, and is empty unless
	// State is RibbonTick.
	Cluster string `json:"cluster"`

	// State is one of RibbonTick, RibbonGap or RibbonUnknown.
	State string `json:"state"`
}

// Mark is one failover, placed on the ribbon's time axis.
type Mark struct {
	At      time.Time `json:"at"`
	Cluster string    `json:"cluster"`
	Version int64     `json:"version"`

	// Unplanned reports that service stopped around this failover. No API says
	// whether a promotion was planned; a graceful handover keeps the ticks
	// flowing, so a gap on the ribbon at this instant is the only observable
	// difference between the two.
	Unplanned bool `json:"unplanned"`
}

// Cluster is one card. A frontend fills only the card of the cluster it is
// attached to; the other card is whatever its peer reported about itself.
type Cluster struct {
	Name string `json:"name"`
	Role string `json:"role"`

	// Reachable reports that this cluster's Temporal API answered the frontend
	// attached to it.
	Reachable bool `json:"reachable"`

	// FailoverVersion is nil when this cluster's namespace read failed. Nothing
	// was read, and a zero on the card would read as a version the cluster
	// actually holds.
	FailoverVersion *int64 `json:"failoverVersion"`

	// HistoryBehindMs is the age of the newest heartbeat event this cluster
	// holds, and nil when the history read did not come back — a zero there
	// would read as the freshest copy possible, which is what an execution with
	// no history yet would otherwise report. It is history freshness, measured
	// the way any observer would measure it, and deliberately not called a
	// replication lag: no API reports one.
	HistoryBehindMs *int64 `json:"historyBehindMs"`

	// IsHistorySource reports that this cluster wrote the newest event it holds.
	IsHistorySource bool `json:"isHistorySource"`

	// PeerLinkKnown separates a link this frontend resolved from one it could
	// not. The cluster listing is a read of its own, so a cluster that answers
	// everything else can still leave the link unread, and the two flags below
	// are only claims when this one is true.
	PeerLinkKnown          bool `json:"peerLinkKnown"`
	PeerConnectionEnabled  bool `json:"peerConnectionEnabled"`
	PeerReplicationEnabled bool `json:"peerReplicationEnabled"`

	ClientCall ClientCall `json:"clientCall"`

	// PollersKnown separates an empty poller list from an unobserved one. Only
	// the frontend attached to a cluster can see that cluster's task queue, so
	// a silent peer leaves this false and the page must not claim the worker is
	// gone.
	PollersKnown bool     `json:"pollersKnown"`
	Pollers      []Poller `json:"pollers"`

	TicksPerMin int `json:"ticksPerMin"`
}

// ClientCall is the measured outcome of the one read Temporal forwards.
type ClientCall struct {
	// Outcome is one of the Outcome constants, or empty when no call was made
	// from the frontend attached to this cluster.
	Outcome   string `json:"outcome"`
	LatencyMs int64  `json:"latencyMs"`
	Detail    string `json:"detail"`
}

// Poller is a worker the cluster has seen poll the task queue.
type Poller struct {
	Identity   string `json:"identity"`
	LastSeenMs int64  `json:"lastSeenMs"`
}
