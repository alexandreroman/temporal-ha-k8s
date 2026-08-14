package state

// PeerHealth is what the peer frontend answered on its own health probe.
type PeerHealth int

const (
	// PeerUnknown means the peer did not answer in time.
	PeerUnknown PeerHealth = iota

	// PeerServing means the peer answered 200 and is therefore claiming the
	// traffic.
	PeerServing

	// PeerStandby means the peer answered, but stood down.
	PeerStandby
)

// ShouldServe decides the health predicate "my cluster is the active one", so
// that the load balancer serves exactly one frontend at a time.
//
// An empty activeCluster means the local Temporal API did not answer; the two
// arguments cannot disagree because they come from the same read.
//
// The peer is consulted only when this cluster is not the active one, and its
// answer is fetched lazily so a serving instance never waits on it. That last
// step exists for the unplanned case: with the active cluster gone, neither
// instance can claim to be active, and without the step both would stand down
// at the one moment worth watching. The survivor takes the traffic instead.
//
// This keeps the page available, not the service: with the active cluster down,
// writes still fail until a promotion.
func ShouldServe(activeCluster, myCluster string, peerHealth func() PeerHealth) bool {
	switch {
	case activeCluster == "":
		return false
	case activeCluster == myCluster:
		return true
	default:
		return peerHealth() != PeerServing
	}
}
