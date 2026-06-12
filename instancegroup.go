package main

import (
	"context"
	"fmt"

	"github.com/hashicorp/go-hclog"
	ocipkg "github.com/s0beran0/fleeting-plugin-oci/internal/oci"
	"gitlab.com/gitlab-org/fleeting/fleeting/provider"
)

// Compile-time guard: InstanceGroup must satisfy the fleeting interface.
// This catches signature drift against the provider package at build time.
var _ provider.InstanceGroup = (*InstanceGroup)(nil)

// InstanceGroup implements provider.InstanceGroup for an OCI Instance Pool.
// Exported fields are populated from the [runners.autoscaler.plugin_config]
// TOML table by the fleeting plugin framework.
type InstanceGroup struct {
	InstancePoolID string `json:"instance_pool_id"`
	Region         string `json:"region"`
	TenancyID      string `json:"tenancy_id"`
	UserID         string `json:"user_id"`
	Fingerprint    string `json:"fingerprint"`
	PrivateKeyPath string `json:"private_key_path"`

	api      ocipkg.API
	settings provider.Settings
	log      hclog.Logger

	compartmentID string
}

// Increase raises the pool's target size by n.
func (g *InstanceGroup) Increase(ctx context.Context, n int) (int, error) {
	size, _, err := g.api.PoolSize(ctx)
	if err != nil {
		return 0, fmt.Errorf("reading pool size: %w", err)
	}
	if err := g.api.SetPoolSize(ctx, size+n); err != nil {
		return 0, fmt.Errorf("setting pool size to %d: %w", size+n, err)
	}
	return n, nil
}

// Decrease detaches the given instances from the pool. Each detach decrements
// the pool size and terminates the instance. Instances that fail to detach are
// omitted from the returned slice; the call as a whole only errors if nothing
// could be processed.
func (g *InstanceGroup) Decrease(ctx context.Context, instances []string) ([]string, error) {
	if len(instances) == 0 {
		return nil, nil
	}
	succeeded := make([]string, 0, len(instances))
	var lastErr error
	for _, id := range instances {
		if err := g.api.DetachInstance(ctx, id); err != nil {
			lastErr = err
			if g.log != nil {
				g.log.Error("detach failed", "instance", id, "err", err)
			}
			continue
		}
		succeeded = append(succeeded, id)
	}
	if len(succeeded) == 0 && lastErr != nil {
		return nil, fmt.Errorf("no instances detached: %w", lastErr)
	}
	return succeeded, nil
}

// Update lists the pool's instances and reports each instance's state to the
// fleeting reconciliation callback. It resolves and caches the compartment OCID
// from the pool on first use.
func (g *InstanceGroup) Update(ctx context.Context, fn func(instance string, state provider.State)) error {
	if g.compartmentID == "" {
		_, compartmentID, err := g.api.PoolSize(ctx)
		if err != nil {
			return fmt.Errorf("resolving compartment: %w", err)
		}
		g.compartmentID = compartmentID
	}
	instances, err := g.api.ListInstances(ctx, g.compartmentID)
	if err != nil {
		return fmt.Errorf("listing pool instances: %w", err)
	}
	for _, inst := range instances {
		fn(inst.ID, ocipkg.MapState(inst.State))
	}
	return nil
}

// ConnectInfo returns the SSH connection details for an instance: its private
// IP plus the connector configuration supplied by the runner.
func (g *InstanceGroup) ConnectInfo(ctx context.Context, instance string) (provider.ConnectInfo, error) {
	if g.compartmentID == "" {
		_, compartmentID, err := g.api.PoolSize(ctx)
		if err != nil {
			return provider.ConnectInfo{}, fmt.Errorf("resolving compartment: %w", err)
		}
		g.compartmentID = compartmentID
	}
	ip, err := g.api.PrivateIP(ctx, g.compartmentID, instance)
	if err != nil {
		return provider.ConnectInfo{}, fmt.Errorf("resolving private IP for %s: %w", instance, err)
	}
	return provider.ConnectInfo{
		ConnectorConfig: g.settings.ConnectorConfig,
		ID:              instance,
		InternalAddr:    ip,
	}, nil
}

// Init wires up the OCI client from the plugin configuration and returns
// provider metadata. If g.api is already set (tests), client construction is
// skipped.
func (g *InstanceGroup) Init(ctx context.Context, logger hclog.Logger, settings provider.Settings) (provider.ProviderInfo, error) {
	g.log = logger
	g.settings = settings

	if g.InstancePoolID == "" {
		return provider.ProviderInfo{}, fmt.Errorf("instance_pool_id is required")
	}

	if g.api == nil {
		api, err := ocipkg.NewClient(ocipkg.ClientConfig{
			InstancePoolID: g.InstancePoolID,
			Region:         g.Region,
			TenancyID:      g.TenancyID,
			UserID:         g.UserID,
			Fingerprint:    g.Fingerprint,
			PrivateKeyPath: g.PrivateKeyPath,
		})
		if err != nil {
			return provider.ProviderInfo{}, fmt.Errorf("creating OCI client: %w", err)
		}
		if api == nil {
			return provider.ProviderInfo{}, fmt.Errorf("creating OCI client: returned nil client")
		}
		g.api = api
	}

	return provider.ProviderInfo{
		ID:      g.InstancePoolID,
		Version: Version,
	}, nil
}

// Heartbeat is a no-op: OCI Instance Pools do not require liveness pings.
func (g *InstanceGroup) Heartbeat(ctx context.Context, instance string) error { return nil }

// Shutdown is a no-op: there are no long-lived resources to release.
func (g *InstanceGroup) Shutdown(ctx context.Context) error { return nil }

// Suspend is unsupported; instances are detached via Decrease instead.
func (g *InstanceGroup) Suspend(ctx context.Context, instances []string) ([]string, error) {
	return nil, nil
}

// Resume is unsupported; see Suspend.
func (g *InstanceGroup) Resume(ctx context.Context, instances []string) ([]string, error) {
	return nil, nil
}
