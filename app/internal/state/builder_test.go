package state_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
)

const (
	clusterA = "cluster-a"
	clusterB = "cluster-b"

	// failoverIncrement is the group-wide constant the version arithmetic
	// relies on; cluster-a owns residue 1 and cluster-b residue 2.
	failoverIncrement = 10
)

var (
	epoch = time.Date(2026, 8, 14, 10, 0, 0, 0, time.UTC)

	group = []temporalx.PeerLink{
		{Name: clusterA, InitialFailoverVersion: 1, ConnectionEnabled: true, ReplicationEnabled: true},
		{Name: clusterB, InitialFailoverVersion: 2, ConnectionEnabled: true, ReplicationEnabled: true},
	}
)

// observation builds a healthy cycle: the cluster answers everything and the
// heartbeat has just ticked.
func observation(at time.Time, active string, tick int, tickCluster string) temporalx.Observation {
	return temporalx.Observation{
		At:        at,
		Info:      temporalx.ClusterInfo{Name: active, FailoverVersionIncrement: failoverIncrement},
		Namespace: temporalx.NamespaceState{ActiveCluster: active, FailoverVersion: 11},
		Clusters:  group,
		Pollers:   []temporalx.Poller{{Identity: "worker-a", LastSeen: at.Add(-300 * time.Millisecond)}},
		History:   temporalx.HistoryTail{EventAt: at.Add(-400 * time.Millisecond), Version: 11},
		Query: temporalx.QueryReading{
			State: heartbeat.State{
				Tick:  tick,
				Ticks: []heartbeat.Tick{{N: tick, Cluster: tickCluster, At: at}},
			},
			Latency: 11 * time.Millisecond,
		},
	}
}

func TestUpdateFillsTheLocalCard(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	snapshot := b.Update(observation(epoch, clusterA, 1284, clusterA), nil)

	if snapshot.ServedBy != "frontend-a" || snapshot.ReadingCluster != clusterA {
		t.Errorf("snapshot identity = %q on %q, want frontend-a on cluster-a", snapshot.ServedBy, snapshot.ReadingCluster)
	}
	if snapshot.ActiveCluster != clusterA {
		t.Errorf("active cluster = %q, want %q", snapshot.ActiveCluster, clusterA)
	}
	if snapshot.Namespace != "demo" {
		t.Errorf("namespace = %q, want demo", snapshot.Namespace)
	}
	if snapshot.Tick != 1284 {
		t.Errorf("tick = %d, want 1284", snapshot.Tick)
	}
	if !snapshot.GeneratedAt.Equal(epoch) {
		t.Errorf("generated at %s, want %s", snapshot.GeneratedAt, epoch)
	}

	local := cardFor(t, snapshot, clusterA)
	if local.Role != state.RoleActive || !local.Reachable {
		t.Errorf("local role = %q reachable = %v, want active and reachable", local.Role, local.Reachable)
	}
	if local.FailoverVersion == nil || *local.FailoverVersion != 11 {
		t.Errorf("failover version = %v, want 11", local.FailoverVersion)
	}
	if !local.IsHistorySource {
		t.Error("local card is not the history source, want it to be: version 11 belongs to cluster-a")
	}
	if local.HistoryBehindMs != 400 {
		t.Errorf("history behind = %dms, want 400", local.HistoryBehindMs)
	}
	if !local.PeerConnectionEnabled || !local.PeerReplicationEnabled {
		t.Error("the peer link reads as disabled, want it enabled")
	}
	if local.ClientCall.Outcome != state.OutcomeServedHere || local.ClientCall.LatencyMs != 11 {
		t.Errorf("client call = %+v, want %q at 11ms", local.ClientCall, state.OutcomeServedHere)
	}
	if !local.PollersKnown || len(local.Pollers) != 1 || local.Pollers[0].Identity != "worker-a" {
		t.Errorf("pollers = %+v (known %v), want one worker-a", local.Pollers, local.PollersKnown)
	}
	if local.Pollers[0].LastSeenMs != 300 {
		t.Errorf("poller last seen = %dms, want 300", local.Pollers[0].LastSeenMs)
	}
}

