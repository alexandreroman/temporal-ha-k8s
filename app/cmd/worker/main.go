// Command worker runs the heartbeat's workflow and activity against one
// Temporal cluster.
//
// One worker is deployed per cluster and each is bound to its own: task queue
// polls are never forwarded, so the worker attached to the standby cluster
// polls and is handed nothing until that cluster is promoted.
package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/config"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
	"go.temporal.io/sdk/worker"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("the worker stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.LoadCommon()
	if err != nil {
		return err
	}

	temporalClient, err := temporalx.NewLazyClient(cfg.Address, cfg.Namespace, cfg.InstanceName)
	if err != nil {
		return err
	}
	defer temporalClient.Close()

	w := worker.New(temporalClient, cfg.TaskQueue, worker.Options{})
	w.RegisterWorkflow(heartbeat.HeartbeatWorkflow)
	// The registered instance carries this worker's cluster name, which is how
	// a tick ends up recording the cluster that executed it.
	w.RegisterActivity(&heartbeat.Activities{ClusterName: cfg.ClusterName})

	slog.Info("the worker is polling",
		"cluster", cfg.ClusterName,
		"task_queue", cfg.TaskQueue,
		"address", cfg.Address,
	)
	if err := w.Run(worker.InterruptCh()); err != nil {
		return fmt.Errorf("run the worker: %w", err)
	}
	return nil
}
