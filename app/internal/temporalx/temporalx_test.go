package temporalx_test

import (
	"testing"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/temporalx"
)

func TestClusterForVersion(t *testing.T) {
	group := []temporalx.PeerLink{
		{Name: "cluster-a", InitialFailoverVersion: 1},
		{Name: "cluster-b", InitialFailoverVersion: 2},
	}

	tests := []struct {
		name      string
		version   int64
		increment int64
		clusters  []temporalx.PeerLink
		want      string
	}{
		{"initial version of the first cluster", 1, 10, group, "cluster-a"},
		{"initial version of the second cluster", 2, 10, group, "cluster-b"},
		{"after one failover back to the first", 11, 10, group, "cluster-a"},
		{"after one failover to the second", 12, 10, group, "cluster-b"},
		{"after many failovers", 1002, 10, group, "cluster-b"},
		{"a residue no cluster owns", 5, 10, group, ""},
		{"the increment is not known yet", 12, 0, group, ""},
		{"the group is not known yet", 12, 10, nil, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := temporalx.ClusterForVersion(tt.version, tt.increment, tt.clusters)
			if got != tt.want {
				t.Errorf("ClusterForVersion(%d, %d) = %q, want %q", tt.version, tt.increment, got, tt.want)
			}
		})
	}
}
