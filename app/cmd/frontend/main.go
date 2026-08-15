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
	"sync"
	"syscall"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/config"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/peer"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/web"
)

const shutdownTimeout = 5 * time.Second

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
		taskQueue:    cfg.TaskQueue,
		builder:      state.NewBuilder(cfg.InstanceName, cfg.ClusterName, cfg.Namespace),
		client:       temporalClient,
		reader:       temporalx.NewReader(temporalClient, cfg.Namespace, cfg.TaskQueue),
		peer:         peer.New(cfg.PeerURL),
		clusterReads: readLog{subject: "the cluster read"},
		peerReads:    readLog{subject: "the peer read"},
	}

	handler, err := web.NewServer(f.builder.Latest, f.serveTraffic)
	if err != nil {
		return err
	}

	// The poll loop owns the heartbeat: it starts one as soon as the cluster
	// reports none running, so a frontend booted against a cluster that is down
	// keeps serving its page and starts the execution once the cluster answers.
	pollCtx, stopPolling := context.WithCancel(ctx)
	var polling sync.WaitGroup
	polling.Go(func() { f.poll(pollCtx) })

	// The loop is stopped and waited for before the deferred Close runs, so the
	// Temporal client outlives the gRPC calls a cycle still has in flight.
	defer func() {
		stopPolling()
		polling.Wait()
	}()

	return serve(ctx, cfg.ListenAddr, handler)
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
