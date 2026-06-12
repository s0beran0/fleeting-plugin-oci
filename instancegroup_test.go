package main

import (
	"context"
	"errors"
	"testing"

	ocipkg "github.com/s0beran0/fleeting-plugin-oci/internal/oci"
	"gitlab.com/gitlab-org/fleeting/fleeting/provider"
)

// mockAPI is a hand-written test double for ocipkg.API.
type mockAPI struct {
	size          int
	compartmentID string
	instances     []ocipkg.InstanceInfo
	detached      []string
	ips           map[string]string

	poolSizeErr error
	setSizeErr  error
	listErr     error
	detachErr   error
	// detachFailIDs makes DetachInstance fail for specific instance IDs,
	// enabling partial-failure tests.
	detachFailIDs map[string]bool
}

func (m *mockAPI) PoolSize(ctx context.Context) (int, string, error) {
	if m.poolSizeErr != nil {
		return 0, "", m.poolSizeErr
	}
	return m.size, m.compartmentID, nil
}
func (m *mockAPI) SetPoolSize(ctx context.Context, size int) error {
	if m.setSizeErr != nil {
		return m.setSizeErr
	}
	m.size = size
	return nil
}
func (m *mockAPI) ListInstances(ctx context.Context, compartmentID string) ([]ocipkg.InstanceInfo, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.instances, nil
}
func (m *mockAPI) DetachInstance(ctx context.Context, instanceID string) error {
	if m.detachErr != nil {
		return m.detachErr
	}
	if m.detachFailIDs[instanceID] {
		return errors.New("detach failed for " + instanceID)
	}
	m.detached = append(m.detached, instanceID)
	return nil
}
func (m *mockAPI) PrivateIP(ctx context.Context, compartmentID, instanceID string) (string, error) {
	return m.ips[instanceID], nil
}

