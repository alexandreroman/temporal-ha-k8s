package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/peer"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
	"go.temporal.io/sdk/client"
)

const (
	// pollInterval matches the page's refresh rate, so a request is never
	// served a snapshot the frontend has not just measured.
	pollInterval = time.Second

	// callTimeout stays under the interval so a cluster that stopped answering
	// delays nothing beyond its own fields.
	callTimeout = 700 * time.Millisecond
)

// frontend ties together the one cluster this instance reads, the peer it asks
// about the other, and the snapshot both feed.
type frontend struct {
	cluster   string
	taskQueue string
	builder   *state.Builder
	client    client.Client
	reader    *temporalx.Reader
	peer      *peer.Client

	clusterReads readLog
	peerReads    readLog
}

// readLog reports a read that stopped working, and its recovery, once each.
//
// A screen whose whole claim is that it measures what it shows has to say when
// it has gone blind, and a line every second would bury that moment under the
// failure that follows it.
type readLog struct {
	subject string
	failing bool
}

// record folds one cycle's result in and logs the transitions only.
func (l *readLog) record(err error, attrs ...any) {
	switch {
	case err != nil && !l.failing:
		l.failing = true
		slog.Warn(l.subject+" is failing", append(attrs, "error", err)...)
	case err == nil && l.failing:
		l.failing = false
		slog.Info(l.subject+" recovered", attrs...)
	}
}

// poll rebuilds the snapshot once a second, for as long as the process lives.
func (f *frontend) poll(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		f.observe(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// observe runs one cycle. The local reads and the peer's snapshot are fetched
// concurrently: run one after the other their timeouts would together outlast
// the poll interval, and the cycle would fall behind exactly when a cluster is
// down.
func (f *frontend) observe(ctx context.Context) {
	var (
		observation  temporalx.Observation
		peerSnapshot *state.Snapshot
		peerErr      error
		wg           sync.WaitGroup
	)

	wg.Go(func() {
		observation = f.reader.Observe(ctx, callTimeout)
	})
	wg.Go(func() {
		peerSnapshot, peerErr = f.peer.State(ctx)
	})
	wg.Wait()

	f.clusterReads.record(readErr(observation), "cluster", f.cluster)
	f.peerReads.record(peerErr)

	f.builder.Update(observation, peerSnapshot)
	f.ensureHeartbeat(ctx, observation)
}

// ensureHeartbeat starts the heartbeat whenever the cluster reports none
// running.
//
// Both frontends issue the same request, and the conflict policy makes the one
// that loses the race adopt the running execution, so neither has to know
// whether the other got there first. Driving it from the observation is what
// brings the heartbeat back after a human terminates it, which is the way out
// of an execution that cannot process its workflow task.
func (f *frontend) ensureHeartbeat(ctx context.Context, obs temporalx.Observation) {
	// An unread execution is no evidence that none is running, and a write
	// issued on that guess is exactly the claim this app does not make.
	if obs.ExecutionErr != nil || obs.Execution.Running {
		return
	}

	callCtx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	_, err := f.client.ExecuteWorkflow(callCtx, heartbeat.StartOptions(f.taskQueue),
		heartbeat.HeartbeatWorkflow, heartbeat.State{})
	if err != nil {
		// A start is only attempted after a cluster answered that nothing is
		// running, so every failure of one is worth its own line.
		slog.Warn("cannot start the heartbeat workflow", "error", err)
		return
	}
	slog.Info("the heartbeat workflow is running", "workflow_id", heartbeat.WorkflowID)
}

// readErr summarises one cycle. Any read that failed leaves the snapshot
// stating less than it did a second ago, which is what the log has to carry.
func readErr(obs temporalx.Observation) error {
	return errors.Join(obs.InfoErr, obs.NamespaceErr, obs.ClustersErr, obs.PollersErr,
		obs.HistoryErr, obs.ExecutionErr, obs.Query.Err)
}

// serveTraffic answers the health probe from the snapshot the poll loop already
// produced, so the probe adds no load on Temporal and cannot disagree with what
// the page shows.
func (f *frontend) serveTraffic(ctx context.Context) bool {
	snapshot := f.builder.Latest()
	return state.ShouldServe(snapshot.ActiveCluster, f.cluster, func() state.PeerHealth {
		return f.peer.Health(ctx)
	})
}
