package heartbeat_test

import (
	"context"
	"errors"
	"testing"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"
)

func TestHeartbeatWorkflowCarriesTheCounterForward(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t, func(n int) heartbeat.TickResult {
		return heartbeat.TickResult{Cluster: "cluster-a", Attempt: 1}
	})
	env.ExecuteWorkflow(heartbeat.HeartbeatWorkflow, heartbeat.State{Tick: 1000})

	carried := carriedState(t, env)
	if want := 1000 + heartbeat.TicksPerRun; carried.Tick != want {
		t.Errorf("carried tick = %d, want %d", carried.Tick, want)
	}
	if len(carried.Ticks) != heartbeat.RetainedTicks {
		t.Errorf("carried %d ticks, want the list capped at %d", len(carried.Ticks), heartbeat.RetainedTicks)
	}
	if first := carried.Ticks[0].N; first != 1000+heartbeat.TicksPerRun-heartbeat.RetainedTicks+1 {
		t.Errorf("the carried tail starts at tick %d, want the last %d", first, heartbeat.RetainedTicks)
	}
}

// TestHeartbeatWorkflowRecordsTheExecutingCluster is the point of the demo: the
// cluster written into a tick comes from the worker that ran it, so it changes
// when the namespace fails over.
func TestHeartbeatWorkflowRecordsTheExecutingCluster(t *testing.T) {
	t.Parallel()

	const promotedAt = 251

	env := newTestEnv(t, func(n int) heartbeat.TickResult {
		if n < promotedAt {
			return heartbeat.TickResult{Cluster: "cluster-a", Attempt: 1}
		}
		return heartbeat.TickResult{Cluster: "cluster-b", Attempt: 1}
	})
	env.ExecuteWorkflow(heartbeat.HeartbeatWorkflow, heartbeat.State{})

	for _, tick := range carriedState(t, env).Ticks {
		want := "cluster-a"
		if tick.N >= promotedAt {
			want = "cluster-b"
		}
		if tick.Cluster != want {
			t.Errorf("tick %d ran on %q, want %q", tick.N, tick.Cluster, want)
		}
	}
}

// TestHeartbeatWorkflowTimesEveryTick pins what the gap analysis reads: the
// interval between two ticks is a property of the execution, not of the clock
// of whichever frontend happens to be looking at it.
func TestHeartbeatWorkflowTimesEveryTick(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t, func(n int) heartbeat.TickResult {
		return heartbeat.TickResult{Cluster: "cluster-a", Attempt: 1}
	})
	env.ExecuteWorkflow(heartbeat.HeartbeatWorkflow, heartbeat.State{})

	ticks := carriedState(t, env).Ticks
	for i, tick := range ticks {
		if tick.At.IsZero() {
			t.Fatalf("tick %d carries no time, want the instant the workflow recorded it", tick.N)
		}
		if i > 0 && tick.At.Before(ticks[i-1].At) {
			t.Errorf("tick %d is timed before tick %d, want the series in order", tick.N, ticks[i-1].N)
		}
	}
}

func TestHeartbeatWorkflowMarksAReExecutedTick(t *testing.T) {
	t.Parallel()

	const reExecuted = 260

	env := newTestEnv(t, func(n int) heartbeat.TickResult {
		result := heartbeat.TickResult{Cluster: "cluster-b", Attempt: 1}
		if n == reExecuted {
			// An unplanned failover lost the completion of a tick that had
			// already run, so the promoted cluster ran it a second time.
			result.Attempt = 2
		}
		return result
	})
	env.ExecuteWorkflow(heartbeat.HeartbeatWorkflow, heartbeat.State{})

	for _, tick := range carriedState(t, env).Ticks {
		want := tick.N == reExecuted
		if tick.ReExecuted != want {
			t.Errorf("tick %d re-executed = %v, want %v", tick.N, tick.ReExecuted, want)
		}
	}
}

func TestHeartbeatWorkflowAnswersTheStateQuery(t *testing.T) {
	t.Parallel()

	env := newTestEnv(t, func(n int) heartbeat.TickResult {
		return heartbeat.TickResult{Cluster: "cluster-a", Attempt: 1}
	})
	env.ExecuteWorkflow(heartbeat.HeartbeatWorkflow, heartbeat.State{Tick: 7})

	value, err := env.QueryWorkflow(heartbeat.StateQuery)
	if err != nil {
		t.Fatalf("query %q: %v", heartbeat.StateQuery, err)
	}

	var answered heartbeat.State
	if err := value.Get(&answered); err != nil {
		t.Fatalf("decode the query answer: %v", err)
	}
	if want := 7 + heartbeat.TicksPerRun; answered.Tick != want {
		t.Errorf("the query reports tick %d, want %d", answered.Tick, want)
	}
}

func TestTickActivityReportsItsOwnCluster(t *testing.T) {
	t.Parallel()

	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestActivityEnvironment()

	activities := &heartbeat.Activities{ClusterName: "cluster-b"}
	env.RegisterActivity(activities)

	value, err := env.ExecuteActivity(activities.TickActivity)
	if err != nil {
		t.Fatalf("execute the tick: %v", err)
	}

	var result heartbeat.TickResult
	if err := value.Get(&result); err != nil {
		t.Fatalf("decode the tick result: %v", err)
	}
	if result.Cluster != "cluster-b" {
		t.Errorf("the tick names %q, want the worker's own cluster-b", result.Cluster)
	}
	if result.Attempt != 1 {
		t.Errorf("attempt = %d, want 1 on a first execution", result.Attempt)
	}
}

// newTestEnv registers a stand-in for the tick so the run completes without
// waiting a real second per tick, and so the test decides what each tick
// reports about the cluster that ran it.
func newTestEnv(t *testing.T, result func(n int) heartbeat.TickResult) *testsuite.TestWorkflowEnvironment {
	t.Helper()

	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(heartbeat.HeartbeatWorkflow)

	executed := 0
	env.RegisterActivityWithOptions(func(ctx context.Context) (heartbeat.TickResult, error) {
		executed++
		return result(executed), nil
	}, activity.RegisterOptions{Name: "TickActivity"})

	return env
}

// carriedState decodes the state a continue-as-new hands to the next run.
func carriedState(t *testing.T, env *testsuite.TestWorkflowEnvironment) heartbeat.State {
	t.Helper()

	if !env.IsWorkflowCompleted() {
		t.Fatal("the workflow is still running, want it to have continued as new")
	}

	var continued *workflow.ContinueAsNewError
	if err := env.GetWorkflowError(); !errors.As(err, &continued) {
		t.Fatalf("workflow error = %v, want a continue-as-new", err)
	}

	var carried heartbeat.State
	if err := converter.GetDefaultDataConverter().FromPayloads(continued.Input, &carried); err != nil {
		t.Fatalf("decode the continued input: %v", err)
	}
	return carried
}
