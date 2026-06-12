package oci

import "context"

// InstanceInfo is the minimal per-instance data the scaling logic needs.
type InstanceInfo struct {
	ID    string // OCID of the instance
	State string // raw OCI lifecycle state, e.g. "RUNNING"
}

// API abstracts the OCI Instance Pool operations used by the plugin.
// The real implementation lives in client.go; tests use a mock.
type API interface {
	// PoolSize returns the current target Size of the pool and the
	// compartment OCID the pool belongs to.
	PoolSize(ctx context.Context) (size int, compartmentID string, err error)

	// SetPoolSize sets the pool's target Size.
	SetPoolSize(ctx context.Context, size int) error

	// ListInstances returns the instances currently attached to the pool.
	ListInstances(ctx context.Context, compartmentID string) ([]InstanceInfo, error)

	// DetachInstance removes a specific instance from the pool, decrementing
	// the pool size and terminating the instance. Must be idempotent: an
	// already-gone instance is not an error.
	DetachInstance(ctx context.Context, instanceID string) error

	// PrivateIP returns the primary private IP of an instance.
	PrivateIP(ctx context.Context, compartmentID, instanceID string) (string, error)
}
