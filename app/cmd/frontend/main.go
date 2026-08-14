// Command frontend serves the demo page for one Temporal cluster.
//
// It holds exactly one Temporal connection, to its own cluster, and learns
// everything else from Temporal's public API plus one HTTP call to its peer.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/config"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/peer"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/web"
	"go.temporal.io/sdk/client"
)

const (
	// startTimeout and startRetryInterval govern the boot-time attempt to start
	// the heartbeat. The cluster may well be down when the container starts, so
	// the attempt repeats instead of failing the process.
	startTimeout       = 5 * time.Second
	startRetryInterval = 2 * time.Second

	shutdownTimeout = 5 * time.Second
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("the frontend stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadFrontend()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	temporalClient, err := temporalx.NewLazyClient(cfg.Address, cfg.Namespace, cfg.InstanceName)
	if err != nil {
		return err
	}
	defer temporalClient.Close()

	f := &frontend{
		cluster:      cfg.ClusterName,
		builder:      state.NewBuilder(cfg.InstanceName, cfg.ClusterName, cfg.Namespace),
		reader:       temporalx.NewReader(temporalClient, cfg.Namespace, cfg.TaskQueue),
		peer:         peer.New(cfg.PeerURL),
		clusterReads: readLog{subject: "the cluster read"},
		peerReads:    readLog{subject: "the peer read"},
	}

	go startHeartbeat(ctx, temporalClient, cfg.TaskQueue)
	go f.poll(ctx)

	handler, err := web.NewServer(f.builder.Latest, f.serveTraffic)
	if err != nil {
		return err
	}
	return serve(ctx, cfg.ListenAddr, handler)
}

// startHeartbeat keeps trying until the local cluster accepts the execution.
// Both frontends issue this same request; the conflict policy makes the one
// that loses the race adopt the running execution.
func startHeartbeat(ctx context.Context, c client.Client, taskQueue string) {
	for {
		callCtx, cancel := context.WithTimeout(ctx, startTimeout)
		_, err := c.ExecuteWorkflow(callCtx, heartbeat.StartOptions(taskQueue),
			heartbeat.HeartbeatWorkflow, heartbeat.State{})
		cancel()

		if err == nil {
			slog.Info("the heartbeat workflow is running", "workflow_id", heartbeat.WorkflowID)
			return
		}
		slog.Warn("cannot start the heartbeat workflow", "error", err)

		select {
		case <-ctx.Done():
			return
		case <-time.After(startRetryInterval):
		}
	}
}

func serve(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:    addr,
		Handler: handler,
		// A client that dawdles over its headers must not hold a connection the
		// load balancer's probe needs.
		ReadHeaderTimeout: 5 * time.Second,
	}

	failed := make(chan error, 1)
	go func() {
		slog.Info("the frontend is listening", "addr", addr)
		failed <- srv.ListenAndServe()
	}()

	select {
	case err := <-failed:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP on %s: %w", addr, err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shut the HTTP server down: %w", err)
	}
	return nil
}
