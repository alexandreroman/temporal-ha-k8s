package temporalx

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/heartbeat"
	common "go.temporal.io/api/common/v1"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/api/operatorservice/v1"
	"go.temporal.io/api/serviceerror"
	taskqueue "go.temporal.io/api/taskqueue/v1"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/client"
)

// QueryReading is the measured result of the one call Temporal forwards.
//
// The frontend times it and keeps its failure shape because that call, and
// nothing else, is what tells a viewer whether a client is being served, is
// being relayed to the active cluster, or is getting nowhere.
type QueryReading struct {
	State   heartbeat.State
	Latency time.Duration
	Err     error

	// Refused marks the server declining to serve the query at all, as opposed
	// to trying and failing.
	Refused bool
}

// Observation is one poll cycle's reading of a single cluster. Each field
// carries its own error so a caller can tell "not observed" from "observed
// empty" — the difference between an absent worker and an invisible one.
type Observation struct {
	At time.Time

	Info    ClusterInfo
	InfoErr error

	Namespace    NamespaceState
	NamespaceErr error

	Clusters    []PeerLink
	ClustersErr error

	Pollers    []Poller
	PollersErr error

	History    HistoryTail
	HistoryErr error

	Execution    ExecutionState
	ExecutionErr error

	Query QueryReading
}

// Reader observes one cluster through its own client. It is safe for concurrent
// use.
type Reader struct {
	client    client.Client
	namespace string
	taskQueue string

	// A cluster's identity constants hold for its whole life, so one successful
	// GetClusterInfo serves every later poll and survives an outage.
	mu       sync.Mutex
	info     ClusterInfo
	infoRead bool
}

// NewReader builds the observer a frontend uses on its own cluster.
func NewReader(c client.Client, namespace, taskQueue string) *Reader {
	return &Reader{client: c, namespace: namespace, taskQueue: taskQueue}
}

// Observe runs one poll cycle against the cluster.
//
// Each read gets its own deadline and its own error slot: one unanswered call
// must not blank the fields the others returned. They run concurrently so the
// cycle still fits inside the poll period when a call runs to its timeout.
func (r *Reader) Observe(ctx context.Context, callTimeout time.Duration) Observation {
	obs := Observation{At: time.Now()}

	var wg sync.WaitGroup
	run := func(read func(ctx context.Context)) {
		wg.Go(func() {
			callCtx, cancel := context.WithTimeout(ctx, callTimeout)
			defer cancel()
			read(callCtx)
		})
	}

	run(func(ctx context.Context) { obs.Info, obs.InfoErr = r.clusterInfo(ctx) })
	run(func(ctx context.Context) { obs.Namespace, obs.NamespaceErr = r.namespaceState(ctx) })
	run(func(ctx context.Context) { obs.Clusters, obs.ClustersErr = r.clusters(ctx) })
	run(func(ctx context.Context) { obs.Pollers, obs.PollersErr = r.pollers(ctx) })
	run(func(ctx context.Context) { obs.History, obs.HistoryErr = r.historyTail(ctx) })
	run(func(ctx context.Context) { obs.Execution, obs.ExecutionErr = r.execution(ctx) })
	run(func(ctx context.Context) { obs.Query = r.queryHeartbeat(ctx) })

	wg.Wait()
	return obs
}

func (r *Reader) clusterInfo(ctx context.Context) (ClusterInfo, error) {
	r.mu.Lock()
	cached, ok := r.info, r.infoRead
	r.mu.Unlock()
	if ok {
		return cached, nil
	}

	resp, err := r.client.WorkflowService().GetClusterInfo(ctx, &workflowservice.GetClusterInfoRequest{})
	if err != nil {
		return ClusterInfo{}, fmt.Errorf("get cluster info: %w", err)
	}
	info := ClusterInfo{
		Name:                     resp.GetClusterName(),
		InitialFailoverVersion:   resp.GetInitialFailoverVersion(),
		FailoverVersionIncrement: resp.GetFailoverVersionIncrement(),
	}

	r.mu.Lock()
	r.info, r.infoRead = info, true
	r.mu.Unlock()
	return info, nil
}

func (r *Reader) namespaceState(ctx context.Context) (NamespaceState, error) {
	resp, err := r.client.WorkflowService().DescribeNamespace(ctx, &workflowservice.DescribeNamespaceRequest{
		Namespace: r.namespace,
	})
	if err != nil {
		return NamespaceState{}, fmt.Errorf("describe namespace %s: %w", r.namespace, err)
	}

	state := NamespaceState{
		ActiveCluster:   resp.GetReplicationConfig().GetActiveClusterName(),
		FailoverVersion: resp.GetFailoverVersion(),
	}
	for _, entry := range resp.GetFailoverHistory() {
		state.Failovers = append(state.Failovers, Failover{
			At:      entry.GetFailoverTime().AsTime(),
			Version: entry.GetFailoverVersion(),
		})
	}
	return state, nil
}