func TestUpdateLeavesTheSilentPeerUnknown(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	snapshot := b.Update(observation(epoch, clusterA, 1, clusterA), nil)

	peer := cardFor(t, snapshot, clusterB)
	if peer.Role != state.RoleUnreachable || peer.Reachable {
		t.Errorf("peer role = %q reachable = %v, want unreachable", peer.Role, peer.Reachable)
	}
	if peer.PollersKnown {
		t.Error("the peer card claims to know its pollers, want them reported as unknown")
	}
	if peer.Pollers == nil {
		t.Error("the peer poller list is nil, want an empty list so the page can iterate")
	}
	if peer.ClientCall.Outcome != "" {
		t.Errorf("peer client call outcome = %q, want none: no call was measured", peer.ClientCall.Outcome)
	}
	if peer.FailoverVersion != nil {
		t.Errorf("peer failover version = %d, want none: the namespace was not read", *peer.FailoverVersion)
	}
}

func TestUpdateTakesThePeerCardVerbatim(t *testing.T) {
	t.Parallel()

	peerCard := state.Cluster{
		Name:         clusterB,
		Role:         state.RoleStandby,
		Reachable:    true,
		PollersKnown: true,
		Pollers:      []state.Poller{{Identity: "worker-b", LastSeenMs: 120}},
		ClientCall:   state.ClientCall{Outcome: state.OutcomeForwarded, LatencyMs: 42},
		TicksPerMin:  0,
	}
	peerSnapshot := &state.Snapshot{
		ReadingCluster: clusterB,
		Clusters:       []state.Cluster{{Name: clusterA}, peerCard},
	}

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	snapshot := b.Update(observation(epoch, clusterA, 1, clusterA), peerSnapshot)

	if got := cardFor(t, snapshot, clusterB); !reflect.DeepEqual(got, peerCard) {
		t.Errorf("peer card = %+v, want the card the peer filled for itself: %+v", got, peerCard)
	}
}

func TestUpdateOrdersTheCardsByClusterName(t *testing.T) {
	t.Parallel()

	// The frontend reading cluster-b must still list cluster-a first.
	b := state.NewBuilder("frontend-b", clusterB, "demo")
	snapshot := b.Update(observation(epoch, clusterA, 1, clusterA), nil)

	if len(snapshot.Clusters) != 2 {
		t.Fatalf("got %d cards, want exactly 2", len(snapshot.Clusters))
	}
	if snapshot.Clusters[0].Name != clusterA || snapshot.Clusters[1].Name != clusterB {
		t.Errorf("card order = %q then %q, want cluster-a first", snapshot.Clusters[0].Name, snapshot.Clusters[1].Name)
	}
	if local := snapshot.Clusters[1]; local.Role != state.RoleStandby {
		t.Errorf("local role = %q, want standby", local.Role)
	}
}

func TestUpdateReportsTheMeasuredClientCall(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		active       string
		reading      temporalx.QueryReading
		namespaceErr error
		want         string
	}{
		{
			name:    "the active cluster answers its own query",
			active:  clusterA,
			reading: temporalx.QueryReading{Latency: time.Millisecond},
			want:    state.OutcomeServedHere,
		},
		{
			name:    "the standby cluster relays the query",
			active:  clusterB,
			reading: temporalx.QueryReading{Latency: time.Millisecond},
			want:    state.OutcomeForwarded,
		},
		{
			name:    "the server declines the query",
			active:  clusterB,
			reading: temporalx.QueryReading{Err: errors.New("namespace is not active"), Refused: true},
			want:    state.OutcomeRefused,
		},
		{
			name:    "the relay goes nowhere",
			active:  clusterB,
			reading: temporalx.QueryReading{Err: errors.New("context deadline exceeded")},
			want:    state.OutcomeForwardFailed,
		},
		{
			// A cluster that answered none of the other reads took no call to
			// forward, so its failure is a refusal rather than a failed relay.
			name:         "the cluster being read is itself down",
			active:       clusterA,
			reading:      temporalx.QueryReading{Err: errors.New("context deadline exceeded")},
			namespaceErr: errors.New("connection refused"),
			want:         state.OutcomeRefused,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			obs := observation(epoch, tt.active, 1, tt.active)
			obs.Query = tt.reading
			obs.NamespaceErr = tt.namespaceErr

			b := state.NewBuilder("frontend-a", clusterA, "demo")
			local := cardFor(t, b.Update(obs, nil), clusterA)

			if local.ClientCall.Outcome != tt.want {
				t.Errorf("outcome = %q, want %q", local.ClientCall.Outcome, tt.want)
			}
			if tt.reading.Err != nil && local.ClientCall.Detail == "" {
				t.Error("a failed call carries no detail, want the error reported")
			}
		})
	}
}

