package heartbeat

import (
	"fmt"
	"time"

	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"
)

// HeartbeatWorkflow ticks forever, recording which cluster ran each tick, and
// continues as new every TicksPerRun so its history stays bounded while the
// counter survives.
//
// Everything here stays deterministic: the wall clock, randomness and I/O are
// all pushed into the activity, whose result the history replays verbatim.
func HeartbeatWorkflow(ctx workflow.Context, in State) (State, error) {
	state := in

	// The handler closes over state, so every query answers with what the
	// workflow has recorded at that instant.
	if err := workflow.SetQueryHandler(ctx, StateQuery, func() (State, error) {
		return state, nil
	}); err != nil {
		return state, fmt.Errorf("register the %q query handler: %w", StateQuery, err)
	}

	ctx = workflow.WithActivityOptions(ctx, activityOptions())

	// A nil receiver names the activity without building one: the worker runs
	// the instance it registered, which carries its own cluster name.
	var activities *Activities

	for range TicksPerRun {
		var result TickResult
		if err := workflow.ExecuteActivity(ctx, activities.TickActivity).Get(ctx, &result); err != nil {
			return state, fmt.Errorf("tick %d: %w", state.Tick+1, err)
		}

		state.Tick++
		state.Ticks = appendTick(state.Ticks, Tick{
			N:       state.Tick,
			Cluster: result.Cluster,
			At:      workflow.Now(ctx).UTC(),
			// An attempt past the first means this tick's body ran more than
			// once: an unplanned failover can lose the completion of an
			// activity that already finished, and the promoted cluster
			// reschedules the very same tick.
			ReExecuted: result.Attempt > 1,
		})
	}

	return state, workflow.NewContinueAsNewError(ctx, HeartbeatWorkflow, state)
}

// activityOptions keeps a tick short-lived and quick to resume.
//
// The start-to-close budget sits just above the second the tick sleeps. It
// covers that sleep, since it runs from the moment a worker starts the
// activity rather than from when it was scheduled. A tick a failover
// interrupted is therefore rescheduled promptly, and the gap the ribbon draws
// measures the failover instead of a timeout of our own choosing.
//
// Retries are unbounded with a flat one-second backoff. Unbounded, because a
// tick interrupted by a failover has to resume on its own once a cluster is
// active again. Flat, because an exponential backoff would have grown to
// minutes by the time a promotion lands, and the page would draw a service gap
// far longer than the failover actually was.
func activityOptions() workflow.ActivityOptions {
	return workflow.ActivityOptions{
		StartToCloseTimeout: 2 * time.Second,
		RetryPolicy: &temporal.RetryPolicy{
			InitialInterval:    time.Second,
			BackoffCoefficient: 1,
			MaximumInterval:    time.Second,
		},
	}
}

// appendTick keeps the tail bounded so the query payload stays small.
func appendTick(ticks []Tick, tick Tick) []Tick {
	ticks = append(ticks, tick)
	if len(ticks) > RetainedTicks {
		ticks = ticks[len(ticks)-RetainedTicks:]
	}
	return ticks
}
