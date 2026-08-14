// Package temporalx holds the single Temporal connection a demo process owns
// and the read-only observations a frontend makes on its own cluster.
//
// Every field it returns comes from Temporal's public API, so a viewer can
// reproduce any of them with the temporal CLI. There is no privileged channel.
package temporalx

import (
	"fmt"
	"log/slog"
	"time"

	"go.temporal.io/sdk/client"
	sdklog "go.temporal.io/sdk/log"
)

// ClusterInfo is the identity a cluster publishes about itself. These constants
// hold for the life of a cluster, which is what makes the version arithmetic
// below stable.
type ClusterInfo struct {
	Name                     string
	InitialFailoverVersion   int64
	FailoverVersionIncrement int64
}

// NamespaceState is the replication view of the namespace, as the cluster being
// read reports it.
type NamespaceState struct {
	ActiveCluster   string
	FailoverVersion int64
	Failovers       []Failover
}

// Failover is one entry of the namespace's failover history.
type Failover struct {
	At      time.Time
	Version int64
}

// PeerLink is one cluster of the replication group, seen from the cluster being
// read.
type PeerLink struct {
	Name                   string
	InitialFailoverVersion int64
	ConnectionEnabled      bool
	ReplicationEnabled     bool
}

// Poller is a worker the cluster has seen poll the task queue.
type Poller struct {
	Identity string
	LastSeen time.Time
}

// ExecutionState is what a cluster reports about the heartbeat execution
// itself, as opposed to what the execution reports about the service.
//
// A workflow task the execution cannot complete is the one failure that looks
// like a dead cluster from the outside: the workflow stops advancing and stops
// answering queries while every other read still comes back.
type ExecutionState struct {
	// Running reports an open execution under the heartbeat's workflow ID. A
	// cluster holding none answers the question asked of it, so that answer is
	// a reading rather than a failed read.
	Running bool

	// PendingTaskAttempt is the attempt number of the workflow task waiting to
	// be completed, and zero when none is pending. Above one, the task keeps
	// failing and being retried.
	PendingTaskAttempt int32
}

// HistoryTail is the newest event of the heartbeat's history on this cluster.
// Its age is how fresh the cluster's copy of the execution is, measured the way
// any observer would measure it — no API reports a replication lag.
type HistoryTail struct {
	EventAt time.Time
	Version int64
}

// NewLazyClient opens the one connection a process is allowed to hold.
//
// The connection is lazy so a frontend starts even while its cluster is down,
// which is exactly the situation the demo exists to show; the poll loop then
// reports the cluster as unreachable instead of the container failing to boot.
//
// Identity travels to the server, where DescribeTaskQueue reports it as the
// poller's name.
func NewLazyClient(address, namespace, identity string) (client.Client, error) {
	c, err := client.NewLazyClient(client.Options{
		HostPort:  address,
		Namespace: namespace,
		Identity:  identity,
		Logger:    sdklog.NewStructuredLogger(slog.Default()),
	})
	if err != nil {
		return nil, fmt.Errorf("set up the Temporal client for %s: %w", address, err)
	}
	return c, nil
}

// ClusterForVersion names the cluster that produced a versioned record.
//
// Every cluster of an XDC group shares one failover version increment and owns
// one residue class modulo it, so this arithmetic is the whole mapping from a
// history event, or a failover marker, back to the cluster that wrote it.
func ClusterForVersion(version int64, increment int64, clusters []PeerLink) string {
	if increment <= 0 {
		return ""
	}
	residue := version % increment
	for _, c := range clusters {
		if c.InitialFailoverVersion%increment == residue {
			return c.Name
		}
	}
	return ""
}
