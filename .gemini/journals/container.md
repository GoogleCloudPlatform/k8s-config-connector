### [2026-07-24] ContainerD / GKE Registry Access Secrets & Test Setup
- **Context**: Running containerD / GKE private registry access tests against real GCP or mockGCP for `ContainerCluster` and `ContainerNodePool`.
- **Problem**: ContainerD tests require Secret Manager secrets (`kcc-test-ca-cert`, `kcc-test-client-cert`, `kcc-test-client-key`) and IAM `roles/secretmanager.secretAccessor` permissions for the GKE Robot Service Account (`service-${PROJECT_NUM}@container-engine-robot.iam.gserviceaccount.com`).
- **Solution**: Run `E2E_PROJECT_ID=<project_id> dev/tasks/setup-test-containerd-secrets` before executing real GCP tests or generating golden files for `containerdConfig`.
- **Impact**: Prevents 403 Forbidden / Secret NotFound errors during containerD E2E fixture reconciliation.

### [2026-12-14] ContainerCluster autoProvisioningDefaults.diskType TPG Schema & Mock Alignment
- **Context**: Adding `clusterAutoscaling.autoProvisioningDefaults.diskType` to `ContainerCluster`.
- **Problem**: In older vendored TPG, `ValidateFunc` for `auto_provisioning_defaults.disk_type` only allowed `pd-standard`, `pd-ssd`, and `pd-balanced`, but was missing `hyperdisk-balanced`. Adding `Default: "pd-standard"` was evaluated but rejected: setting `Default: "pd-standard"` in TPG causes Terraform to inject `"pd-standard"` as desired state for existing clusters that configure `autoProvisioningDefaults` without `diskType`, while GCP returns empty `diskType` when omitted; this triggered spurious reconciliation diffs and unwanted `UpdateCluster` (`DesiredClusterAutoscaling`) requests on existing clusters (e.g. `containercluster-dataplanev2`). Additionally, proto validation (`V7`) against `.build/googleapis.pb` failed on `enableK8sTokensViaDns` which is present in GKE v1beta1 REST API and TPG but absent in pinned googleapis proto descriptors.
- **Solution**:
  1. Add `"hyperdisk-balanced"` to `ValidateFunc` for `auto_provisioning_defaults.disk_type` in `resource_container_cluster.go`, aligned with upstream TPG. Do not add `Default: "pd-standard"` to avoid unwanted update diffs on existing clusters.
  2. Add `google.container.v1beta1.CreateClusterRequest` and related container messages to `discardUnknown` in `pkg/test/httplogreport/validator/protovalidate.go`.
  3. Support `filepath.Base(testName)` in `tests/e2e/ratcheting.go` when checking `containercluster-autoscaling` so re-reconciliation passes whether full path or base name is supplied.

### [2026-12-19] ContainerCluster secretManagerConfig TPG Schema & Mock Alignment
- **Context**: Adding `secretManagerConfig` and nested `rotationConfig` to `ContainerCluster`.
- **Problem**: `secret_manager_config` in GKE REST API and TPG beta configures the Secret Manager CSI driver and optional secret auto-rotation (`rotation_interval`). `ForceSendFields: []string{"Enabled"}` is required on `container.RotationConfig` to ensure `enabled: false` is not dropped during serialization due to `json:",omitempty"`. When omitted from KRM spec, live state returns nil, so `flattenSecretManagerConfig` returns `nil` when `c == nil` to avoid synthesizing unconfigured state. In MockGCP `UpdateCluster`, `update.DesiredSecretManagerConfig` must be handled and cleared to prevent unexpected field failures.
- **Solution**:
  1. Implemented `secret_manager_config` schema, `expandSecretManagerConfig` (with `ForceSendFields` on `Enabled` for both `SecretManagerConfig` and `RotationConfig`), and `flattenSecretManagerConfig` (returning `nil` for empty blocks) in vendored TPG `resource_container_cluster.go`.
  2. Implemented `UpdateCluster` handling for `update.DesiredSecretManagerConfig` in `mockgcp/mockcontainer/cluster.go`.
  3. Enabled re-reconciliation for `containercluster-secretmanagerconfig` in `tests/e2e/ratcheting.go`.

### [2026-12-19] ContainerNodePool nodeConfig.flexStart & kubeletConfig.insecureKubeletReadonlyPortEnabled
- **Context**: Adding `nodeConfig.flexStart` and `nodeConfig.kubeletConfig.insecureKubeletReadonlyPortEnabled` to `ContainerNodePool` under dual-controller setup (`DefaultController: Terraform`, `SupportedControllers: [Direct, Terraform]`).
- **Learnings**:
  1. In `pkg/controller/direct/`, `direct.LazyPtr` converts zero values (e.g., `false` for bool, `0` for int) to `nil`. When mapping protobuf oneof/optional pointer fields like `in.InsecureKubeletReadonlyPortEnabled *bool` or `in.FlexStart *bool`, `direct.PtrTo(*in.Field)` must be used instead of `direct.LazyPtr` to prevent losing explicit `false` values during round-trip fuzzer and reconciliation.
  2. In TPG Beta `node_config.go`, `insecure_kubelet_readonly_port_enabled` is mapped as `schema.TypeBool` with `ForceSendFields` to ensure explicit `false` is sent in update requests (`UpdateNodePoolRequest.KubeletConfig`).
  3. When updating shared sub-structs such as `KubeletConfig`, running `tests-e2e-fixtures-suite container` catches mock log changes on related cluster fixtures (e.g. `containercluster-kubeletconfigupdateignored`) which populate the newly mapped field.