func TestUpdateReportsAnUnreachableLocalCluster(t *testing.T) {
	t.Parallel()

	obs := observation(epoch, clusterA, 1, clusterA)
	obs.NamespaceErr = errors.New("connection refused")
	obs.PollersErr = errors.New("connection refused")

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	snapshot := b.Update(obs, nil)

	if snapshot.ActiveCluster != "" {
		t.Errorf("active cluster = %q, want none: the read failed", snapshot.ActiveCluster)
	}
	local := cardFor(t, snapshot, clusterA)
	if local.Role != state.RoleUnreachable || local.Reachable {
		t.Errorf("local role = %q reachable = %v, want unreachable", local.Role, local.Reachable)
	}
	if local.PollersKnown {
		t.Error("the local card claims to know its pollers, want them reported as unknown")
	}
	if local.FailoverVersion != nil {
		t.Errorf("failover version = %d, want none: the namespace was not read", *local.FailoverVersion)
	}
}

func TestUpdateDrawsAnUnreadSecondAsUnknown(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	b.Update(observation(epoch, clusterA, 1, clusterA), nil)

	// The counter cannot be read, so the second that follows was watched by
	// nobody: it is neither a healthy tick nor an observed stop.
	obs := observation(epoch.Add(time.Second), clusterA, 1, clusterA)
	obs.Query = temporalx.QueryReading{Err: errors.New("context deadline exceeded")}
	snapshot := b.Update(obs, nil)

	if last := snapshot.Ribbon[len(snapshot.Ribbon)-1]; last.State != state.RibbonUnknown {
		t.Errorf("the unread second = %+v, want state %q", last, state.RibbonUnknown)
	}
}

func TestUpdateDrawsOneRibbonSlotPerSecond(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	for i := range 5 {
		b.Update(observation(epoch.Add(time.Duration(i)*time.Second), clusterA, i+1, clusterA), nil)
	}

	// One cycle is skipped entirely, and its second must still be drawn.
	snapshot := b.Update(observation(epoch.Add(6*time.Second), clusterA, 6, clusterA), nil)

	if len(snapshot.Ribbon) != 7 {
		t.Fatalf("got %d ribbon slots, want 7 (one per second from the epoch)", len(snapshot.Ribbon))
	}
	for i, slot := range snapshot.Ribbon {
		want := epoch.Add(time.Duration(i) * time.Second)
		if !slot.At.Equal(want) {
			t.Errorf("slot %d at %s, want %s", i, slot.At, want)
		}
	}
	if snapshot.Ribbon[0].State != state.RibbonTick {
		t.Errorf("the first slot = %q, want %q: a tick was observed in that second", snapshot.Ribbon[0].State,
			state.RibbonTick)
	}
	if slot := snapshot.Ribbon[5]; slot.State != state.RibbonUnknown {
		t.Errorf("the skipped second = %+v, want state %q: no cycle read it", slot, state.RibbonUnknown)
	}
	if snapshot.Ribbon[len(snapshot.Ribbon)-1].Cluster != clusterA {
		t.Error("the newest slot names no cluster, want cluster-a")
	}
}

