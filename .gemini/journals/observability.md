### [2026-11-11] ObservabilityTraceScope Prepopulation and Proto Setup
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ObservabilityTraceScope` under `apis/observability/v1alpha1`.
- **Problem**: The pinned googleapis commit in `apis/git.versions` (`1765b559c42386788ff0c6412491277b4791107a`) predated `google.cloud.observability.v1` which was added in upstream googleapis commit `9f84face29bd2b2333f1927a24512b9ff2d195bc`.
- **Solution**:
  1. Configured `apis/observability/generate.sh` to pin `PROTO_SHA="9f84face29bd2b2333f1927a24512b9ff2d195bc"` (which contains `google.cloud.observability.v1`) and pass `--proto-source-path` to `generate-types`, `generate-identity`, and `generate-mapper` with `--prepopulate-resource`.
  2. Added `ObservabilityTraceScope` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  3. Regenerated channels via `./dev/tasks/generate-channels` and updated operator test goldens.
  4. Isolated generated proto bindings into `pkg/controller/direct/observability/pb` with an exception in `mappergenerator.go` (following the precedent of `connectors` and `cloudnumberregistry`) to avoid pulling in external `cloud.google.com/go/observability` dependencies that conflict with KCC's pinned `genproto`.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
- **Impact**: Enables clean mechanical scaffolding of `ObservabilityTraceScope` and unblocks Step 1b (judgement queue triage) and Phase 2 (controller implementation).

### [2026-11-12] ObservabilityTraceScope Judgement Queue Triage and Types Finalization
- **Context**: Triaged `apis/observability/judgement_queue.yaml` and finalized KRM types and identity for `ObservabilityTraceScope`.
- **Decisions**:
  1. Replaced separate `ProjectRef` and `Location` in `ObservabilityTraceScopeSpec` with inlined `*parent.ProjectAndLocationRef` (Case A: regional project-parented resource with pattern `projects/{project}/locations/{location}/traceScopes/{traceScope}`).
  2. Converted `resourceNames []string` to `resourceNameRefs []refsv1beta1.ProjectRef` with `json:"resourceNameRefs,omitempty"`, reflecting the proto's `resource_reference` to `projects/*`.
  3. Regenerated CRD and mappers via `./apis/observability/generate.sh`, verifying that mapper generator correctly pairs `ResourceNameRefs` with proto `resource_names`.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for `observabilitytracescopes` and verified all apichecks pass cleanly.

### [2026-11-16] ObservabilityTraceScope Direct Controller and E2E Fixtures
- **Context**: Generated direct controller, round-trip fuzzer, and recorded minimal/maximal E2E fixtures against real GCP for `ObservabilityTraceScope`.
- **Learnings & Decisions**:
  1. Added `cloud.google.com/go/observability` client library dependency and synchronized `go.mod` and `mockgcp/go.mod`.
  2. Generated controller and fuzzer via `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
  3. Registered model in `pkg/controller/resourceconfig/static_config.go` and verified 200-seed round-trip fuzzer passed cleanly.
  4. Created minimal and maximal E2E fixtures with `location: global`, `resourceNameRefs`, and mutable `description`.
  5. Recorded golden HTTP logs against real GCP (`cnrm-barni-4`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both minimal and maximal fixtures passed all 7/7 lifecycle validation checks.
  6. Removed `ObservabilityTraceScope` from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` as all spec fields are now covered by test fixtures.

### [2026-11-19] ObservabilityLink Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ObservabilityLink` under `apis/observability/v1alpha1`.
- **Decisions**:
  1. Configured `apis/observability/generate.sh` with `generate-types` and `generate-identity` for `ObservabilityLink:Link` using `--prepopulate-resource`.
  2. Generated `observabilitylink_types.go`, `observabilitylink_identity.generated.go`, `observabilitylink_reference.generated.go`, `observabilitylink_identity_generated_test.go`, CRD, and updated `mapper.generated.go`.
  3. Added `ObservabilityLink` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
  5. Kept all findings in `apis/observability/judgement_queue.yaml` with `status: open` for Step 1b triage.

### [2026-11-19] ObservabilityLink Judgement Queue Triage and Types Finalization
- **Context**: Triaged `apis/observability/judgement_queue.yaml` and finalized KRM types, identity, and reference for `ObservabilityLink`.
- **Learnings & Decisions**:
  1. The parent pattern for `ObservabilityLink` is `projects/{project}/locations/{location}/buckets/{bucket}/datasets/{dataset}` (`observability.googleapis.com/Dataset`). In GCP Observability API, datasets are read-only / system-provided collections within buckets (such as `Spans` in `_Trace`) with no `CreateDataset` RPC.
  2. Implemented external-only `ObservabilityDatasetRef` and `ObservabilityDatasetIdentity` in `apis/observability/v1alpha1/observabilitydataset_reference.go` and `apis/observability/v1alpha1/observabilitydataset_identity.go` per `references/PARENT_AND_IDENTITY.md` (Case B).
  3. Replaced `spec.projectRef` and `spec.location` on `ObservabilityLinkSpec` with a single required immutable `spec.parentRef` (`*ObservabilityDatasetRef`).
  4. Updated the resource docs URL to `https://docs.cloud.google.com/stackdriver/docs/reference/observability/api/rest/v1/projects.locations.buckets.datasets.links` and removed `+kcc:guess=source-link`.
  5. Regenerated identity, deepcopy, CRD, and mappers via `./apis/observability/generate.sh`. The generated identity automatically uses `spec.parentRef.Normalize()` and parses parent external URI to construct `ObservabilityLinkIdentity`.
  6. Added comprehensive unit tests in `observabilitylink_identity_test.go` and conformance tests in `observabilitydataset_identity_test.go`.
  7. Re-recorded `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `tests/apichecks/testdata/exceptions/naming_violations.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...` and verified all presubmit tests pass.

### [2026-11-19] ObservabilityLink Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Generated direct controller, round-trip fuzzer, and recorded minimal/maximal E2E fixtures against real GCP for `ObservabilityLink`.
- **Learnings & Decisions**:
  1. Generated controller `pkg/controller/direct/observability/observabilitylink_controller.go` and fuzzer `pkg/controller/direct/observability/observabilitylink_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
  2. Registered model in `pkg/controller/resourceconfig/static_config.go` and verified focused round-trip fuzzer passed cleanly (`TestFocusedMappers/ObservabilityLink`).
  3. Identified GCP naming restriction: Link IDs in GCP Observability API cannot contain hyphens (`Link id contains illegal '-' character`), but allow underscores and alphanumeric characters. Used `resourceID: link_min_${uniqueId}` and `link_max_${uniqueId}` in the test fixtures.
  4. Created minimal fixture with immutable `parentRef` pointing to `projects/${projectId}/locations/us-central1/buckets/_Trace/datasets/Spans` and `resourceID`.
  5. Created maximal fixture with all fields (`parentRef`, `resourceID`, `displayName`, and `description`), and `update.yaml` mutating `displayName` and `description`.
  6. Recorded golden HTTP logs against real GCP (`cnrm-barni-4`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both minimal and maximal fixtures passed all 7/7 lifecycle validation checks.
  7. Removed `ObservabilityLink` from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` as all spec fields are now covered by test fixtures.

### [2026-12-10] ObservabilitySetting Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ObservabilitySetting` under `apis/observability/v1alpha1`.
- **Decisions**:
  1. Configured `apis/observability/generate.sh` with `generate-types` and `generate-identity` for `ObservabilitySetting:Settings` using `--prepopulate-resource`. The singular kind name `ObservabilitySetting` conforms to KCC conventions and prevents kind name violation errors.
  2. Generated `observabilitysetting_types.go`, `observabilitysetting_identity.generated.go`, `observabilitysetting_reference.generated.go`, `observabilitysetting_identity_generated_test.go`, CRD, and updated `mapper.generated.go` and `types.generated.go`.
  3. Added `ObservabilitySetting` in strict alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
  5. Kept all findings in `apis/observability/judgement_queue.yaml` with `status: open` for Step 1b triage.

### [2026-12-10] ObservabilityScope Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ObservabilityScope` under `apis/observability/v1alpha1`.
- **Decisions**:
  1. Added `generate-types` and `generate-identity` for `ObservabilityScope:Scope` with `--prepopulate-resource` in `apis/observability/generate.sh`.
  2. Generated `observabilityscope_types.go`, `observabilityscope_identity.generated.go`, `observabilityscope_reference.generated.go`, `observabilityscope_identity_generated_test.go`, CRD, and updated `mapper.generated.go`.
  3. Added `ObservabilityScope` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
  5. Kept all findings in `apis/observability/judgement_queue.yaml` with `status: open` for Step 1b triage.

### [2026-12-10] ObservabilityBucket Prepopulation
- **Context**: Prepopulating direct KRM types, identity, reference, and judgement queue for `ObservabilityBucket` under `apis/observability/v1alpha1`.
- **Decisions**:
  1. Configured `apis/observability/generate.sh` with `generate-types` and `generate-identity` for `ObservabilityBucket:Bucket` using `--prepopulate-resource`.
  2. Generated `observabilitybucket_types.go`, `observabilitybucket_identity.generated.go`, `observabilitybucket_reference.generated.go`, `observabilitybucket_identity_generated_test.go`, CRD, and updated `mapper.generated.go`.
  3. Added `ObservabilityBucket` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` in strict alphabetical order.
  4. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...`.
  5. Kept all findings in `apis/observability/judgement_queue.yaml` with `status: open` for Step 1b triage.

### [2026-12-10] ObservabilitySetting Judgement Queue Triage and Types Finalization
- **Context**: Triaged `apis/observability/judgement_queue.yaml` and finalized direct KRM types and identity for `ObservabilitySetting`.
- **Learnings & Decisions**:
  1. Multi-parent support: The proto message `google.cloud.observability.v1.Settings` declares three resource name patterns (`projects/{project}/locations/{location}/settings`, `folders/{folder}/locations/{location}/settings`, `organizations/{organization}/locations/{location}/settings`). Modeled optional `ProjectRef`, `FolderRef`, and `OrganizationRef` on `ObservabilitySettingSpec` with CEL validation `(has(self.projectRef) ? 1 : 0) + (has(self.folderRef) ? 1 : 0) + (has(self.organizationRef) ? 1 : 0) <= 1`.
  2. Retained `Location *string` on `ObservabilitySettingSpec` for location segment resolution across all three parent scopes.
  3. Removed inapplicable `ResourceID *string` since `Settings` is a singleton resource with fixed path `/settings`.
  4. Converted `KMSKeyName *string` to `KMSKeyRef *kmsv1beta1.KMSCryptoKeyRef` with `json:"kmsKeyRef,omitempty"`.
  5. Removed unverified resource docs link since no public REST documentation page exists for Observability settings.
  6. Re-ran `./apis/observability/generate.sh` to generate multi-parent identity supporting project, folder, and organization scopes, updated CRD, and updated mappers.
  7. Added comprehensive unit tests in `apis/observability/v1alpha1/observabilitysetting_identity_test.go` covering project, folder, organization parents, namespace default fallback, drift checking, and format/parent string helpers.
  8. Resolved all open entries in `apis/observability/judgement_queue.yaml`.

### [2026-12-10] ObservabilityScope Judgement Queue Triage and Types Finalization
- **Context**: Triaged `apis/observability/judgement_queue.yaml` and finalized direct KRM types and identity for `ObservabilityScope`.
- **Learnings & Decisions**:
  1. Removed an accidental duplicate `generate-types` invocation in `apis/observability/generate.sh`.
  2. Replaced separate `ProjectRef` and `Location` in `ObservabilityScopeSpec` with inlined `*parent.ProjectAndLocationRef` (Case A: regional project-parented resource with pattern `projects/{project}/locations/{location}/scopes/{scope}`).
  3. Replaced `logScope *string` with `LogScopeRef *loggingv1alpha1.LoggingLogScopeRef` (`json:"logScopeRef,omitempty"`) and `traceScope *string` with `TraceScopeRef *ObservabilityTraceScopeRef` (`json:"traceScopeRef,omitempty"`), both required and annotated with their respective proto fields.
  4. Corrected resource documentation URL to `https://docs.cloud.google.com/stackdriver/docs/reference/observability/api/rest/v1/projects.locations.scopes` and removed `+kcc:guess=source-link`.
  5. Regenerated deepcopy, CRD, and mapper code via `./apis/observability/generate.sh`, verifying that mapper generator correctly maps `LogScopeRef` and `TraceScopeRef` to proto `log_scope` and `trace_scope`.
  6. Added comprehensive unit tests in `observabilityscope_identity_test.go` covering `GetIdentity()`.
  7. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...` and verified all apichecks pass cleanly.

### [2026-12-10] ObservabilitySetting Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Generated direct controller, round-trip fuzzer, and recorded minimal/maximal E2E fixtures against real GCP for `ObservabilitySetting`.
- **Learnings & Decisions**:
  1. Generated controller `pkg/controller/direct/observability/observabilitysetting_controller.go` and fuzzer `pkg/controller/direct/observability/observabilitysetting_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
  2. Implemented handwritten mapper functions `ObservabilitySettingSpec_FromProto` and `ObservabilitySettingSpec_ToProto` in `observabilitysetting_mapper.go` to support bidirectional translation of `KMSKeyRef` (`kmsv1beta1.KMSCryptoKeyRef`), and marked `.kms_key_name` as a spec field in the fuzzer.
  3. Registered `ObservabilitySetting` in `pkg/controller/resourceconfig/static_config.go` and verified 200-seed round-trip fuzzer passed cleanly (`TestFocusedMappers/ObservabilitySetting`).
  4. Singleton & non-deletable lifecycle: `ObservabilitySetting` represents settings per container (project/folder/org) and location. There is no `DeleteSettings` RPC in GCP; deletion is not supported. Registered `ObservabilitySetting` in `pkg/test/httplogreport/fixture/loader.go` under `IsNonDeletable()`.
  5. Real GCP API nuances:
     - `defaultStorageLocation` can only be set or updated for the `global` location.
     - `kmsKeyName` cannot be updated for the `global` location.
     - Clearing `defaultStorageLocation` requires an ancestor setting to be configured.
  6. Created minimal fixture with `projectRef` and `location: global`.
  7. Created maximal fixture with `projectRef`, `location: global`, and mutable `defaultStorageLocation` updating from `us-east1` to `us-central1`.
  8. Recorded authentic golden logs (`_http.log`, `_http_report.md`, golden objects, and CAIS identities) against real GCP project `cnrm-barni-4`, passing all 7/7 HTTP log validation checks and re-reconciliation tests.
  9. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...` clearing covered fields.

### [2026-12-10] ObservabilityBucket Judgement Queue Triage and Types Finalization
- **Context**: Triaged `apis/observability/judgement_queue.yaml` and finalized KRM types and identity for `ObservabilityBucket`.
- **Decisions**:
  1. Replaced separate `ProjectRef` and `Location` in `ObservabilityBucketSpec` with inlined `*parent.ProjectAndLocationRef` (Case A: regional project-parented resource with pattern `projects/{project}/locations/{location}/buckets/{bucket}`).
  2. Moved `type CmekSettings struct` from `types.generated.go` into `observabilitybucket_types.go`, converting `kmsKey` string to `kmsKeyRef` (*kmsv1beta1.KMSCryptoKeyRef) to reference Cloud KMS crypto keys.
  3. Corrected resource-docs URL to `https://docs.cloud.google.com/stackdriver/docs/reference/observability/api/rest/v1/projects.locations.buckets` and removed `+kcc:guess=source-link`.
  4. Regenerated CRD and mappers via `./apis/observability/generate.sh`, verifying that mapper generator correctly pairs `KMSKeyRef` with proto `kms_key`.
  5. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` for `observabilitybuckets` and verified all apichecks pass cleanly.

### [2026-12-10] ObservabilityScope Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Generated direct controller, round-trip fuzzer, custom mappers, and recorded minimal/maximal E2E fixtures against real GCP for `ObservabilityScope`.
- **Learnings & Decisions**:
  1. Singleton / Update-only lifecycle: In GCP Observability API, `Scope` has no `CreateScope` or `DeleteScope` RPCs; each project has a pre-existing singleton scope named `_Default` (`projects/{project}/locations/global/scopes/_Default`). The generated controller manages this via `GetScope` (Find) and `UpdateScope` (Create/Update), removing finalizers on delete without deleting the underlying GCP resource.
  2. ID and naming restriction: GCP requires the scope ID to be `_Default`. Because Kubernetes resource `metadata.name` cannot contain underscores or uppercase letters, `spec.resourceID: "_Default"` is required in KCC manifests.
  3. `updateMask` requirement: The GCP `UpdateScope` API ignores changes to `log_scope` and `trace_scope` unless `updateMask` is explicitly specified. Updated `Create` in the controller to supply `updateMask` (`log_scope`, `trace_scope`) alongside `Update` where `CompareGreenfieldSpec` generates `updateMask`.
  4. Scope prefix normalization: GCP returns and requires `logging.googleapis.com/` prefix on `log_scope`, while KCC's `LoggingLogScopeRef` external format is `projects/{project}/locations/{location}/logScopes/{logScope}` without domain prefix. Implemented custom mappers in `observabilityscope_mapper.go` that trim `logging.googleapis.com/` on `FromProto` and prefix it on `ToProto`, and added a fuzzer `FilterSpec` to ensure round-trip equality.
  5. Recorded golden HTTP logs against real GCP (`cnrm-barni-4`) using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp` for both `observabilityscope-minimal` and `observabilityscope-maximal`. Both fixtures passed all 7/7 lifecycle validation checks and recorded genuine audit probes.
  6. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...` as all spec fields are now covered by test fixtures.

### [2026-12-11] ObservabilityScope MockGCP Implementation and Alignment
- **Context**: Implemented Phase 3 (MockGCP and Alignment) for `ObservabilityScope`.
- **Learnings & Decisions**:
  1. Implemented `GetScope` and `UpdateScope` in `mockgcp/mockobservability/scope.go`. Handled default initialization of singleton `projects/{project}/locations/{location}/scopes/_Default` pointing to `logging.googleapis.com/projects/{project}/locations/{location}/logScopes/_Default` and `projects/{project}/locations/{location}/traceScopes/_Default`.
  2. Registered `ObservabilityScope` in `config/tests/samples/create/harness.go` under supported mock GCP kinds.
  3. Verified `observabilityscope-minimal` and `observabilityscope-maximal` test fixtures pass cleanly with `hack/compare-mock`.
  4. Handled sequential test residual in `golden_alignment_test.go`: when tests run sequentially in a shared GCP project during `record-gcp`, initial `GET scopes/_Default` returns previous test references (`logscope-min-*`); normalized this initial call to match baseline `_Default` values.
  5. Verified `TestGoldenLogAlignment` and all e2e fixtures presubmits pass with zero errors.

### [2026-12-11] ObservabilityBucket Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Generated direct controller, round-trip fuzzer, and recorded minimal E2E fixtures against real GCP for `ObservabilityBucket`.
- **Learnings & Decisions**:
  1. Generated controller `pkg/controller/direct/observability/observabilitybucket_controller.go` and fuzzer `pkg/controller/direct/observability/observabilitybucket_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
  2. Registered model in `pkg/controller/resourceconfig/static_config.go` and verified focused round-trip fuzzer passed cleanly (`TestFocusedMappers/ObservabilityBucket`).
  3. Pre-existing singleton & non-deletable lifecycle: In GCP Observability API, `Bucket` does not support custom creation in project/locations without specific allowlisting, and only bucket `_Trace` exists per project (regional, e.g. `locations/us-central1/buckets/_Trace`). Creating an arbitrary bucket ID fails with `Only buckets with the '_Trace' id may be created in this project`, and there is no `DeleteBucket` RPC in GCP (`observability.googleapis.com`). Added `ObservabilityBucket` to `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.
  4. Created minimal E2E fixture targeting regional bucket `_Trace` with `location: us-central1` and `resourceID: _Trace`, updating `description`.
  5. Recorded authentic golden logs (`_http.log`, `_http_report.md`, `_generated_object_observabilitybucket-minimal.golden.yaml`, and `_audit_probe.log`) against real GCP project `cnrm-barni-4` using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Passed all 7/7 HTTP lifecycle checks and re-reconciliation tests.
  6. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` clearing tested fields.




