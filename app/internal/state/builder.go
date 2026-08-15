package state

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
)

// gapThreshold is how long the heartbeat has to stay silent before a second
// counts as a gap.
//
// One tick a second and one poll a second never stay in phase, so the odd cycle
// without an advance is jitter rather than an interruption. The threshold spans
// several tick periods, so only a real stop of service shows.
const gapThreshold = 3 * time.Second

// markWindow absorbs the disagreement between the frontend's clock and the
// cluster's when placing a failover marker against the ribbon.
const markWindow = 5 * time.Second

// Builder folds a stream of poll cycles into the snapshot the page renders.
//
// It owns what no single cycle holds — the execution's recorded past and the
// verdicts drawn from it — and it is safe for the HTTP handlers to read at any
// time.
type Builder struct {
	instance  string
	cluster   string
	namespace string

	mu     sync.Mutex
	latest Snapshot

	// The execution's recorded past survives a failed read: a tick that
	// happened, or a failover that landed, does not un-happen because one poll
	// timed out. The active cluster is deliberately not kept — naming a stale
	// one is the single claim this page must never make.
	tick      int
	ticks     []heartbeat.Tick
	marks     []Mark
	unplanned map[int64]bool
	failovers int

	// Cluster identity constants and group membership hold for a cluster's
	// whole life, so the last successful read keeps the version arithmetic
	// working through an outage.
	info     temporalx.ClusterInfo
	clusters []temporalx.PeerLink
	peerName string
}

// NewBuilder starts the assembly for one frontend instance.
func NewBuilder(instance, cluster, namespace string) *Builder {
	return &Builder{
		instance:  instance,
		cluster:   cluster,
		namespace: namespace,
		unplanned: make(map[int64]bool),
		latest: Snapshot{
			ServedBy:       instance,
			ReadingCluster: cluster,
			Namespace:      namespace,
			Ribbon:         []RibbonSlot{},
			Ticks:          []heartbeat.Tick{},
			Marks:          []Mark{},
			Clusters:       []Cluster{},
		},
	}
}

// Latest returns the most recent snapshot. Before the first cycle completes it
// names no active cluster, which stands the instance down.
func (b *Builder) Latest() Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.latest
}

// Update folds one poll cycle into the snapshot and returns it. A nil peer
// snapshot means the peer frontend did not answer.
func (b *Builder) Update(obs temporalx.Observation, peer *Snapshot) Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := obs.At.UTC().Truncate(time.Second)
	b.rememberTopology(obs)
	b.recordTicks(obs.Query)

	ribbon := buildRibbon(now, b.ticks, obs.Query.Err == nil)
	b.rememberFailovers(obs, ribbon)
	gaps, longestGap := gapAnalysis(b.ticks)

	active := obs.Namespace.ActiveCluster
	if obs.NamespaceErr != nil {
		active = ""
	}
	peerName := b.peerName
	if peerName == "" && peer != nil {
		peerName = peer.ReadingCluster
	}

	b.latest = Snapshot{
		ServedBy:       b.instance,
		ReadingCluster: b.cluster,
		GeneratedAt:    now,
		ActiveCluster:  active,
		Namespace:      b.namespace,
		Tick:           b.tick,
		LongestGapMs:   longestGap.Milliseconds(),
		Gaps:           gaps,
		Failovers:      b.failovers,
		Execution:      executionHealth(obs),
		Ribbon:         nonNil(ribbon),
		Ticks:          nonNil(slices.Clone(b.ticks)),
		Marks:          nonNil(slices.Clone(b.marks)),
		Clusters:       orderCards(b.localCard(obs, now, active, ribbon), peerCard(peer, peerName)),
	}
	return b.latest
}

func (b *Builder) rememberTopology(obs temporalx.Observation) {
	if obs.InfoErr == nil {
		b.info = obs.Info
	}
	if obs.ClustersErr == nil && len(obs.Clusters) > 0 {
		b.clusters = obs.Clusters
		if link, ok := peerLink(obs.Clusters, b.cluster); ok {
			b.peerName = link.Name
		}
	}
}