func TestDecrease(t *testing.T) {
	m := &mockAPI{size: 3, compartmentID: "ocid1.compartment.oc1..c"}
	g := &InstanceGroup{api: m}

	ids := []string{"ocid1.instance.oc1..a", "ocid1.instance.oc1..b"}
	got, err := g.Decrease(context.Background(), ids)
	if err != nil {
		t.Fatalf("Decrease returned error: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("Decrease succeeded = %v, want 2 ids", got)
	}
	if len(m.detached) != 2 {
		t.Errorf("detached = %v, want 2 instances", m.detached)
	}
}

func TestIncrease(t *testing.T) {
	m := &mockAPI{size: 2, compartmentID: "ocid1.compartment.oc1..c"}
	g := &InstanceGroup{api: m}

	got, err := g.Increase(context.Background(), 3)
	if err != nil {
		t.Fatalf("Increase returned error: %v", err)
	}
	if got != 3 {
		t.Errorf("Increase succeeded = %d, want 3", got)
	}
	if m.size != 5 {
		t.Errorf("pool size = %d, want 5", m.size)
	}
}

func TestNoOpMethods(t *testing.T) {
	g := &InstanceGroup{}
	ctx := context.Background()

	if err := g.Heartbeat(ctx, "x"); err != nil {
		t.Errorf("Heartbeat error: %v", err)
	}
	if err := g.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown error: %v", err)
	}
	if got, err := g.Suspend(ctx, []string{"x"}); err != nil || got != nil {
		t.Errorf("Suspend = (%v, %v), want (nil, nil)", got, err)
	}
	if got, err := g.Resume(ctx, []string{"x"}); err != nil || got != nil {
		t.Errorf("Resume = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestConnectInfo(t *testing.T) {
	m := &mockAPI{
		compartmentID: "ocid1.compartment.oc1..c",
		ips:           map[string]string{"ocid1.instance.oc1..a": "10.0.0.42"},
	}
	g := &InstanceGroup{
		api:           m,
		compartmentID: "ocid1.compartment.oc1..c",
		settings: provider.Settings{
			ConnectorConfig: provider.ConnectorConfig{Username: "ubuntu"},
		},
	}

	info, err := g.ConnectInfo(context.Background(), "ocid1.instance.oc1..a")
	if err != nil {
		t.Fatalf("ConnectInfo returned error: %v", err)
	}
	if info.InternalAddr != "10.0.0.42" {
		t.Errorf("InternalAddr = %q, want 10.0.0.42", info.InternalAddr)
	}
	if info.Username != "ubuntu" {
		t.Errorf("Username = %q, want ubuntu", info.Username)
	}
	if info.ID != "ocid1.instance.oc1..a" {
		t.Errorf("ID = %q, want the instance OCID", info.ID)
	}
}

func TestUpdate(t *testing.T) {
	m := &mockAPI{
		size:          2,
		compartmentID: "ocid1.compartment.oc1..c",
		instances: []ocipkg.InstanceInfo{
			{ID: "ocid1.instance.oc1..a", State: "RUNNING"},
			{ID: "ocid1.instance.oc1..b", State: "PROVISIONING"},
		},
	}
	g := &InstanceGroup{api: m, compartmentID: "ocid1.compartment.oc1..c"}

	seen := map[string]string{}
	err := g.Update(context.Background(), func(id string, state provider.State) {
		seen[id] = string(state)
	})
	if err != nil {
		t.Fatalf("Update returned error: %v", err)
	}
	if seen["ocid1.instance.oc1..a"] != string(provider.StateRunning) {
		t.Errorf("instance a state = %q, want running", seen["ocid1.instance.oc1..a"])
	}
	if seen["ocid1.instance.oc1..b"] != string(provider.StateCreating) {
		t.Errorf("instance b state = %q, want creating", seen["ocid1.instance.oc1..b"])
	}
}

func TestIncreaseSetSizeError(t *testing.T) {
	m := &mockAPI{size: 2, setSizeErr: errors.New("boom")}
	g := &InstanceGroup{api: m}

	got, err := g.Increase(context.Background(), 1)
	if err == nil {
		t.Fatal("Increase should return error when SetPoolSize fails")
	}
	if got != 0 {
		t.Errorf("Increase succeeded = %d, want 0 on error", got)
	}
}

func TestDecreasePartialFailure(t *testing.T) {
	m := &mockAPI{detachFailIDs: map[string]bool{"bad": true}}
	g := &InstanceGroup{api: m}

	got, err := g.Decrease(context.Background(), []string{"good", "bad"})
	if err != nil {
		t.Fatalf("Decrease should not error when at least one succeeds: %v", err)
	}
	if len(got) != 1 || got[0] != "good" {
		t.Errorf("Decrease succeeded = %v, want [good]", got)
	}
}

func TestDecreaseAllFail(t *testing.T) {
	m := &mockAPI{detachErr: errors.New("boom")}
	g := &InstanceGroup{api: m}

	got, err := g.Decrease(context.Background(), []string{"a", "b"})
	if err == nil {
		t.Fatal("Decrease should error when every detach fails")
	}
	if got != nil {
		t.Errorf("Decrease succeeded = %v, want nil", got)
	}
}

func TestUpdateCompartmentResolveError(t *testing.T) {
	m := &mockAPI{poolSizeErr: errors.New("boom")}
	g := &InstanceGroup{api: m} // compartmentID empty -> triggers lazy resolution

	err := g.Update(context.Background(), func(string, provider.State) {})
	if err == nil {
		t.Fatal("Update should error when compartment resolution fails")
	}
}

func TestConnectInfoCompartmentResolveError(t *testing.T) {
	m := &mockAPI{poolSizeErr: errors.New("boom")}
	g := &InstanceGroup{api: m} // compartmentID empty -> triggers lazy resolution

	_, err := g.ConnectInfo(context.Background(), "ocid1.instance.oc1..a")
	if err == nil {
		t.Fatal("ConnectInfo should error when compartment resolution fails")
	}
}

func TestInitRequiresPoolID(t *testing.T) {
	g := &InstanceGroup{api: &mockAPI{}} // api pre-injected so no real client is built
	_, err := g.Init(context.Background(), nil, provider.Settings{})
	if err == nil {
		t.Fatal("Init should error when instance_pool_id is empty")
	}
}

func TestInitWithInjectedAPI(t *testing.T) {
	m := &mockAPI{}
	g := &InstanceGroup{InstancePoolID: "ocid1.instancepool.oc1..p", api: m}

	info, err := g.Init(context.Background(), nil, provider.Settings{
		ConnectorConfig: provider.ConnectorConfig{Username: "ubuntu"},
	})
	if err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	if info.ID != "ocid1.instancepool.oc1..p" {
		t.Errorf("ProviderInfo.ID = %q, want the pool OCID", info.ID)
	}
	if info.Version != Version {
		t.Errorf("ProviderInfo.Version = %q, want %q", info.Version, Version)
	}
	if g.settings.Username != "ubuntu" {
		t.Errorf("settings not stored: Username = %q, want ubuntu", g.settings.Username)
	}
}