// TestUpdateDerivesTheGapsFromTheExecution pins the premise of the screen: the
// interruption is a property of the heartbeat, so every instance reports it.
func TestUpdateDerivesTheGapsFromTheExecution(t *testing.T) {
	t.Parallel()

	// The execution recorded a tick, then nothing for ten seconds, then the
	// tick cluster-b picked up.
	obs := observation(epoch.Add(11*time.Second), clusterB, 2, clusterB)
	obs.Query.State.Ticks = []heartbeat.Tick{
		{N: 1, Cluster: clusterA, At: epoch},
		{N: 2, Cluster: clusterB, At: epoch.Add(10 * time.Second)},
	}

	fresh := state.NewBuilder("frontend-a", clusterA, "demo").Update(obs, nil)
	if fresh.LongestGapMs != 10_000 {
		t.Errorf("longest gap = %dms, want 10000", fresh.LongestGapMs)
	}
	if fresh.Gaps != 1 {
		t.Errorf("gaps = %d, want 1", fresh.Gaps)
	}

	// The other instance, which watched none of it, reads the same execution
	// and has to report the same interruption.
	other := state.NewBuilder("frontend-b", clusterB, "demo").Update(obs, nil)
	if other.LongestGapMs != fresh.LongestGapMs || other.Gaps != fresh.Gaps {
		t.Errorf("the second instance reports %dms over %d gaps, want %dms over %d",
			other.LongestGapMs, other.Gaps, fresh.LongestGapMs, fresh.Gaps)
	}
}

// TestRetainedTicksCoverTheRibbonWindow guards the tie between the two spans.
// The gap figures come from the retained ticks alone, so a history shorter than
// the ribbon would let a gap stay drawn on screen after the headline above it
// had stopped counting it.
func TestRetainedTicksCoverTheRibbonWindow(t *testing.T) {
	t.Parallel()

	covered := time.Duration(heartbeat.RetainedTicks) * heartbeat.TickDuration
	if covered < state.RibbonWindow {
		t.Errorf("the retained ticks span %s, want at least the %s the ribbon draws", covered, state.RibbonWindow)
	}
}

func TestUpdateReportsNoGapWhileTheTicksFlow(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	obs := observation(epoch.Add(2*time.Second), clusterA, 3, clusterA)
	obs.Query.State.Ticks = []heartbeat.Tick{
		{N: 1, Cluster: clusterA, At: epoch},
		{N: 2, Cluster: clusterA, At: epoch.Add(time.Second)},
		{N: 3, Cluster: clusterB, At: epoch.Add(2 * time.Second)},
	}

	snapshot := b.Update(obs, nil)
	if snapshot.Gaps != 0 || snapshot.LongestGapMs != 0 {
		t.Errorf("gaps = %d over %dms, want none: the handover cost no tick",
			snapshot.Gaps, snapshot.LongestGapMs)
	}
}

func TestUpdateToleratesTheJitterBetweenTickAndPoll(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	b.Update(observation(epoch, clusterA, 1, clusterA), nil)

	// The poll and the tick drift apart by one second; that is not an outage.
	snapshot := b.Update(observation(epoch.Add(time.Second), clusterA, 1, clusterA), nil)

	if snapshot.Gaps != 0 {
		t.Errorf("gaps = %d, want 0: one poll without an advance is jitter", snapshot.Gaps)
	}
	if last := snapshot.Ribbon[len(snapshot.Ribbon)-1]; last.State != state.RibbonTick {
		t.Errorf("the slot = %q, want it kept in the serving cluster's colour", last.State)
	}
}

func TestUpdateResolvesFailoverMarkers(t *testing.T) {
	t.Parallel()

	failoverAt := epoch.Add(-30 * time.Second)
	obs := observation(epoch, clusterB, 1, clusterB)
	obs.Namespace.Failovers = []temporalx.Failover{
		{At: epoch.Add(-90 * time.Second), Version: 1},
		{At: failoverAt, Version: 12},
	}

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	snapshot := b.Update(obs, nil)

	if snapshot.Failovers != 2 {
		t.Errorf("failovers = %d, want 2", snapshot.Failovers)
	}
	if len(snapshot.Marks) != 2 {
		t.Fatalf("got %d marks, want 2", len(snapshot.Marks))
	}
	if got := snapshot.Marks[1]; got.Cluster != clusterB || got.Version != 12 || !got.At.Equal(failoverAt) {
		t.Errorf("newest mark = %+v, want cluster-b at version 12 on %s", got, failoverAt)
	}
	if snapshot.Marks[0].Cluster != clusterA {
		t.Errorf("oldest mark names %q, want cluster-a: version 1 is its initial version", snapshot.Marks[0].Cluster)
	}
	if snapshot.Marks[1].Unplanned {
		t.Error("the marker reads as unplanned, want it planned: the ribbon shows no stop around it")
	}
}