// recordTicks folds the query result in. The tick list only ever moves forward,
// so a failed read leaves the previously recorded past in place.
func (b *Builder) recordTicks(reading temporalx.QueryReading) {
	if reading.Err != nil {
		return
	}
	b.tick = reading.State.Tick
	b.ticks = reading.State.Ticks
}

// buildRibbon draws the window ending at now out of the ticks the execution
// retains.
//
// The ribbon is derived for the same reason the gap figures beside it are: the
// tick times are taken with the workflow's own clock and replay verbatim, so an
// instance that started a second ago and one that has been polling for an hour
// describe the same window. A strip accumulated from what a process happened to
// watch would instead shrink to that process's uptime, and the two frontends
// would show a viewer two different histories of one service.
//
// read is the current cycle's query answering. It settles the seconds past the
// newest recorded tick and nothing else, since the answer carries the whole
// retained history and therefore accounts for every second before it.
func buildRibbon(now time.Time, ticks []heartbeat.Tick, read bool) []RibbonSlot {
	recorded := timedTicks(ticks)
	if len(recorded) == 0 {
		// The execution accounts for no second at all, and this instance's own
		// memory is not evidence, so the strip stays empty.
		return nil
	}

	start := recorded[0].At.Truncate(time.Second)
	if earliest := now.Add(-RibbonWindow); start.Before(earliest) {
		start = earliest
	}

	slots := make([]RibbonSlot, 0, int(RibbonWindow/time.Second)+1)
	next := 0
	for at := start; !at.After(now); at = at.Add(time.Second) {
		// The tick this second is measured against is the first one it has not
		// already passed.
		for next < len(recorded) && recorded[next].At.Truncate(time.Second).Before(at) {
			next++
		}
		switch {
		case next == len(recorded):
			slots = append(slots, slotAfter(at, recorded[next-1], read))
		case recorded[next].At.Truncate(time.Second).Equal(at):
			slots = append(slots, RibbonSlot{At: at, Cluster: recorded[next].Cluster, State: RibbonTick})
		default:
			slots = append(slots, slotBetween(at, recorded[next-1], recorded[next]))
		}
	}
	return slots
}

// slotBetween draws a second the execution recorded a tick on either side of.
// The interval decides, on the threshold the gap figures use, whether the
// heartbeat was silent through that second or merely out of phase with it.
func slotBetween(at time.Time, previous, next heartbeat.Tick) RibbonSlot {
	if silent(next.At.Sub(previous.At)) {
		return RibbonSlot{At: at, State: RibbonGap}
	}
	return RibbonSlot{At: at, Cluster: previous.Cluster, State: RibbonTick}
}

// slotAfter draws a second past the newest recorded tick.
//
// A query that answered proves the heartbeat recorded nothing for that second,
// so the silence is the service's and the threshold tells a stop from the
// jitter between two one-second cadences. A query that did not answer proves
// nothing either way, which is what unknown is for: a coloured bar there would
// claim a second this instance never saw.
func slotAfter(at time.Time, newest heartbeat.Tick, read bool) RibbonSlot {
	switch {
	case !read:
		return RibbonSlot{At: at, State: RibbonUnknown}
	case silent(at.Sub(newest.At)):
		return RibbonSlot{At: at, State: RibbonGap}
	default:
		return RibbonSlot{At: at, Cluster: newest.Cluster, State: RibbonTick}
	}
}

// silent reports a stretch without a tick as an interruption of service. The
// ribbon and the gap figures share it, so a second drawn as a gap is a second
// the headline above it counts.
func silent(interval time.Duration) bool {
	return interval > gapThreshold
}

// gapAnalysis measures the interruptions from the intervals between the ticks
// the execution recorded.
//
// The times come out of the workflow's own history, so both frontends compute
// the same answer and a restarted one keeps computing it. A counter
// accumulated in the process would instead report that process's uptime, and
// the two instances would show a viewer two different numbers for one service.
func gapAnalysis(ticks []heartbeat.Tick) (gaps int, longest time.Duration) {
	recorded := timedTicks(ticks)
	for i := 1; i < len(recorded); i++ {
		if interval := recorded[i].At.Sub(recorded[i-1].At); silent(interval) {
			gaps++
			longest = max(longest, interval)
		}
	}
	return gaps, longest
}

