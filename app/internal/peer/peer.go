// Package peer reads the other frontend over plain HTTP.
//
// It is the only way a frontend learns what its counterpart's cluster looks
// like from up close: Temporal never forwards a read, so a task queue is only
// visible to the frontend attached to its cluster. This is application to
// application traffic, not Temporal gRPC, so the rule that each process holds
// exactly one Temporal connection still holds.
package peer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
)

const (
	// stateTimeout keeps a silent peer from delaying the local poll cycle.
	stateTimeout = 500 * time.Millisecond

	// healthTimeout is shorter still: the load balancer probes every second and
	// a health answer that arrives late is an unhealthy answer.
	healthTimeout = 300 * time.Millisecond

	// drainLimit bounds the read that hands a connection back to the idle pool.
	// A peer answering more than this is not answering the contract, so its
	// connection is worth dropping rather than reading to the end.
	drainLimit = 1 << 20
)

// Client talks to one peer frontend.
type Client struct {
	baseURL string
	http    *http.Client
}

// New builds the client for a peer reachable at baseURL.
func New(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		// Connections are reused across polls, so a peer that stops answering
		// costs a timeout rather than a fresh handshake every second.
		http: &http.Client{},
	}
}

// State fetches the peer's snapshot. The error is worth logging but not acting
// on: a snapshot that did not arrive is rendered as unknown, never as absent.
func (c *Client) State(ctx context.Context) (*state.Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, stateTimeout)
	defer cancel()

	resp, err := c.get(ctx, "/api/state")
	if err != nil {
		return nil, err
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("peer answered %s on /api/state", resp.Status)
	}

	var snapshot state.Snapshot
	if err := json.NewDecoder(resp.Body).Decode(&snapshot); err != nil {
		return nil, fmt.Errorf("decode the peer snapshot: %w", err)
	}
	return &snapshot, nil
}

// Health asks the peer whether it is claiming the traffic.
func (c *Client) Health(ctx context.Context) state.PeerHealth {
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()

	resp, err := c.get(ctx, "/healthz")
	if err != nil {
		return state.PeerUnknown
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode == http.StatusOK {
		return state.PeerServing
	}
	return state.PeerStandby
}

// drainAndClose hands the connection back to the transport's idle pool, which
// only takes a body that reached EOF. A body left unread costs a fresh
// handshake on the next call, and the health probe makes one every second.
func drainAndClose(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, io.LimitReader(body, drainLimit))
	body.Close()
}

func (c *Client) get(ctx context.Context, path string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("build the request for %s%s: %w", c.baseURL, path, err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call %s%s: %w", c.baseURL, path, err)
	}
	return resp, nil
}
