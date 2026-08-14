package state_test

import (
	"testing"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/state"
)

func TestShouldServe(t *testing.T) {
	tests := []struct {
		name          string
		activeCluster string
		myCluster     string
		peer          state.PeerHealth
		want          bool
		wantPeerAsked bool
	}{
		{
			name:          "local Temporal did not answer",
			activeCluster: "",
			myCluster:     "cluster-a",
			want:          false,
		},
		{
			name:          "my cluster is the active one",
			activeCluster: "cluster-a",
			myCluster:     "cluster-a",
			want:          true,
		},
		{
			name:          "standby while the peer claims the traffic",
			activeCluster: "cluster-a",
			myCluster:     "cluster-b",
			peer:          state.PeerServing,
			want:          false,
			wantPeerAsked: true,
		},
		{
			name:          "standby while the peer stands down",
			activeCluster: "cluster-a",
			myCluster:     "cluster-b",
			peer:          state.PeerStandby,
			want:          true,
			wantPeerAsked: true,
		},
		{
			name:          "standby while the peer is silent",
			activeCluster: "cluster-a",
			myCluster:     "cluster-b",
			peer:          state.PeerUnknown,
			want:          true,
			wantPeerAsked: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			asked := false
			got := state.ShouldServe(tt.activeCluster, tt.myCluster, func() state.PeerHealth {
				asked = true
				return tt.peer
			})

			if got != tt.want {
				t.Errorf("ShouldServe() = %v, want %v", got, tt.want)
			}
			if asked != tt.wantPeerAsked {
				t.Errorf("peer asked = %v, want %v", asked, tt.wantPeerAsked)
			}
		})
	}
}

// TestShouldServeWhenTheActiveClusterDies covers the case the health predicate
// exists for: cluster-a was active and is gone, so no instance can claim to be
// active and exactly one must still take the traffic.
func TestShouldServeWhenTheActiveClusterDies(t *testing.T) {
	t.Parallel()

	// The frontend attached to the dead cluster reads nothing.
	onDeadCluster := state.ShouldServe("", "cluster-a", func() state.PeerHealth {
		t.Error("the peer must not be asked when the local cluster is unreachable")
		return state.PeerUnknown
	})
	if onDeadCluster {
		t.Error("the frontend on the dead cluster serves traffic, want it to stand down")
	}

	// Its peer still reads cluster-a as the active one and finds nobody home.
	onSurvivor := state.ShouldServe("cluster-a", "cluster-b", func() state.PeerHealth {
		return state.PeerUnknown
	})
	if !onSurvivor {
		t.Error("the surviving frontend stands down, want it to take the traffic")
	}
}

// TestShouldServeWhenBothClustersAreDown asserts nothing claims traffic when
// there is nothing left to read.
func TestShouldServeWhenBothClustersAreDown(t *testing.T) {
	t.Parallel()

	for _, cluster := range []string{"cluster-a", "cluster-b"} {
		if state.ShouldServe("", cluster, func() state.PeerHealth { return state.PeerUnknown }) {
			t.Errorf("the frontend on %s serves traffic, want it to stand down", cluster)
		}
	}
}