func TestUpdateMarksAFailoverThatStoppedService(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	b.Update(observation(epoch, clusterA, 1, clusterA), nil)

	// Service stops for ten seconds, then cluster-b takes over mid-outage.
	failoverAt := epoch.Add(6 * time.Second)
	var snapshot state.Snapshot
	for i := 1; i <= 10; i++ {
		obs := observation(epoch.Add(time.Duration(i)*time.Second), clusterA, 1, clusterA)
		obs.Namespace.Failovers = []temporalx.Failover{{At: failoverAt, Version: 12}}
		snapshot = b.Update(obs, nil)
	}

	if len(snapshot.Marks) != 1 {
		t.Fatalf("got %d marks, want 1", len(snapshot.Marks))
	}
	if !snapshot.Marks[0].Unplanned {
		t.Error("the marker reads as planned, want it unplanned: the ribbon shows a stop around it")
	}
}

// TestSnapshotJSONNames pins the wire contract the page is written against.
func TestSnapshotJSONNames(t *testing.T) {
	t.Parallel()

	b := state.NewBuilder("frontend-a", clusterA, "demo")
	encoded, err := json.Marshal(b.Update(observation(epoch, clusterA, 1, clusterA), nil))
	if err != nil {
		t.Fatalf("marshal the snapshot: %v", err)
	}

	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal the snapshot: %v", err)
	}

	wantSnapshot := []string{
		"servedBy", "readingCluster", "generatedAt", "activeCluster", "namespace",
		"tick", "longestGapMs", "gaps", "failovers", "ribbon", "ticks", "marks", "clusters",
	}
	assertKeys(t, "snapshot", decoded, wantSnapshot)

	var ribbon []map[string]json.RawMessage
	if err := json.Unmarshal(decoded["ribbon"], &ribbon); err != nil {
		t.Fatalf("unmarshal the ribbon: %v", err)
	}
	assertKeys(t, "ribbon slot", ribbon[0], []string{"at", "cluster", "state"})

	var ticks []map[string]json.RawMessage
	if err := json.Unmarshal(decoded["ticks"], &ticks); err != nil {
		t.Fatalf("unmarshal the ticks: %v", err)
	}
	assertKeys(t, "tick", ticks[0], []string{"n", "cluster", "reExecuted", "at"})

	var clusters []map[string]json.RawMessage
	if err := json.Unmarshal(decoded["clusters"], &clusters); err != nil {
		t.Fatalf("unmarshal the cluster cards: %v", err)
	}
	wantCluster := []string{
		"name", "role", "reachable", "failoverVersion", "historyBehindMs", "isHistorySource",
		"peerConnectionEnabled", "peerReplicationEnabled", "clientCall", "pollersKnown",
		"pollers", "ticksPerMin",
	}
	assertKeys(t, "cluster card", clusters[0], wantCluster)
}

func assertKeys(t *testing.T, what string, got map[string]json.RawMessage, want []string) {
	t.Helper()

	for _, key := range want {
		if _, ok := got[key]; !ok {
			t.Errorf("%s has no %q field", what, key)
		}
	}
	for key := range got {
		if !slices.Contains(want, key) {
			t.Errorf("%s carries an unexpected %q field", what, key)
		}
	}
}

func cardFor(t *testing.T, snapshot state.Snapshot, cluster string) state.Cluster {
	t.Helper()

	for _, card := range snapshot.Clusters {
		if card.Name == cluster {
			return card
		}
	}
	t.Fatalf("no card for %s in %+v", cluster, snapshot.Clusters)
	return state.Cluster{}
}
