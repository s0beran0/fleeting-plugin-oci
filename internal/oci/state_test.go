package oci

import (
	"testing"

	"gitlab.com/gitlab-org/fleeting/fleeting/provider"
)

func TestMapState(t *testing.T) {
	cases := map[string]provider.State{
		"PROVISIONING":   provider.StateCreating,
		"Provisioning":   provider.StateCreating,
		"STARTING":       provider.StateCreating,
		"MOVING":         provider.StateCreating,
		"CREATING_IMAGE": provider.StateCreating,
		"RUNNING":        provider.StateRunning,
		"running":        provider.StateRunning,
		"STOPPING":       provider.StateDeleting,
		"TERMINATING":    provider.StateDeleting,
		"STOPPED":        provider.StateDeleted,
		"TERMINATED":     provider.StateDeleted,
		"somethingelse":  provider.StateDeleting,
	}
	for in, want := range cases {
		if got := MapState(in); got != want {
			t.Errorf("MapState(%q) = %q, want %q", in, got, want)
		}
	}
}
