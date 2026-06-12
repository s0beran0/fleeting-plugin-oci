# fleeting-plugin-oci

A community [fleeting](https://gitlab.com/gitlab-org/fleeting/fleeting) plugin
that lets GitLab Runner's `docker-autoscaler` (and `instance`) executor autoscale
an existing **Oracle Cloud Infrastructure (OCI) Instance Pool**.

The plugin only scales the pool. The VM shape, image, and **disk (boot volume
size + VPUs/GB performance)** are defined in the pool's **Instance
Configuration**, managed by you via Terraform or the OCI console.

## How it works

| fleeting operation | OCI call |
|---|---|
| Increase | `UpdateInstancePool` (size + n) |
| Decrease | `DetachInstancePoolInstance` (isDecrementSize=true, isAutoTerminate=true) |
| Update   | `ListInstancePoolInstances` |
| ConnectInfo | `ListVnicAttachments` + `GetVnic` (private IP) |

Authentication uses an OCI API key (raw configuration provider).

## Prerequisites

- An OCI **Instance Configuration** defining the VM (shape, image, networking,
  boot volume size and `vpusPerGB`).
- An OCI **Instance Pool** created from that Instance Configuration, in the
  subnet your runner can reach.
- An OCI **API key** (user OCID, tenancy OCID, fingerprint, region, PEM key).

## Build

```bash
go build -o fleeting-plugin-oci .
```

Copy the binary to the runner host (e.g. `/usr/local/bin/fleeting-plugin-oci`).

## Configuration

```toml
[[runners]]
  name = "oci-docker-heavy"
  url = "https://gitlab.example.com"
  token = "glrt-..."
  executor = "docker-autoscaler"

  [runners.docker]
    image = "ruby:3.3"
    privileged = false

  [runners.autoscaler]
    plugin = "/usr/local/bin/fleeting-plugin-oci"
    capacity_per_instance = 1
    max_use_count = 1
    max_instances = 10

    [runners.autoscaler.plugin_config]
      instance_pool_id = "ocid1.instancepool.oc1..."
      region           = "sa-saopaulo-1"
      tenancy_id       = "ocid1.tenancy.oc1..."
      user_id          = "ocid1.user.oc1..."
      fingerprint      = "aa:bb:cc:dd:ee:ff:..."
      private_key_path = "/etc/gitlab-runner/.oci/oci_api_key.pem"

    [runners.autoscaler.connector_config]
      username          = "ubuntu"
      use_external_addr = false

    [[runners.autoscaler.policy]]
      idle_count = 1
      idle_time  = "2m0s"
```

### plugin_config reference

| Key | Description |
|---|---|
| `instance_pool_id` | OCID of the pre-existing Instance Pool to scale. |
| `region` | OCI region identifier, e.g. `sa-saopaulo-1`. |
| `tenancy_id` | Tenancy OCID. |
| `user_id` | User OCID owning the API key. |
| `fingerprint` | API key fingerprint. |
| `private_key_path` | Path to the API private key (PEM) on the runner host. |

The compartment is derived automatically from the Instance Pool — you do not
configure it.

## Controlling disk performance

Edit the **Instance Configuration** (not this plugin):

- `bootVolumeSizeInGBs` — boot volume size.
- `bootVolumeVpusPerGB` — performance: 10 = Balanced, 20 = Higher Performance,
  up to 120 = Ultra High Performance.

Then update the pool to use the new Instance Configuration. New VMs launched by
the pool inherit the new disk settings; the plugin needs no changes.

## Development

```bash
go test ./...      # unit tests (logic is mocked behind the oci.API interface)
go vet ./...
go build -o fleeting-plugin-oci .
```

The OCI SDK calls live in `internal/oci/client.go` and are validated by build +
manual integration testing, not unit tests. All scaling logic in
`instancegroup.go` is unit-tested against a mock `oci.API`.

## License

MIT — see [LICENSE](LICENSE).

## Validation

(Fill in after the manual integration test against a real OCI Instance Pool:
pool OCID used, job result, VM lifecycle observed.)
