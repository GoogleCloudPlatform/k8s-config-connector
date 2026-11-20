# ComputeInstance issue 293: networkIpRef and sourceImageRef re-reconciliation

Tracking issue: [#293](https://github.com/GoogleCloudPlatform/k8s-config-connector/issues/293)

## Summary

Issue 293 reports ComputeInstances that fail or keep re-applying after creation when the spec uses an address reference or an image family.

* `spec.networkInterface[].networkIpRef.external` set to an address selfLink (`https://www.googleapis.com/compute/v1/projects/P/regions/R/addresses/A`) or path (`projects/P/regions/R/addresses/A`). The instance stays in `UpdateFailed` with `cannot make changes to immutable field(s)`, naming `networkInterface.0.NetworkIp`, or its `network_ip` diff is re-applied on every reconcile.
* `spec.bootDisk.initializeParams.sourceImageRef.external` set to an image family (`cos-cloud/cos-81-lts`) reports an immutable `bootDisk.0.InitializeParams.0.Image` error. This is already fixed on master (see below).

**Root cause (network IP).** GCE accepts an address reference as `networkInterfaces[].networkIP` on insert and assigns the address's IP. The issue thread indicates that the instance then reports the IP, not the reference: the reporter's VM got the reserved IP, a maintainer reproduced the `networkInterface.0.NetworkIp` error with an address selfLink, and a literal IP avoided it. No real-GCP recording of the instance was captured in this work. On every later reconcile, the Terraform provider compares the configured reference with the live IP. The outcome depends on how the network is written:

* If the network string matches the live value (the real GCP state shape, where the network is a full URL), `forceNewIfNetworkIPNotUpdatable` sets ForceNew on `network_ip`. KCC reports this as the immutable-field error above.
* If the raw network strings differ (the mock returns `networkInterfaces[].network` as a relative path), there is no ForceNew, and the `network_ip` diff persists on every reconcile.

**Restart-loop sources (two confirmed).** Two more fields had no suppression, so each produced a perpetual, non-ForceNew diff that the provider applied on every reconcile. Both are reproduced by named tests and both are now fixed:

* `machine_type`: Create accepts a bare name, a path (`zones/Z/machineTypes/N`, `machineTypes/N`, `projects/P/zones/Z/machineTypes/N`), or a full URL, but Read always stores the bare name. A spec written as a path or URL never matched the state. Applying a machine type change stops the instance, changes the machine type and starts it again. Reproduced by `machineType partial path` and `machineType full URL` in `TestComputeInstanceIssue293`.
* `network_interface.N.access_config.M.nat_ip`: Read stores the raw IP. `natIpRef.external` written as an address selfLink or path never matched it, so every reconcile deleted and re-added the access config on a running VM (the external IP drops briefly each reconcile). Reproduced by `natIpRef.external address selfLink` in `TestComputeInstanceIssue293`.

The end-to-end reproduction is the `computeinstance-293-natip-machinetype` mock fixture. Without the fix, the Terraform controller repeats delete access config, add access config, stop, set machine type and start after create, after update and on the re-reconcile check. With the fix, none of those calls occur. This is shown in mock-recorded Terraform logs only. It has not been run against real GCE.

Whether either source was the trigger in the reporter's cluster is not confirmed. The issue thread shows a restart loop after the reporter changed `networkIp` to the literal `172.22.0.2`, with activity-log entries for `Set machine type`, `Stop VM`, `Add access config`, `Delete access config` and `Start VM`. The reporter did not post a ComputeInstance manifest. The machine types in the thread are bare names in GKE `gcloud container clusters describe` output, not ComputeInstance spec values, and no `accessConfig` or `natIp` line was posted. The reporter's own loop is therefore not proven fixed. If it persists, open a new issue with the ComputeInstance YAML and the resource's events.

For a spec that also used an address reference in `networkIpRef.external`, the immutable-field error from `forceNewIfNetworkIPNotUpdatable` stopped the reconcile before these diffs were applied, so they stayed hidden until that error was removed. A literal `networkIp` never produced that error and does not hide them.

**Image family.** The image diff is already suppressed by `DiskImageDiffSuppress` (`third_party/github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute/resource_compute_disk.go`), which the instance boot disk also uses. The mock can now exercise this case, and the regression tests below guard it. No code change is needed for it.

## Acceptance criteria

| AC | Statement | PR coverage |
| --- | --- | --- |
| AC1 | `networkIpRef.external` as an address selfLink or `projects/P/regions/R/addresses/A` path reconciles with no immutable-field error and no perpetual diff. | Mock stores the resolved IP: [#16171](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16171). Tests: [#16226](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16226). Fix: [#16232](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16232). |
| AC2 | `sourceImageRef` as an image family (`cos-cloud/cos-81-lts`) causes no immutable `bootDisk.0.InitializeParams.0.Image` error. | Already fixed on master by `DiskImageDiffSuppress`. Mock support: [#16171](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16171). Tests: [#16226](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16226). |
| AC3 | No VM restart loop with a hard-coded `networkIp`. | Two confirmed loop sources fixed (`machine_type` as a path or URL, `nat_ip` as an address reference); reporter's exact trigger unconfirmed. Fix and tests in [#16232](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16232). Partial guard: the `computeinstance-293-networkip-ip` fixture and the no-diff re-reconcile check ([#16226](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16226)). |
| AC4 | GKE add-on version lag. | Out of scope. The GKE master upgrade resolved it in the issue thread. |
| AC5 | Documentation of the GKE to Config Connector version mapping. | Out of scope; no in-repo home. External page: [install, upgrade and uninstall](https://docs.cloud.google.com/config-connector/docs/how-to/install-upgrade-uninstall) |

## Tests

### Unit tests

`TestComputeInstanceIssue293` in [`pkg/controller/tf/computeinstance_issue293_test.go`](../../../pkg/controller/tf/computeinstance_issue293_test.go) runs the KRM-to-Terraform conversion and the Terraform diff that the controller runs, against live state shaped like real GCP. Each case has two subtests: `unchanged spec` (expects no immutable change and no diff) and `label update` (expects only `labels.env: a -> b`). The control rows instead expect the change to be an immutable change on a specific field.

"Before fix" means the provider as of the parent of the fix commit, so the provider fix in [#16232](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16232) is absent. "After fix" means the provider with that fix.

| Test | What it asserts | Before fix | After fix ([#16232](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16232)) |
| --- | --- | --- | --- |
| `networkIpRef by name` | ComputeAddress name reference, live IP. No immutable change, no diff, label-only update. | PASS | PASS |
| `networkIpRef.external IP` | Literal IP in `networkIpRef.external`. Same assertions. | PASS | PASS |
| `networkIpRef.external address selfLink` | Address selfLink that resolves to the live IP. Same assertions. | FAIL: immutable `networkInterface.0.NetworkIp` error | PASS |
| `networkIpRef.external address path` | Address path that resolves to the live IP. Same assertions. | FAIL: immutable `networkInterface.0.NetworkIp` error | PASS |
| `networkIpRef.external address selfLink, networkRef.external path` | Address selfLink with the network written as a relative path (the mock shape). Same assertions. | FAIL: perpetual `network_interface.0.network_ip` diff | PASS |
| `control: networkIpRef.external different address selfLink` | Address selfLink that resolves to a different IP than the live one. Must require replacement, with `networkInterface.0.NetworkIp` as the immutable field. | PASS | PASS |
| `sourceImageRef COS family shorthand` | `cos-cloud/cos-81-lts` against the live COS image. Same assertions. | PASS | PASS |
| `sourceImageRef COS family path` | `projects/cos-cloud/global/images/family/cos-81-lts` against the live COS image. Same assertions. | PASS | PASS |
| `control: sourceImageRef different COS family` | Spec changes to `cos-cloud/cos-85-lts`. Must require replacement, with `bootDisk.0.InitializeParams.0.Image` as the immutable field. | PASS | PASS |
| `machineType partial path` | `machineType` as `zones/us-central1-a/machineTypes/n1-standard-1` against the live bare name. Same assertions. | FAIL: perpetual `machine_type: n1-standard-1 -> zones/us-central1-a/machineTypes/n1-standard-1` diff | PASS |
| `machineType full URL` | `machineType` as the full URL of the same machine type. Same assertions. | FAIL: perpetual `machine_type: n1-standard-1 -> https://www.googleapis.com/...` diff | PASS |
| `natIpRef.external address selfLink` | `accessConfig[].natIpRef.external` as an address selfLink that resolves to the live access config IP. Same assertions. | FAIL: perpetual `network_interface.0.access_config.0.nat_ip: 10.128.0.42 -> https://www.googleapis.com/...` diff | PASS |
| `natIpRef.external address path` | `accessConfig[].natIpRef.external` as an address path (`projects/P/regions/R/addresses/A`) that resolves to the live access config IP. Same assertions. | FAIL: perpetual `network_interface.0.access_config.0.nat_ip: 10.128.0.42 -> projects/test-project/regions/us-central1/addresses/addr` diff | PASS |
| `reporter shape: URL machineType, selfLink natIpRef, hard-coded networkIp` | Full URL `machineType`, `accessConfig[].natIpRef.external` as an address selfLink, and the internal IP as a literal `networkIpRef.external`. Models the issue reporter's activity log (inferred spellings). Same assertions. | FAIL: perpetual `machine_type: n1-standard-1 -> https://www.googleapis.com/...` and `network_interface.0.access_config.0.nat_ip: 10.128.0.42 -> https://www.googleapis.com/...` diffs | PASS |

Go's `-run` pattern replaces spaces in subtest names with underscores, for example `TestComputeInstanceIssue293/networkIpRef.external_address_path`.

### Provider unit tests

The address and machine type fixes also have table tests in the provider's compute package. CI runs them as part of the non-acceptance unit tests in `dev/ci/presubmits/unit-tests`.

* `TestComputeInstance_machineTypeDiffSuppress` covers `computeInstanceMachineTypeDiffSuppress`: the bare name, a partial path, a `projects/.../zones/...` path, a `machineTypes/N` and `global/machineTypes/N` form, a full URL, a custom machine type as a path, a different name (not suppressed), a zone-less `machineTypes/N` form with a different name (not suppressed), a path with no `machineTypes` segment such as `foo/n1-standard-1` (not suppressed), a name that is a prefix of the live name (not suppressed) and an empty old value (not suppressed).
* `TestComputeInstance_natIPAddressRefCustomizedDiff` covers `clearNatIPAddressRefsFunc`: a matching reference (cleared), a reference to a different IP (kept), a lookup error (kept), a literal IP change (no lookup), create (no lookup) and an access config count change (skipped).
* `TestComputeInstance_networkIPAddressRefCustomizedDiff` covers the network_ip path. Its lookup error case asserts the fallback to ForceNew instead of a hard error.

```bash
GOWORK=off go test -count=1 -v -skip '^TestAcc' github.com/hashicorp/terraform-provider-google-beta/google-beta/services/compute
```

### E2E fixtures

The fixtures are in [`pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computeinstance/`](../../../pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computeinstance/). Their goldens describe the fixed behaviour.

| Fixture | What it asserts | Before fix | After fix ([#16232](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16232)) |
| --- | --- | --- | --- |
| `computeinstance-293-networkip-ip` | Create with a literal `networkIpRef.external`, then a label update. Re-reconciliation makes no changes. | PASS | PASS |
| `computeinstance-293-cos-family` | Create with `cos-cloud/cos-121-lts`, then the `projects/cos-cloud/global/images/family/cos-121-lts` path. No immutable error. | PASS | PASS |
| `computeinstance-293-networkip-addresspath` | `networkIpRef.external` as an address path, then a label update. | FAIL: terminal `UpdateFailed` immutable-field error | PASS |
| `computeinstance-293-networkip-addressselflink` | `networkIpRef.external` as an address selfLink, with the no-diff re-reconcile check. | FAIL: `re-reconciliation found changes to apply` on `network_interface.0.network_ip` | PASS |
| `computeinstance-293-natip-machinetype` | Full URL `machineType`, `accessConfig[].natIpRef` as an address URL, and a literal `networkIpRef.external`, then a label update. Re-reconciliation makes no changes. | FAIL: `re-reconciliation found changes to apply` on `machine_type` and `network_interface.0.access_config.0.nat_ip`; the Terraform controller repeats delete access config, add access config, stop, set machine type and start | PASS: no delete access config, add access config, stop, set machine type or start calls |

The three failing fixtures show different symptoms. `computeinstance-293-networkip-addresspath` and `computeinstance-293-networkip-addressselflink` share one cause, the address reference in `networkIpRef.external`. They look different because the mock stores the network differently from real GCP. `computeinstance-293-natip-machinetype` has a separate cause: the `machine_type` and `nat_ip` diffs. See [the e2e test pattern notes](../../patterns/e2e_test.md#re-reconciliation-checks) for the checks that produce these failures.

## How to run

```bash
go test ./pkg/controller/tf/ -run TestComputeInstanceIssue293 -count=1
```

All five fixtures against the mock. The mock e2e commands need the platform setup described below.

```bash
hack/compare-mock 'fixtures/computeinstance-293'
```

A single fixture with envtest (see [docs/patterns/e2e_test.md](../../patterns/e2e_test.md#running-a-single-fixture-with-go-test-and-envtest)):

```bash
source dev/tasks/setup-envtest
E2E_KUBE_TARGET=envtest RUN_E2E=1 E2E_GCP_TARGET=mock go test -test.count=1 -timeout 3600s -v ./tests/e2e -run 'TestAllInSeries/fixtures/computeinstance-293-networkip-addressselflink$'
```

The whole compute fixture suite, as CI runs it:

```bash
dev/ci/presubmits/tests-e2e-fixtures-suite compute
```

Harness unit tests for the re-reconciliation check:

```bash
go test ./tests/e2e -run 'TestReconcileEndNotEvaluatedReason|TestDiffRecorderWaitForReconcileAfter'
```

CI's unit-tests job excludes `./tests/e2e` (see `dev/ci/presubmits/unit-tests`), so run these locally when you change the harness.

**Platform setup for the mock.** The mock listens on `127.0.0.2` (`mockgcp/mock_http_roundtrip.go`). Linux routes all of `127.0.0.0/8` to the loopback interface. macOS assigns only `127.0.0.1` to `lo0` by default, so the mock may fail to listen on macOS. Either add the address with `sudo ifconfig lo0 alias 127.0.0.2 up`, or run the mock e2e commands in a Linux container.

## Out of scope

* AC4: the GKE add-on version lag was resolved by the GKE master upgrade.
* AC5: the GKE to Config Connector version mapping has no in-repo home. See the external page in the AC table.
* Unrelated harness bug found along the way: `CompareGoldenFile` does not catch a stale `_http_mock.diff`. It is tracked in [#16225](https://github.com/GoogleCloudPlatform/k8s-config-connector/issues/16225).

## Status

The fix landed in [#16232](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/16232). The Terraform provider's `forceNewIfNetworkIPNotUpdatable` now handles regional address references as follows:

* **Lookup:** for an existing instance whose live `network_ip` is an IP, and whose network, subnetwork, and subnetwork project are unchanged, a regional address reference in `networkIpRef.external` is resolved with `addresses.get`. If it resolves to the live IP, the `network_ip` diff is cleared. Literal IPs, creation, and network changes do not trigger a lookup. Global address references are not resolved. The lookup costs one `addresses.get` per address reference per reconcile while the spec holds the reference and the stored value is an IP. In the mock-recorded Terraform logs this was observed once in the reconcile after create and once in the update reconcile. The direct controller makes no such call.
* **A to B:** an address that resolves to an IP other than the live one is still an immutable change.
* **Machine type:** `machine_type` has a DiffSuppressFunc, so a path (zone-qualified or zone-less) or full URL of the current machine type is not a diff. A different machine type name is still a change, and create is never suppressed.
* **NAT IP:** `access_config.N.nat_ip` resolves a regional address reference the same way as `network_ip`, and the diff is cleared when it resolves to the live IP. A literal IP change, creation, and an access config count change do not trigger a lookup.
* **Errors:** if the lookup fails, the lookup does not block the reconcile. The provider logs a `[WARN]` that names the field and the error, and keeps the diff as it was before address resolution. For `network_ip` that is the immutable-field error or, when the network is spelled differently, the perpetual diff. For `nat_ip` the diff is kept. A missing `compute.addresses.get` permission or a deleted address therefore behaves as it did before the lookup existed. If the lookup keeps failing, a `natIpRef.external` address reference keeps its perpetual diff, so the access config delete and re-add continues until the lookup succeeds or the spec uses the literal IP.

See [Network IP references](../../../scripts/generate-google3-docs/resource-reference/generated/resource-docs/compute/computeinstance.md#network-ip-and-nat-ip-references) in the ComputeInstance reference for the accepted forms and the permission the lookup needs.
