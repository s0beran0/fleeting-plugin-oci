// Package oci contains the OCI-specific logic for the fleeting plugin:
// the lifecycle-state mapping and the Instance Pool API abstraction.
package oci

import (
	"strings"

	"gitlab.com/gitlab-org/fleeting/fleeting/provider"
)

// MapState converts an OCI instance lifecycle state (as returned by the
// Instance Pool API) into the fleeting state model. The comparison is
// case-insensitive. Unknown states are treated as "deleting" so the runner
// stops scheduling onto an instance it cannot account for.
func MapState(ociState string) provider.State {
	switch strings.ToUpper(strings.TrimSpace(ociState)) {
	case "PROVISIONING", "STARTING", "MOVING", "CREATING_IMAGE":
		return provider.StateCreating
	case "RUNNING":
		return provider.StateRunning
	case "STOPPING", "TERMINATING":
		return provider.StateDeleting
	case "STOPPED", "TERMINATED":
		return provider.StateDeleted
	default:
		return provider.StateDeleting
	}
}