// timedTicks keeps the ticks that carry a time. A tick without one places
// nothing on the ribbon and bounds no interval.
func timedTicks(ticks []heartbeat.Tick) []heartbeat.Tick {
	timed := make([]heartbeat.Tick, 0, len(ticks))
	for _, tick := range ticks {
		if !tick.At.IsZero() {
			timed = append(timed, tick)
		}
	}
	return timed
}

// executionHealth reports what the cluster said about the heartbeat execution
// itself.
//
// A read that did not come back leaves every field unknown rather than false:
// claiming the workflow is stuck when nobody could ask is the same fabrication
// as a card naming an outcome it never measured.
func executionHealth(obs temporalx.Observation) Execution {
	if obs.ExecutionErr != nil {
		return Execution{}
	}
	attempt := obs.Execution.PendingTaskAttempt
	return Execution{
		Known:   true,
		Running: obs.Execution.Running,
		// A workflow task past its first attempt is one the execution keeps
		// failing to complete, so it records no further tick and answers no
		// further query.
		Advancing:           obs.Execution.Running && attempt <= 1,
		WorkflowTaskAttempt: attempt,
	}
}

// rememberFailovers resolves the namespace's failover history into the markers
// the ribbon draws.
func (b *Builder) rememberFailovers(obs temporalx.Observation, ribbon []RibbonSlot) {
	if obs.NamespaceErr != nil {
		return
	}
	b.failovers = len(obs.Namespace.Failovers)

	marks := make([]Mark, 0, len(obs.Namespace.Failovers))
	for _, failover := range obs.Namespace.Failovers {
		at := failover.At.UTC()
		// The verdict sticks: once the frontend has seen service stop around a
		// marker, scrolling that second out of the ribbon does not undo it.
		if stoppedAround(ribbon, at) {
			b.unplanned[failover.Version] = true
		}
		marks = append(marks, Mark{
			At:        at,
			Cluster:   temporalx.ClusterForVersion(failover.Version, b.info.FailoverVersionIncrement, b.clusters),
			Version:   failover.Version,
			Unplanned: b.unplanned[failover.Version],
		})
	}
	b.marks = marks
}

// stoppedAround reports whether the ribbon shows service stopped around an
// instant. No API says whether a promotion was planned, and a graceful handover
// keeps the ticks flowing, so this is the only observable difference.
func stoppedAround(ribbon []RibbonSlot, at time.Time) bool {
	for _, slot := range ribbon {
		if slot.State == RibbonGap && within(slot.At, at, markWindow) {
			return true
		}
	}
	return false
}

// within reports whether two instants are no further apart than a tolerance,
// in either direction.
func within(a, b time.Time, tolerance time.Duration) bool {
	return a.Sub(b) <= tolerance && b.Sub(a) <= tolerance
}

// localCard fills the card of the cluster this frontend is attached to. It is
// the only card this process is entitled to fill.
func (b *Builder) localCard(obs temporalx.Observation, now time.Time, active string, ribbon []RibbonSlot) Cluster {
	reachable := obs.NamespaceErr == nil
	card := Cluster{
		Name:         b.cluster,
		Role:         roleOf(active, b.cluster, reachable),
		Reachable:    reachable,
		ClientCall:   clientCallOf(obs.Query, active, b.cluster, reachable),
		PollersKnown: obs.PollersErr == nil,
		Pollers:      pollersOf(obs.Pollers, now),
		TicksPerMin:  ticksPerMin(ribbon, b.cluster, now),
	}
	if reachable {
		version := obs.Namespace.FailoverVersion
		card.FailoverVersion = &version
	}
	if obs.HistoryErr == nil {
		behind := max(now.Sub(obs.History.EventAt).Milliseconds(), 0)
		card.HistoryBehindMs = &behind
		source := temporalx.ClusterForVersion(obs.History.Version, b.info.FailoverVersionIncrement, b.clusters)
		card.IsHistorySource = source != "" && source == b.cluster
	}
	if link, ok := peerLink(b.clusters, b.cluster); ok {
		card.PeerLinkKnown = true
		card.PeerConnectionEnabled = link.ConnectionEnabled
		card.PeerReplicationEnabled = link.ReplicationEnabled
	}
	return card
}

