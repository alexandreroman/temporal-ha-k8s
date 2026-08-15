package peer_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/peer"
	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
)

func TestStateReadsThePeerSnapshot(t *testing.T) {
	t.Parallel()

	client := peer.New(serverFor(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/state" {
			t.Errorf("the peer was asked for %q, want /api/state", r.URL.Path)
		}
		if err := json.NewEncoder(w).Encode(state.Snapshot{ReadingCluster: "cluster-b"}); err != nil {
			t.Errorf("encode the snapshot: %v", err)
		}
	}))

	snapshot, err := client.State(context.Background())
	if err != nil {
		t.Fatalf("State() failed on an answering peer: %v", err)
	}
	if snapshot.ReadingCluster != "cluster-b" {
		t.Errorf("the snapshot reads %q, want the cluster the peer named: cluster-b", snapshot.ReadingCluster)
	}
}

// TestStateReportsAPeerThatSentNoSnapshot covers the answers that are not one.
// The caller renders the peer's card as unknown, so what matters is that none
// of these come back as a snapshot.
func TestStateReportsAPeerThatSentNoSnapshot(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		answer http.HandlerFunc
	}{
		{
			name: "the peer stands down",
			answer: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "standby", http.StatusServiceUnavailable)
			},
		},
		{
			name: "the peer answers something other than a snapshot",
			answer: func(w http.ResponseWriter, _ *http.Request) {
				if _, err := io.WriteString(w, "<html>gateway</html>"); err != nil {
					t.Errorf("write the answer: %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			snapshot, err := peer.New(serverFor(t, tt.answer)).State(context.Background())
			if err == nil {
				t.Fatal("State() succeeded, want an error: the peer sent no snapshot")
			}
			if snapshot != nil {
				t.Errorf("State() returned %+v alongside its error, want no snapshot", snapshot)
			}
		})
	}
}

func TestHealthReportsWhoClaimsTheTraffic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		want   state.PeerHealth
	}{
		{"the peer claims the traffic", http.StatusOK, state.PeerServing},
		{"the peer stands down", http.StatusServiceUnavailable, state.PeerStandby},
		{"the peer does not answer at all", 0, state.PeerUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			url := serverFor(t, func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, http.StatusText(tt.status), tt.status)
			})
			if tt.status == 0 {
				// A closed server refuses the connection, which is the shape of a
				// peer whose container is gone.
				url = closedServer(t)
			}

			if got := peer.New(url).Health(context.Background()); got != tt.want {
				t.Errorf("Health() = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestHealthReusesTheConnection guards the premise the client is built on. The
// transport only pools a connection whose body reached EOF, and the probe runs
// once a second, so a body left unread costs a handshake every second.
func TestHealthReusesTheConnection(t *testing.T) {
	t.Parallel()

	const probes = 5

	var opened atomic.Int64
	// The standby answer is the one that carries a body, and the one a frontend
	// gets from its peer for as long as it is the active side.
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "standby", http.StatusServiceUnavailable)
	}))
	server.Config.ConnState = func(_ net.Conn, connState http.ConnState) {
		if connState == http.StateNew {
			opened.Add(1)
		}
	}
	server.Start()
	t.Cleanup(server.Close)

	client := peer.New(server.URL)
	for range probes {
		if got := client.Health(context.Background()); got != state.PeerStandby {
			t.Fatalf("Health() = %v, want %v", got, state.PeerStandby)
		}
	}

	if got := opened.Load(); got >= probes {
		t.Errorf("%d probes opened %d connections, want them served over a pooled one", probes, got)
	}
}

func serverFor(t *testing.T, answer http.HandlerFunc) string {
	t.Helper()

	server := httptest.NewServer(answer)
	t.Cleanup(server.Close)
	return server.URL
}

// closedServer hands back a URL nothing listens on.
func closedServer(t *testing.T) string {
	t.Helper()

	server := httptest.NewServer(http.NotFoundHandler())
	url := server.URL
	server.Close()
	return url
}
