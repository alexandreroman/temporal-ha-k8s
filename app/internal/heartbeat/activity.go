package heartbeat

import (
	"context"
	"time"

	"go.temporal.io/sdk/activity"
)

// TickResult is what one tick learns about its own execution.
type TickResult struct {
	// Cluster is the cluster whose worker ran this tick.
	Cluster string `json:"cluster"`

	// Attempt is the activity's attempt number.
	Attempt int32 `json:"attempt"`
}

// Activities carries the cluster identity of the worker that executes them.
//
// The name has to travel with the activity result: read inside the workflow it
// would be a constant naming the same cluster forever, and the handover the
// demo exists to show is precisely that the executing cluster changes.
type Activities struct {
	ClusterName string
}

// TickActivity stands for one second of work on one cluster.
func (a *Activities) TickActivity(ctx context.Context) (TickResult, error) {
	select {
	case <-time.After(TickDuration):
	case <-ctx.Done():
		return TickResult{}, ctx.Err()
	}
	return TickResult{
		Cluster: a.ClusterName,
		Attempt: activity.GetInfo(ctx).Attempt,
	}, nil
}
