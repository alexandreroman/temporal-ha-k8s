// Package heartbeat holds the durable execution the demo observes: a workflow
// that ticks once a second and reports, through a query, which cluster ran each
// tick.
//
// The workflow is the data source on purpose. A tick exists only if a worker
// was handed the activity, so a missing tick is a real interruption of service
// rather than something the frontend inferred.
package heartbeat

import (
	"time"

	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
)

const (
	// WorkflowID is fixed so both frontends address the same execution without
	// coordinating.
	WorkflowID = "heartbeat"

	// StateQuery is the query type the frontends call. A query is the one read
	// Temporal forwards to the active cluster, so both frontends see the same
	// counter no matter which one is asked.
	StateQuery = "state"

	// TicksPerRun bounds a single run's history before continue-as-new.
	TicksPerRun = 300

	// TickDuration is the work one tick stands for. It sets the demo's
	// resolution: the page draws one bar per second.
	TickDuration = time.Second

	// RetainedWindow is how much of the recent past the retained ticks span.
	//
	// The ribbon draws the same span and the gap figures beside it are derived
	// from these ticks alone, so the two are one number: a gap still visible on
	// the ribbon is a gap the headline above it still counts.
	RetainedWindow = 120 * time.Second

	// RetainedTicks is how many recent ticks the query payload carries. It
	// covers RetainedWindow and one tick more, because a gap is the interval
	// between two ticks: measuring the one at the oldest edge of the window
	// takes the tick that precedes it.
	RetainedTicks = int(RetainedWindow/TickDuration) + 1
)

// Tick records one execution of TickActivity.
type Tick struct {
	N          int    `json:"n"`
	Cluster    string `json:"cluster"`
	ReExecuted bool   `json:"reExecuted"`

	// At is when the workflow recorded the tick, read from its own clock and
	// therefore written into its history. It travels with the tick so that
	// every reader of the execution measures the same interval between two
	// ticks, and so reports the same interruption of service.
	At time.Time `json:"at"`
}

// State is both the workflow's argument across continue-as-new and the payload
// the StateQuery handler returns.
type State struct {
	Tick  int    `json:"tick"`
	Ticks []Tick `json:"ticks"`
}

// StartOptions describes how a frontend starts the heartbeat. Both frontends
// issue the same request at boot; UseExisting makes the one that loses the race
// adopt the running execution instead of failing, so neither has to know
// whether the other got there first.
func StartOptions(taskQueue string) client.StartWorkflowOptions {
	return client.StartWorkflowOptions{
		ID:                       WorkflowID,
		TaskQueue:                taskQueue,
		WorkflowIDConflictPolicy: enums.WORKFLOW_ID_CONFLICT_POLICY_USE_EXISTING,
	}
}
