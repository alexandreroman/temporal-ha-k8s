package temporalx

import (
	"errors"
	"fmt"
	"testing"

	"go.temporal.io/api/serviceerror"
)

// TestRefused pins the three errors that separate a cluster declining the query
// from a relay that went nowhere. The card names a different outcome for each,
// and the difference is the whole point of the client-call row.
func TestRefused(t *testing.T) {
	t.Parallel()

	notActive := serviceerror.NewNamespaceNotActive("demo", "cluster-b", "cluster-a")

	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"the namespace is not active on the cluster being read", notActive, true},
		{"the server denies the call", serviceerror.NewPermissionDenied("denied", "no token"), true},
		{"the server does not implement the call", serviceerror.NewUnimplemented("no query handler"), true},
		{"the refusal travels wrapped", fmt.Errorf("query heartbeat: %w", notActive), true},
		{"the relay ran out of time", errors.New("context deadline exceeded"), false},
		{"the cluster holds no such execution", serviceerror.NewNotFound("no execution"), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := refused(tt.err); got != tt.want {
				t.Errorf("refused(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