// ticksPerMin counts the seconds of the last minute during which the given
// cluster was serving the heartbeat.
func ticksPerMin(ribbon []RibbonSlot, cluster string, now time.Time) int {
	if cluster == "" {
		return 0
	}
	cutoff := now.Add(-time.Minute)
	count := 0
	for _, slot := range ribbon {
		if slot.State == RibbonTick && slot.Cluster == cluster && slot.At.After(cutoff) {
			count++
		}
	}
	return count
}

// peerCard is the card the peer frontend filled for itself, taken verbatim.
//
// Nothing here is re-measured: only the frontend attached to a cluster can see
// that cluster's task queue, and a card assembled from a distance would state
// what this process cannot know.
func peerCard(peer *Snapshot, name string) Cluster {
	if peer != nil {
		for _, card := range peer.Clusters {
			if card.Name == peer.ReadingCluster {
				return card
			}
		}
	}
	return Cluster{
		Name:      name,
		Role:      RoleUnreachable,
		Reachable: false,
		// The pollers stay unknown rather than empty, and the client call has
		// no outcome at all: the peer frontend is the only observer that could
		// have measured either.
		PollersKnown: false,
		Pollers:      []Poller{},
		ClientCall:   ClientCall{Detail: "the peer frontend did not answer"},
	}
}

// clientCallOf reads the measured query call.
//
// A query is the one request Temporal forwards to the active cluster, so its
// own result decides what the card reports. The active cluster's name only
// separates the two shapes of success, because nothing in a query response
// names the cluster that answered it — so a success with no active cluster to
// compare against is a call whose shape nobody measured.
//
// The failures are told apart by what else this cluster answered:
// OutcomeForwardFailed names a cluster that took the call and could not relay
// it, a claim only a cluster whose other reads came back supports. A cluster
// that answered nothing declined the call outright, which is OutcomeRefused.
func clientCallOf(reading temporalx.QueryReading, active, cluster string, reachable bool) ClientCall {
	call := ClientCall{LatencyMs: reading.Latency.Milliseconds()}
	switch {
	case reading.Err == nil && active == "":
		// The namespace read is what names the active cluster, so without it the
		// call fits neither shape of success and the card claims neither.
		call.Detail = "the namespace was not read"
	case reading.Err == nil && active == cluster:
		call.Outcome = OutcomeServedHere
	case reading.Err == nil:
		call.Outcome = OutcomeForwarded
	case reading.Refused || !reachable:
		call.Outcome = OutcomeRefused
		call.Detail = reading.Err.Error()
	default:
		call.Outcome = OutcomeForwardFailed
		call.Detail = reading.Err.Error()
	}
	return call
}

func roleOf(active, cluster string, reachable bool) string {
	switch {
	case !reachable:
		return RoleUnreachable
	case active == cluster:
		return RoleActive
	default:
		return RoleStandby
	}
}

func pollersOf(pollers []temporalx.Poller, now time.Time) []Poller {
	out := make([]Poller, 0, len(pollers))
	for _, p := range pollers {
		out = append(out, Poller{
			Identity:   p.Identity,
			LastSeenMs: max(now.Sub(p.LastSeen).Milliseconds(), 0),
		})
	}
	return out
}

// peerLink picks the other cluster of the replication group.
func peerLink(clusters []temporalx.PeerLink, mine string) (temporalx.PeerLink, bool) {
	for _, c := range clusters {
		if c.Name != mine {
			return c, true
		}
	}
	return temporalx.PeerLink{}, false
}

// orderCards gives the page a stable order to rely on. A card whose cluster has
// never been named sorts last, which only happens before the first successful
// cluster listing.
func orderCards(cards ...Cluster) []Cluster {
	slices.SortFunc(cards, func(a, b Cluster) int {
		switch {
		case a.Name == b.Name:
			return 0
		case a.Name == "":
			return 1
		case b.Name == "":
			return -1
		default:
			return strings.Compare(a.Name, b.Name)
		}
	})
	return cards
}

// nonNil keeps an empty list rendering as [] rather than null, so the page can
// iterate without a guard.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
