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
// It owns the running measurements no single cycle can hold — the ribbon, the
// recorded past — and it is safe for the HTTP handlers to read at any time.
type Builder struct {
	instance  string
	cluster   string
	namespace string

	mu     sync.Mutex
	latest Snapshot

	ribbon      []RibbonSlot
	lastTickAt  time.Time
	lastCluster string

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
	b.recordTicks(now, obs.Query)
	b.recordSecond(now, obs.Query.Err == nil)
	b.rememberFailovers(obs)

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
		Ribbon:         nonNil(slices.Clone(b.ribbon)),
		Ticks:          nonNil(slices.Clone(b.ticks)),
		Marks:          nonNil(slices.Clone(b.marks)),
		Clusters:       orderCards(b.localCard(obs, now, active), peerCard(peer, peerName)),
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
func (b *Builder) recordTicks(now time.Time, reading temporalx.QueryReading) {
	if reading.Err != nil {
		return
	}
	if reading.State.Tick > b.tick {
		b.lastTickAt = now
		b.lastCluster = newestTickCluster(reading.State)
	}
	b.tick = reading.State.Tick
	b.ticks = reading.State.Ticks
}

// recordSecond places the current second on the ribbon and fills every second
// the loop skipped.
//
// The ribbon is what this instance watched happen, second by second, on its own
// clock: a tick counts for the second the frontend saw the counter advance. A
// second the loop skipped had no watcher, so it is filled as unobserved rather
// than inferred from the tick times the execution carries.
func (b *Builder) recordSecond(now time.Time, observed bool) {
	switch {
	case len(b.ribbon) == 0:
		b.ribbon = append(b.ribbon, b.slotAt(now, observed))

	case now.After(b.ribbon[len(b.ribbon)-1].At):
		start := b.ribbon[len(b.ribbon)-1].At.Add(time.Second)
		// Only the window's worth of skipped seconds is worth drawing; the rest
		// would be trimmed away on the next line anyway.
		if earliest := now.Add(-RibbonWindow); start.Before(earliest) {
			start = earliest
		}
		for at := start; at.Before(now); at = at.Add(time.Second) {
			b.ribbon = append(b.ribbon, b.slotAt(at, false))
		}
		b.ribbon = append(b.ribbon, b.slotAt(now, observed))

	default:
		// A second cycle inside the same second refreshes that second rather
		// than opening another slot. A reading already taken for it stands: the
		// second was watched, whatever a later call inside it came back with.
		last := len(b.ribbon) - 1
		watched := observed || b.ribbon[last].State != RibbonUnknown
		b.ribbon[last] = b.slotAt(now, watched)
	}
	b.ribbon = trimRibbon(b.ribbon, now)
}

// slotAt draws one second, silent or not.
//
// A second whose counter reading failed is unknown, not healthy: the frontend
// holds no evidence either way, and a bar in the serving cluster's colour would
// claim a second of service nobody watched. A second that was read keeps the
// colour of the cluster that was serving, until the silence outlasts the
// threshold and becomes a real stop.
func (b *Builder) slotAt(at time.Time, observed bool) RibbonSlot {
	switch {
	case !observed:
		return RibbonSlot{At: at, State: RibbonUnknown}
	case b.lastTickAt.IsZero() || at.Sub(b.lastTickAt) > gapThreshold:
		return RibbonSlot{At: at, State: RibbonGap}
	default:
		return RibbonSlot{At: at, Cluster: b.lastCluster, State: RibbonTick}
	}
}

// gapAnalysis measures the interruptions from the intervals between the ticks
// the execution recorded.
//
// The times come out of the workflow's own history, so both frontends compute
// the same answer and a restarted one keeps computing it. A counter
// accumulated in the process would instead report that process's uptime, and
// the two instances would show a viewer two different numbers for one service.
func gapAnalysis(ticks []heartbeat.Tick) (gaps int, longest time.Duration) {
	for i := 1; i < len(ticks); i++ {
		previous, current := ticks[i-1].At, ticks[i].At
		// An interval needs both of its ends to be a measurement.
		if previous.IsZero() || current.IsZero() {
			continue
		}
		if interval := current.Sub(previous); interval > gapThreshold {
			gaps++
			longest = max(longest, interval)
		}
	}
	return gaps, longest
}

// rememberFailovers resolves the namespace's failover history into the markers
// the ribbon draws.
func (b *Builder) rememberFailovers(obs temporalx.Observation) {
	if obs.NamespaceErr != nil {
		return
	}
	b.failovers = len(obs.Namespace.Failovers)

	marks := make([]Mark, 0, len(obs.Namespace.Failovers))
	for _, failover := range obs.Namespace.Failovers {
		at := failover.At.UTC()
		// The verdict sticks: once the frontend has seen service stop around a
		// marker, scrolling that second out of the ribbon does not undo it.
		if b.stoppedAround(at) {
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
func (b *Builder) stoppedAround(at time.Time) bool {
	for _, slot := range b.ribbon {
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
func (b *Builder) localCard(obs temporalx.Observation, now time.Time, active string) Cluster {
	reachable := obs.NamespaceErr == nil
	card := Cluster{
		Name:         b.cluster,
		Role:         roleOf(active, b.cluster, reachable),
		Reachable:    reachable,
		ClientCall:   clientCallOf(obs.Query, active, b.cluster, reachable),
		PollersKnown: obs.PollersErr == nil,
		Pollers:      pollersOf(obs.Pollers, now),
		TicksPerMin:  b.ticksPerMin(b.cluster, now),
	}
	if reachable {
		version := obs.Namespace.FailoverVersion
		card.FailoverVersion = &version
	}
	if obs.HistoryErr == nil {
		card.HistoryBehindMs = max(now.Sub(obs.History.EventAt).Milliseconds(), 0)
		source := temporalx.ClusterForVersion(obs.History.Version, b.info.FailoverVersionIncrement, b.clusters)
		card.IsHistorySource = source != "" && source == b.cluster
	}
	if link, ok := peerLink(obs.Clusters, b.cluster); ok {
		card.PeerConnectionEnabled = link.ConnectionEnabled
		card.PeerReplicationEnabled = link.ReplicationEnabled
	}
	return card
}

// ticksPerMin counts the seconds of the last minute during which the given
// cluster was serving the heartbeat.
func (b *Builder) ticksPerMin(cluster string, now time.Time) int {
	if cluster == "" {
		return 0
	}
	cutoff := now.Add(-time.Minute)
	count := 0
	for _, slot := range b.ribbon {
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
// names the cluster that answered it.
//
// The failures are told apart by what else this cluster answered:
// OutcomeForwardFailed names a cluster that took the call and could not relay
// it, a claim only a cluster whose other reads came back supports. A cluster
// that answered nothing declined the call outright, which is OutcomeRefused.
func clientCallOf(reading temporalx.QueryReading, active, cluster string, reachable bool) ClientCall {
	call := ClientCall{LatencyMs: reading.Latency.Milliseconds()}
	switch {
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

// trimRibbon drops the seconds that fell out of the window. The copy keeps the
// backing array from growing for the life of the process.
func trimRibbon(ribbon []RibbonSlot, now time.Time) []RibbonSlot {
	cutoff := now.Add(-RibbonWindow)
	first := 0
	for first < len(ribbon) && !ribbon[first].At.After(cutoff) {
		first++
	}
	return slices.Clone(ribbon[first:])
}

func newestTickCluster(s heartbeat.State) string {
	if len(s.Ticks) == 0 {
		return ""
	}
	return s.Ticks[len(s.Ticks)-1].Cluster
}

// nonNil keeps an empty list rendering as [] rather than null, so the page can
// iterate without a guard.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
