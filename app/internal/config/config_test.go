package config_test

import (
	"strings"
	"testing"

	"github.com/alexandreroman/temporal-ha-k8s/app/internal/config"
)

func TestLoadFrontend(t *testing.T) {
	tests := []struct {
		name  string
		unset []string
		want  []string
	}{
		{
			name: "every variable is set",
		},
		{
			// The container gets one start-up attempt, so an operator fixing the
			// first name in the error must not be sent back for a second.
			name:  "a shared variable and a frontend one are both unset",
			unset: []string{"TEMPORAL_ADDRESS", "PEER_URL"},
			want:  []string{"TEMPORAL_ADDRESS", "PEER_URL"},
		},
		{
			name:  "only the frontend variable is unset",
			unset: []string{"PEER_URL"},
			want:  []string{"PEER_URL"},
		},
	}

	for _, tt := range tests {
		// t.Setenv rules the subtests out of running in parallel.
		t.Run(tt.name, func(t *testing.T) {
			for name, value := range environment(tt.unset...) {
				t.Setenv(name, value)
			}

			cfg, err := config.LoadFrontend()
			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("LoadFrontend() failed on a complete environment: %v", err)
				}
				assertDefaults(t, cfg)
				return
			}

			if err == nil {
				t.Fatalf("LoadFrontend() succeeded with %v unset, want an error", tt.unset)
			}
			for _, name := range tt.want {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("the error %q does not name %s", err, name)
				}
			}
		})
	}
}

func assertDefaults(t *testing.T, cfg config.Frontend) {
	t.Helper()

	if cfg.InstanceName != "frontend-a" || cfg.ClusterName != "cluster-a" {
		t.Errorf("identity = %q on %q, want frontend-a on cluster-a", cfg.InstanceName, cfg.ClusterName)
	}
	if cfg.Address != "temporal-a:7233" || cfg.PeerURL != "http://frontend-b:8080" {
		t.Errorf("addresses = %q and %q, want the environment's values", cfg.Address, cfg.PeerURL)
	}
	if cfg.Namespace != "demo" || cfg.TaskQueue != "demo" || cfg.ListenAddr != ":8080" {
		t.Errorf("defaults = namespace %q, task queue %q, listen %q, want demo, demo and :8080",
			cfg.Namespace, cfg.TaskQueue, cfg.ListenAddr)
	}
}

// environment is a complete frontend environment, with the variables a case
// wants missing blanked out. The optional ones are blanked throughout, so the
// defaults are what the test reads whatever the shell running it carries.
func environment(unset ...string) map[string]string {
	env := map[string]string{
		"INSTANCE_NAME":      "frontend-a",
		"CLUSTER_NAME":       "cluster-a",
		"TEMPORAL_ADDRESS":   "temporal-a:7233",
		"PEER_URL":           "http://frontend-b:8080",
		"TEMPORAL_NAMESPACE": "",
		"TASK_QUEUE":         "",
		"LISTEN_ADDR":        "",
	}
	for _, name := range unset {
		env[name] = ""
	}
	return env
}
