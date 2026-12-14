### [2026-07-24] ContainerD / GKE Registry Access Secrets & Test Setup
- **Context**: Running containerD / GKE private registry access tests against real GCP or mockGCP for `ContainerCluster` and `ContainerNodePool`.
- **Problem**: ContainerD tests require Secret Manager secrets (`kcc-test-ca-cert`, `kcc-test-client-cert`, `kcc-test-client-key`) and IAM `roles/secretmanager.secretAccessor` permissions for the GKE Robot Service Account (`service-${PROJECT_NUM}@container-engine-robot.iam.gserviceaccount.com`).
- **Solution**: Run `E2E_PROJECT_ID=<project_id> dev/tasks/setup-test-containerd-secrets` before executing real GCP tests or generating golden files for `containerdConfig`.
- **Impact**: Prevents 403 Forbidden / Secret NotFound errors during containerD E2E fixture reconciliation.

### [2026-12-14] ContainerCluster autoProvisioningDefaults.diskType TPG Schema & Mock Alignment
- **Context**: Adding `clusterAutoscaling.autoProvisioningDefaults.diskType` to `ContainerCluster`.
- **Problem**: When `autoProvisioningDefaults` is enabled on standard clusters, GKE defaults `diskType: pd-standard`. In older vendored TPG, `disk_type` lacked a `Default:` setting, causing diff detection between live `pd-standard` and desired `""` when omitted in KRM. Additionally, proto validation (`V7`) against `.build/googleapis.pb` failed on `enableK8sTokensViaDns` which is present in GKE v1beta1 REST API and TPG but absent in pinned googleapis proto descriptors.
- **Solution**:
  1. Add `Default: "pd-standard"` to `auto_provisioning_defaults.disk_type` in `resource_container_cluster.go`, aligned with upstream TPG.
  2. Add `google.container.v1beta1.CreateClusterRequest` and related container messages to `discardUnknown` in `pkg/test/httplogreport/validator/protovalidate.go`.
  3. Support `filepath.Base(testName)` in `tests/e2e/ratcheting.go` when checking `containercluster-autoscaling` so re-reconciliation passes whether full path or base name is supplied.
