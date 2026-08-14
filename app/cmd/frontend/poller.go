package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/peer"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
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
	cluster string
	builder *state.Builder
	reader  *temporalx.Reader
	peer    *peer.Client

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
}

// readErr summarises one cycle. Any read that failed leaves the snapshot
// stating less than it did a second ago, which is what the log has to carry.
func readErr(obs temporalx.Observation) error {
	return errors.Join(obs.InfoErr, obs.NamespaceErr, obs.ClustersErr, obs.PollersErr,
		obs.HistoryErr, obs.Query.Err)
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
