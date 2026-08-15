// Package config reads the environment each demo process is configured with.
package config

import (
	"fmt"
	"os"
	"strings"
)

// Common is what every process needs: who it is, and the single cluster it is
// pinned to. Nothing here is discovered at runtime — a process that reached
// more than one cluster would break the demo's premise that each component
// holds exactly one Temporal connection.
type Common struct {
	InstanceName string
	ClusterName  string
	Address      string
	Namespace    string
	TaskQueue    string
}

// Frontend adds what only the HTTP frontend needs.
type Frontend struct {
	Common
	ListenAddr string
	PeerURL    string
}

// LoadCommon reads the variables every process shares.
func LoadCommon() (Common, error) {
	var l loader
	cfg := readCommon(&l)
	return cfg, l.err()
}

// LoadFrontend reads the frontend's variables on top of the shared ones. Both
// sets go through one loader, so a container missing variables from either set
// is told about all of them at once.
func LoadFrontend() (Frontend, error) {
	var l loader
	cfg := Frontend{
		Common:     readCommon(&l),
		ListenAddr: l.orDefault("LISTEN_ADDR", ":8080"),
		PeerURL:    l.required("PEER_URL"),
	}
	return cfg, l.err()
}

// readCommon reads the shared variables through a loader the caller owns.
func readCommon(l *loader) Common {
	return Common{
		InstanceName: l.required("INSTANCE_NAME"),
		ClusterName:  l.required("CLUSTER_NAME"),
		Address:      l.required("TEMPORAL_ADDRESS"),
		Namespace:    l.orDefault("TEMPORAL_NAMESPACE", "demo"),
		TaskQueue:    l.orDefault("TASK_QUEUE", "demo"),
	}
}

// loader gathers every unset required variable, so a misconfigured container
// names all of them on its first and only start-up attempt.
type loader struct {
	missing []string
}

func (l *loader) required(name string) string {
	value := os.Getenv(name)
	if value == "" {
		l.missing = append(l.missing, name)
	}
	return value
}

func (l *loader) orDefault(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func (l *loader) err() error {
	if len(l.missing) == 0 {
		return nil
	}
	return fmt.Errorf("unset environment variables: %s", strings.Join(l.missing, ", "))
}
