package oci

import (
	"context"
	"fmt"
	"os"

	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
)

// ClientConfig holds the OCI auth + target pool configuration.
type ClientConfig struct {
	InstancePoolID string
	Region         string
	TenancyID      string
	UserID         string
	Fingerprint    string
	PrivateKeyPath string
}

// client is the real API implementation backed by the OCI Go SDK.
type client struct {
	poolID  string
	compute core.ComputeClient
	mgmt    core.ComputeManagementClient
	network core.VirtualNetworkClient
}

// NewClient builds an OCI API client from API-key credentials.
func NewClient(cfg ClientConfig) (API, error) {
	keyBytes, err := os.ReadFile(cfg.PrivateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("reading private key %s: %w", cfg.PrivateKeyPath, err)
	}
	provider := common.NewRawConfigurationProvider(
		cfg.TenancyID, cfg.UserID, cfg.Region, cfg.Fingerprint, string(keyBytes), nil,
	)

	mgmt, err := core.NewComputeManagementClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, fmt.Errorf("compute mgmt client: %w", err)
	}
	compute, err := core.NewComputeClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, fmt.Errorf("compute client: %w", err)
	}
	network, err := core.NewVirtualNetworkClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, fmt.Errorf("network client: %w", err)
	}

	return &client{
		poolID:  cfg.InstancePoolID,
		compute: compute,
		mgmt:    mgmt,
		network: network,
	}, nil
}

func (c *client) PoolSize(ctx context.Context) (int, string, error) {
	resp, err := c.mgmt.GetInstancePool(ctx, core.GetInstancePoolRequest{
		InstancePoolId: &c.poolID,
	})
	if err != nil {
		return 0, "", err
	}
	// GetInstancePoolResponse embeds InstancePool directly, so resp.Size and
	// resp.CompartmentId are promoted fields from the embedded struct.
	if resp.Size == nil || resp.CompartmentId == nil {
		return 0, "", fmt.Errorf("instance pool returned nil size or compartment")
	}
	return *resp.Size, *resp.CompartmentId, nil
}

func (c *client) SetPoolSize(ctx context.Context, size int) error {
	_, err := c.mgmt.UpdateInstancePool(ctx, core.UpdateInstancePoolRequest{
		InstancePoolId: &c.poolID,
		UpdateInstancePoolDetails: core.UpdateInstancePoolDetails{
			Size: &size,
		},
	})
	return err
}

func (c *client) ListInstances(ctx context.Context, compartmentID string) ([]InstanceInfo, error) {
	var out []InstanceInfo
	var page *string
	for {
		resp, err := c.mgmt.ListInstancePoolInstances(ctx, core.ListInstancePoolInstancesRequest{
			CompartmentId:  &compartmentID,
			InstancePoolId: &c.poolID,
			Page:           page,
		})
		if err != nil {
			return nil, err
		}
		// resp.Items is []core.InstanceSummary; Id and State are *string fields.
		for _, it := range resp.Items {
			info := InstanceInfo{}
			if it.Id != nil {
				info.ID = *it.Id
			}
			if it.State != nil {
				info.State = *it.State
			}
			out = append(out, info)
		}
		if resp.OpcNextPage == nil {
			break
		}
		page = resp.OpcNextPage
	}
	return out, nil
}

func (c *client) DetachInstance(ctx context.Context, instanceID string) error {
	decrement := true
	terminate := true
	_, err := c.mgmt.DetachInstancePoolInstance(ctx, core.DetachInstancePoolInstanceRequest{
		InstancePoolId: &c.poolID,
		DetachInstancePoolInstanceDetails: core.DetachInstancePoolInstanceDetails{
			InstanceId:      &instanceID,
			IsDecrementSize: &decrement,
			IsAutoTerminate: &terminate,
		},
	})
	if err != nil {
		// Treat an already-gone instance as success (idempotent detach):
		// a 404 means the instance is no longer in the pool.
		if se, ok := common.IsServiceError(err); ok && se.GetHTTPStatusCode() == 404 {
			return nil
		}
		return err
	}
	return nil
}

func (c *client) PrivateIP(ctx context.Context, compartmentID, instanceID string) (string, error) {
	att, err := c.compute.ListVnicAttachments(ctx, core.ListVnicAttachmentsRequest{
		CompartmentId: &compartmentID,
		InstanceId:    &instanceID,
	})
	if err != nil {
		return "", err
	}
	// att.Items is []core.VnicAttachment; GetVnicResponse embeds Vnic directly.
	for _, a := range att.Items {
		if a.VnicId == nil {
			continue
		}
		vnic, err := c.network.GetVnic(ctx, core.GetVnicRequest{VnicId: a.VnicId})
		if err != nil {
			return "", err
		}
		if vnic.PrivateIp != nil && *vnic.PrivateIp != "" {
			return *vnic.PrivateIp, nil
		}
	}
	return "", fmt.Errorf("no private IP found for instance %s", instanceID)
}