func (r *Reader) clusters(ctx context.Context) ([]PeerLink, error) {
	// A replication group holds a handful of clusters, so a single page covers
	// every deployment this demo describes.
	resp, err := r.client.OperatorService().ListClusters(ctx, &operatorservice.ListClustersRequest{PageSize: 100})
	if err != nil {
		return nil, fmt.Errorf("list clusters: %w", err)
	}

	links := make([]PeerLink, 0, len(resp.GetClusters()))
	for _, c := range resp.GetClusters() {
		links = append(links, PeerLink{
			Name:                   c.GetClusterName(),
			InitialFailoverVersion: c.GetInitialFailoverVersion(),
			ConnectionEnabled:      c.GetIsConnectionEnabled(),
			ReplicationEnabled:     c.GetIsReplicationEnabled(),
		})
	}
	return links, nil
}

func (r *Reader) pollers(ctx context.Context) ([]Poller, error) {
	// The tick is an activity, so the activity queue is where a worker being
	// handed work — or being handed nothing — shows up.
	resp, err := r.client.WorkflowService().DescribeTaskQueue(ctx, &workflowservice.DescribeTaskQueueRequest{
		Namespace:     r.namespace,
		TaskQueue:     &taskqueue.TaskQueue{Name: r.taskQueue, Kind: enums.TASK_QUEUE_KIND_NORMAL},
		TaskQueueType: enums.TASK_QUEUE_TYPE_ACTIVITY,
		// The unspecified mode is the unversioned one, and the only one that
		// fills pollers[]; the enhanced mode answers about build IDs instead.
		ApiMode:     enums.DESCRIBE_TASK_QUEUE_MODE_UNSPECIFIED,
		ReportStats: true,
	})
	if err != nil {
		return nil, fmt.Errorf("describe task queue %s: %w", r.taskQueue, err)
	}

	pollers := make([]Poller, 0, len(resp.GetPollers()))
	for _, p := range resp.GetPollers() {
		pollers = append(pollers, Poller{
			Identity: p.GetIdentity(),
			LastSeen: p.GetLastAccessTime().AsTime(),
		})
	}
	return pollers, nil
}

func (r *Reader) historyTail(ctx context.Context) (HistoryTail, error) {
	// Reading the history backwards returns the newest event first, so one page
	// of one event answers both questions asked of it: how fresh this cluster's
	// copy is, and which cluster wrote into it last.
	resp, err := r.client.WorkflowService().GetWorkflowExecutionHistoryReverse(ctx,
		&workflowservice.GetWorkflowExecutionHistoryReverseRequest{
			Namespace:       r.namespace,
			Execution:       &common.WorkflowExecution{WorkflowId: heartbeat.WorkflowID},
			MaximumPageSize: 1,
		})
	if err != nil {
		return HistoryTail{}, fmt.Errorf("read the history of %s: %w", heartbeat.WorkflowID, err)
	}

	events := resp.GetHistory().GetEvents()
	if len(events) == 0 {
		return HistoryTail{}, fmt.Errorf("the history of %s is empty", heartbeat.WorkflowID)
	}
	newest := events[0]
	return HistoryTail{EventAt: newest.GetEventTime().AsTime(), Version: newest.GetVersion()}, nil
}

// execution reads the heartbeat's own health.
//
// DescribeWorkflowExecution is the API that reports a workflow task being
// retried, which is the difference between an execution that is stuck and a
// cluster that is gone. The two are otherwise identical on screen: both stop
// the counter and both leave the query unanswered.
func (r *Reader) execution(ctx context.Context) (ExecutionState, error) {
	resp, err := r.client.DescribeWorkflowExecution(ctx, heartbeat.WorkflowID, "")
	if err != nil {
		// A cluster that holds no such execution answered the question, so it
		// reports no execution running rather than a read that failed.
		var notFound *serviceerror.NotFound
		if errors.As(err, &notFound) {
			return ExecutionState{}, nil
		}
		return ExecutionState{}, fmt.Errorf("describe %s: %w", heartbeat.WorkflowID, err)
	}

	info := resp.GetWorkflowExecutionInfo()
	return ExecutionState{
		Running:            info.GetStatus() == enums.WORKFLOW_EXECUTION_STATUS_RUNNING,
		PendingTaskAttempt: resp.GetPendingWorkflowTask().GetAttempt(),
	}, nil
}

func (r *Reader) queryHeartbeat(ctx context.Context) QueryReading {
	start := time.Now()
	encoded, err := r.client.QueryWorkflow(ctx, heartbeat.WorkflowID, "", heartbeat.StateQuery)
	reading := QueryReading{Latency: time.Since(start)}

	if err != nil {
		reading.Err = fmt.Errorf("query %s: %w", heartbeat.WorkflowID, err)
		reading.Refused = refused(err)
		return reading
	}
	if err := encoded.Get(&reading.State); err != nil {
		reading.Err = fmt.Errorf("decode the %s query result: %w", heartbeat.StateQuery, err)
	}
	return reading
}

// refused reports the server declining the query outright rather than trying to
// answer it. A standby cluster answers this way when it will not relay to the
// active one, which is a different failure from a relay that went nowhere.
func refused(err error) bool {
	var notActive *serviceerror.NamespaceNotActive
	var denied *serviceerror.PermissionDenied
	var unimplemented *serviceerror.Unimplemented
	return errors.As(err, &notActive) || errors.As(err, &denied) || errors.As(err, &unimplemented)
}
