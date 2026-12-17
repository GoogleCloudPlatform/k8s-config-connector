### [2026-12-11] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for BackupDRRestoreVerificationPlanAssociation
- **Context**: Greenfield Step 2 implementation for `BackupDRRestoreVerificationPlanAssociation` (Issue #17741).
- **Details**:
  1. Generated direct controller (`backupdrrestoreverificationplanassociation_controller.go`) and roundtrip fuzzer (`backupdrrestoreverificationplanassociation_fuzzer.generated.go`) using `controllerbuilder` one-shot commands (`generate-controller` and `generate-fuzzer` with `--prepopulate-resource`).
  2. Registered `BackupDRRestoreVerificationPlanAssociation` in `pkg/controller/resourceconfig/static_config.go` via `dev/tasks/generate_static_config.py`.
  3. Implemented `AdapterForObject`, `AdapterForURL`, `Find`, `Create`, `Update`, `Export`, and `Delete` on `RestoreVerificationPlanAssociationAdapter`.
  4. Handled immutability: BackupDR API does not support `UpdateRestoreVerificationPlanAssociation` RPC. Handled via `common.CompareGreenfieldSpec` to reject modifications to spec fields.
  5. Implemented `Delete` to call `DeleteRestoreVerificationPlanAssociation` and wait for the LRO completion. Handled 404 / already-deleted cases.
  6. Implemented `Export` with `obj.Spec.ParentRef` mapping from `a.id.ParentString()`.
  7. Discovered GCP constraint: `restore_verification_plan_association_id` must be between 1 and 63 characters. Used `rvp-assoc-min-${uniqueId}` and `rvp-assoc-max-${uniqueId}` to ensure resource IDs stay well under 63 characters.
  8. Created minimal (`backupdrrestoreverificationplanassociation-minimal`) and maximal (`backupdrrestoreverificationplanassociation-maximal`) E2E fixtures referencing `BackupDRRestoreVerificationPlan` and `BackupDRRestoreTemplate` dependencies.
  9. Recorded fixtures against real GCP (`cnrm-barni-4`) using `hack/record-gcp`. Verified 7/7 automated validation checks passed in `_http_report.md` for both minimal and maximal fixtures, including Cloud Audit Log probe verification.
  10. Ran `hack/compare-mock` confirming gracefully skipped for MockGCP since MockGCP support is implemented in Step 3.
- **Impact**: Delivers complete direct controller, roundtrip fuzzer, and real GCP verified E2E fixtures for `BackupDRRestoreVerificationPlanAssociation`.

### [2026-12-10] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for BackupDRRestoreVerificationPlanAssociation
- **Context**: Triaging `apis/backupdr/judgement_queue.yaml` and finalizing direct KRM types, identity, and CRDs for `BackupDRRestoreVerificationPlanAssociation` under `backupdr.cnrm.cloud.google.com/v1alpha1` (Issue #17692).
- **Details**:
  1. Modelled parent hierarchy as a single required, immutable `spec.parentRef` (`*BackupDRRestoreVerificationPlanRef`), removing `ProjectRef` and `Location` per `go/kcc-oneparent` Case B child resource rules.
  2. Verified client-specified ID via `restore_verification_plan_association_id` in `CreateRestoreVerificationPlanAssociationRequest`, so `BackupDRRestoreVerificationPlanAssociationIdentity` implements `identity.IdentityV2`.
  3. Replaced `RestoreTemplate *string` with `RestoreTemplateRef *BackupDRRestoreTemplateRef` with `+required` and preserved proto field mapping.
  4. Preserved `Labels map[string]string` on `BackupDRRestoreVerificationPlanAssociationSpec` per greenfield direct conventions.
  5. Implemented `BackupDRRestoreVerificationPlanAssociationSpec_v1alpha1_ToProto` in `pkg/controller/direct/backupdr/backupdrrestoreverificationplanassociation_mapper.go` to handle the `oneof association` mapping for `RestoreTemplateRef`.
  6. Triaged and resolved all 8 findings for `BackupDRRestoreVerificationPlanAssociation` in `apis/backupdr/judgement_queue.yaml`.
  7. Regenerated CRD manifests and deepcopy logic via `./apis/backupdr/generate.sh`, and updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: Finalized direct KRM types, single parentRef identity, and CRDs for `BackupDRRestoreVerificationPlanAssociation`.

### [2026-12-09] Greenfield Step 3: Implement MockGCP and Alignment for BackupDRRestoreTemplate
- **Context**: Greenfield Step 3 MockGCP implementation and alignment for `BackupDRRestoreTemplate` (Issue #17489).
- **Details**:
  1. Implemented CRUD handlers (`GetRestoreTemplate`, `CreateRestoreTemplate`, `UpdateRestoreTemplate`, `DeleteRestoreTemplate`, and `ListRestoreTemplates`) in `mockgcp/mockbackupdr/restoretemplate.go`.
  2. Implemented normalization of `backupSelectionConfig.dataSource` to resolve project IDs to project numbers (matching real GCP behavior observed in recorded golden logs).
  3. Handled `updateMask` paths for mutable fields (`description`, `labels`, `restoreProperties`, hook configs, etc.) and weak etag computation.
  4. Added `BackupDRRestoreTemplate` to supported MockGCP kinds in `config/tests/samples/create/harness.go`.
  5. Generated aligned `_http_mock.log` files for both `backupdrrestoretemplate-minimal` and `backupdrrestoretemplate-maximal` fixtures.
  6. Verified `TestGoldenLogAlignment` passed with 0 errors across all fixtures, and `hack/compare-mock` completed with 0 diff.
  7. Ran fixture presubmit `./dev/ci/presubmits/tests-e2e-fixtures-suite backupdr` (16/16 passed).
- **Impact**: Provides full MockGCP support and verified golden log alignment for `BackupDRRestoreTemplate`.

### [2026-12-09] Greenfield Step 3: Implement MockGCP and Alignment for BackupDRDataSource
- **Context**: Greenfield Step 3 MockGCP implementation and alignment for `BackupDRDataSource` (Issue #17428).
- **Details**:
  1. Implemented `GetDataSource` and `UpdateDataSource` in `mockgcp/mockbackupdr/datasource.go`.
  2. Handled upsert behavior on `UpdateDataSource`: verifies that the parent `BackupVault` exists in storage (returning `NotFound` if missing), and when `allowMissing: true` is provided and the resource does not exist, MockGCP creates the DataSource with initial status fields (`state: ACTIVE`, `backupCount: 0`, `totalStoredBytes: 0`, `etag`, `createTime`, `updateTime`).
  3. Aligned LRO operation response behavior with real GCP: the `DataSource` object returned inside the LRO completion response omits `labels`, while subsequent `GetDataSource` calls return the full object including labels.
  4. Handled update defaulting for oneof `source_resource`: updates defaulting to `dataSourceBackupApplianceApplication: {}` if unset, matching real GCP behavior observed in the maximal fixture.
  5. Added `BackupDRDataSource` to supported MockGCP kinds in `config/tests/samples/create/harness.go`.
  6. Verified MockGCP behavioral alignment across all fixtures: `TestGoldenLogAlignment` passed with 0 errors for both `backupdrdatasource-minimal` and `backupdrdatasource-maximal`, and generated `_http_mock.log` files with zero unintended discrepancies.
  7. Ran parallel fixture presubmit `./dev/ci/presubmits/tests-e2e-fixtures-suite backupdr` (14/14 passed).
- **Impact**: Delivers complete MockGCP service support and verified golden log alignment for `BackupDRDataSource`.

### [2026-12-08] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for BackupDRDataSource
- **Context**: Greenfield Step 2 implementation for `BackupDRDataSource` (Issue #17400).
- **Details**:
  1. Generated direct controller (`backupdrdatasource_controller.go`) and roundtrip fuzzer (`backupdrdatasource_fuzzer.generated.go`) using `controllerbuilder generate-controller` and `generate-fuzzer` with `--prepopulate-resource`.
  2. Registered `BackupDRDataSource` in `pkg/controller/resourceconfig/static_config.go` via `dev/tasks/generate_static_config.py`.
  3. Noted that GCP Backup and DR has no `CreateDataSource` or `DeleteDataSource` RPC: DataSources are created by the service or can be upserted via `UpdateDataSource` with `allow_missing=true` and `updateMask`.
  4. Updated `Create` in `backupdrdatasource_controller.go` to send `UpdateMask` covering specified fields and `AllowMissing: true`.
  5. Implemented `Delete` to remove the finalizer without deleting the GCP resource (`return true, nil`), as DataSource deletion in GCP is lifecycle-tied to the parent BackupVault/backups.
  6. Registered `BackupDRDataSource` as non-deletable in `pkg/test/httplogreport/fixture/loader.go` and verified `loader_test.go`.
  7. Marked untriaged fields in `backupdrdatasource_fuzzer.generated.go`: `.data_source_gcp_resource.alloy_db_cluster_datasource_properties` and `.backup_config_info.gcp_backup_config.auto_protection_policy_binding`. Verified roundtrip fuzzing passes across multiple seeds.
  8. Created minimal (`backupdrdatasource-minimal`) and maximal (`backupdrdatasource-maximal`) E2E fixtures with dependency on `BackupDRBackupVault` (configured with `accessRestriction: UNRESTRICTED` and `ignoreInactiveDatasources: true`).
  9. Recorded fixtures against real GCP (`cnrm-barni-4`) using `hack/record-gcp`. Verified 7/7 automated validation checks passed in `_http_report.md` for both minimal and maximal fixtures.
- **Impact**: Provides full direct controller, fuzzer, and verified real GCP golden fixtures for `BackupDRDataSource`.

### [2026-12-08] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for BackupDRDataSource
- **Context**: Triaging `apis/backupdr/judgement_queue.yaml` and finalizing direct KRM types, identity, and CRDs for `BackupDRDataSource` under `backupdr.cnrm.cloud.google.com/v1alpha1` (Issue #17383).
- **Details**:
  1. Modelled parent hierarchy as a single required, immutable `spec.parentRef` (`*backupdrv1beta1.BackupVaultRef`), removing `projectRef` and `location` per `go/kcc-oneparent` Case B child resource rules.
  2. Fixed cross-version import cycle: updated `backupdrbackupplan_types.go` and `backupdrbackupplanassociation_types.go` in `v1beta1` to embed local `Parent` instead of importing `apis/backupdr/v1alpha1.Parent`, enabling `v1alpha1` to safely import `BackupVaultRef` from `v1beta1`.
  3. Moved `etag` from `BackupDRDataSourceSpec` to `BackupDRDataSourceObservedState` and removed it from `tests/apichecks/testdata/exceptions/spec_dislike_etag.txt`.
  4. Preserved `Labels map[string]string` on `BackupDRDataSourceSpec` as greenfield direct resources preserve proto map labels on Spec.
  5. Confirmed `BackupDRDataSourceIdentity` implements `identity.IdentityV2` and regenerated deterministic identity/conformance tests via `controllerbuilder generate-identity` without guess annotations.
  6. Triaged and resolved all 6 open findings for `BackupDRDataSource` in `apis/backupdr/judgement_queue.yaml`.
  7. Regenerated CRD manifests and deepcopy logic via `./apis/backupdr/generate.sh`, and updated golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: Finalized direct KRM types, single parentRef identity, and CRDs for `BackupDRDataSource`.

### [2026-12-08] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for BackupDRDataSource
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` for `BackupDRDataSource` under `backupdr.cnrm.cloud.google.com/v1alpha1` (Issue #17374).
- **Details**:
  1. Updated `apis/backupdr/generate.sh` with `generate-types --prepopulate-resource` for `BackupDRDataSource:DataSource` and added `BackupDRDataSource:DataSource` to `generate-identity` with explicit pattern `BackupDRDataSource=projects/{project}/locations/{location}/backupVaults/{backupVault}/dataSources/{dataSource}`.
  2. Replaced earlier manual stubs (`backupdrdatasource_identity.go`, `backupdrdatasource_reference.go`, and `backupdrdatasource_identity_test.go`, which were external-only reference placeholders) with standard deterministic generated files (`backupdrdatasource_identity.generated.go`, `backupdrdatasource_reference.generated.go`, and `backupdrdatasource_identity_generated_test.go`).
  3. Added `BackupDRDataSource` in alphabetical order to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Regenerated CRDs, mappers, and updated `apis/backupdr/judgement_queue.yaml` leaving `status: open` for Step 1b triage.
  5. Updated `tests/apichecks` golden files (`alpha-missingfields.txt`, `spec_dislike_etag.txt`, and removed resolved entries in `naming_violations.txt`).
- **Impact**: Establishes initial direct KRM types, canonical identity/reference, and judgement queue for `BackupDRDataSource` ready for Step 1b triage.

### [2026-12-04] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for BackupDRRestoreVerificationPlanAssociation
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` for `BackupDRRestoreVerificationPlanAssociation` under `backupdr.cnrm.cloud.google.com/v1alpha1` (Issue #17178).
- **Protos & Dependencies**: Added `google/cloud/backupdr/v1/restore_verification_plan_association.proto` under `mockgcp/apis/google/cloud/backupdr/v1/` and wired proto link tracking in `dev/tools/controllerbuilder/pkg/sourcelinks/sourcelinks.go` (`kccProtoOverrides`).
- **Generator Config (`apis/backupdr/generate.sh`)**: Added `generate-types --prepopulate-resource`, `generate-identity`, and updated `generate-mapper` for `BackupDRRestoreVerificationPlanAssociation:RestoreVerificationPlanAssociation`.
- **KRM Types & CRD**: Generated initial `BackupDRRestoreVerificationPlanAssociation` types, deepcopy methods, and CRD manifest under `config/crds/resources/`.
- **Identity & Reference**: Emitted canonical `BackupDRRestoreVerificationPlanAssociationIdentity`, `BackupDRRestoreVerificationPlanAssociationRef`, and unit conformance tests.
- **Judgement Queue (`apis/backupdr/judgement_queue.yaml`)**: Initialized judgement queue with open triage entries for Step 1b.
- **Release Bundle**: Added `BackupDRRestoreVerificationPlanAssociation` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Exceptions**: Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.

### [2026-11-26] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for BackupDRRestoreTemplate
- **Context**: Triaged `apis/backupdr/judgement_queue.yaml` and finalized KRM types and identity for `BackupDRRestoreTemplate` (Issue #16512).
- **Details**:
  1. Inlined `*parent.ProjectAndLocationRef` in `BackupDRRestoreTemplateSpec`, replacing `ProjectRef` and `Location`.
  2. Moved nested types `BackupSelectionConfig`, `PreRestoreConfig`, `PostRestoreConfig`, and `VerificationConfig` into `backupdrrestoretemplate_types.go`.
  3. Implemented `BackupDRDataSource` external-only reference and identity (`backupdrdatasource_identity.go`, `backupdrdatasource_reference.go`, and conformance test `backupdrdatasource_identity_test.go`) with CAI pattern `projects/{project}/locations/{location}/backupVaults/{backupVault}/dataSources/{dataSource}`. `GetNamespacedName()` returns empty and `Normalize()` validates `r.External`. Converted `dataSource` in `BackupSelectionConfig` to `dataSourceRef *BackupDRDataSourceRef`.
  4. Converted `cloudRunJob` fields in `PreRestoreConfig`, `PostRestoreConfig`, and `VerificationConfig` to `cloudRunJobRef *runv1beta1.JobRef`.
  5. Implemented handwritten ToProto mappers in `pkg/controller/direct/backupdr/restoretemplate_mappers.go` to handle mapping `dataSourceRef` and `cloudRunJobRef` into proto oneof wrappers (`BackupSelectionConfig.source` and `pre_restore_action`/`post_restore_action`/`verification_action`).
  6. Moved `etag` from `Spec` to `ObservedState`, removing it from `tests/apichecks/testdata/exceptions/spec_dislike_etag.txt`.
  7. Preserved `Spec.Labels` on greenfield direct resource `BackupDRRestoreTemplateSpec` per KCC conventions.
  8. Verified CAI URL template `projects/{project}/locations/{location}/restoreTemplates/{restoreTemplate}` matching proto resource definition and resolved `identity-not-in-cai` as accepted.
  9. Removed unverified REST documentation URL (`+kcc:guess=source-link reason=verify-resource-docs-link` and `+kcc:source:resource-docs=...`).
  10. Triaged and resolved all 9 entries for `BackupDRRestoreTemplate` in `apis/backupdr/judgement_queue.yaml`.
  11. Updated `tests/apichecks/testdata/exceptions/naming_violations.txt` and `alpha-missingfields.txt`.
- **Impact**: Finalized direct KRM types, identity, external reference, and CRDs for `BackupDRRestoreTemplate`.

### [2026-11-26] Prepopulate direct KRM types, identity, judgement queue, and mappers for BackupDRRestoreTemplate
- **Context**: Prepopulating BackupDRRestoreTemplate under `apis/backupdr/v1alpha1` (Greenfield Step 1a, Issue #15531).
- **Protos & Dependencies**: RestoreTemplate proto (`google.cloud.backupdr.v1.RestoreTemplate`) is present in `origin/master` of googleapis. Added the protos under `mockgcp/apis/google/cloud/backupdr/v1/` and wired them in `dev/tools/controllerbuilder/generate-proto.sh` and `sourcelinks.go` (`kccProtoOverrides`). Upgraded `cloud.google.com/go/backupdr` to `v1.20.0` in `go.mod` and `mockgcp/go.mod` without replace directives.
- **Mappers**: Generated direct mappers with `--prepopulate-resource` in `apis/backupdr/generate.sh` into `pkg/controller/direct/backupdr/mapper.generated.go`. In `pkg/controller/direct/backupdr/backupdrbackupplanassociation_fuzzer.go`, marked new fields introduced in v1.20.0 (`.alloydb_cluster_backup_plan_association_properties` and `.auto_protection_policy_binding`) as untriaged per `.gemini/skills/update-client-library-version/SKILL.md`.
- **Identity & References**: Generated `backupdrrestoretemplate_identity.generated.go` and `backupdrrestoretemplate_reference.generated.go` with pattern `projects/{project}/locations/{location}/restoreTemplates/{restore_template}`. Conformance tests pass.
- **Judgement Queue**: Generated `apis/backupdr/judgement_queue.yaml` with open `untriaged-bulk-generation` and related entries for Step 1b triage.
- **Release Bundle**: Added `BackupDRRestoreTemplate` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Exceptions**: Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and `spec_dislike_etag.txt` with `backupdrrestoretemplates` entries.

### [2026-12-09] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for BackupDRRestoreTemplate
- **Context**: Greenfield Step 2 implementation for `BackupDRRestoreTemplate` (Issue #16531).
- **Details**:
  1. Generated direct controller (`backupdrrestoretemplate_controller.go`) and roundtrip fuzzer (`backupdrrestoretemplate_fuzzer.generated.go`) using `controllerbuilder`.
  2. Registered model in `pkg/controller/resourceconfig/static_config.go`.
  3. Verified `common.NormalizeGreenfieldReferences` is called first in `AdapterForObject`, and `Export` maps `obj.Spec.ProjectAndLocationRef` and resource name correctly.
  4. Handled immutable `backup_selection_config.data_source`: GCP BackupDR validates that the referenced DataSource exists in the specified vault and normalizes the project ID in the DataSource URI to project number (e.g. `projects/<project-number>/locations/.../backupVaults/.../dataSources/...`). Added a normalizer callback to `common.CompareGreenfieldSpec` in `Update` that aligns DataSource URIs when location, vault, and data source name match, preventing spurious diffs on the immutable field.
  5. Discovered during manual testing that optional hook configs (`preRestoreConfig`, `postRestoreConfig`, `verificationConfig`) synchronously validate that the referenced Cloud Run job exists via Cloud Run API, requiring the BackupDR Service Agent (`service-<project-number>@gcp-sa-backupdr.iam.gserviceaccount.com`) to have `run.jobs.run` IAM permission.
  6. Created minimal and maximal E2E fixtures (`backupdrrestoretemplate-minimal` and `backupdrrestoretemplate-maximal`) referencing an active DataSource.
  7. Recorded and verified both fixtures against real GCP using `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. All 7/7 automated validation checks passed for both fixtures, verifying Create, Update, Delete, Re-reconciliation, and Cloud Audit Log probes.
- **Impact**: Delivers complete direct controller, roundtrip fuzzer, and real GCP verified E2E fixtures for `BackupDRRestoreTemplate`.

### [2026-11-16] Greenfield Step 2: Implement direct controller, E2E fixtures, and fuzzer for BackupDRAutoProtectionPolicy
- **Context**: Greenfield Step 2 implementation for `BackupDRAutoProtectionPolicy` (Issue #15802).
- **Details**:
  1. Upgraded `cloud.google.com/go/backupdr` to `v1.20.0` across `go.mod` and `mockgcp/go.mod` to support `AutoProtectionPolicy` client methods and protobuf types.
  2. In `pkg/controller/direct/backupdr/backupdrbackupplanassociation_fuzzer.go`, marked new fields introduced in v1.20.0 (`.alloydb_cluster_backup_plan_association_properties` and `.auto_protection_policy_binding`) as untriaged.
  3. Removed `AutoProtectionPolicy` messages from `--skip-proto` in `apis/backupdr/generate.sh` and regenerated mappers into `pkg/controller/direct/backupdr/mapper.generated.go`.
  4. Generated direct controller (`backupdrautoprotectionpolicy_controller.go`) and roundtrip fuzzer (`backupdrautoprotectionpolicy_fuzzer.generated.go`).
  5. Implemented `ObservedState` mapping on `Create` and `Update` from the LRO response.
  6. Added reference normalization in `Update` via `projectMapper.ReplaceProjectNumberWithIDInLink` for `detail.BackupPlan` to prevent spurious update diffs caused by GCP returning project numbers in resource URLs while KRM spec provides project IDs.
  7. Created minimal and full E2E fixtures (`backupdrautoprotectionpolicy-minimal` and `backupdrautoprotectionpolicy-full`), recording them against real GCP. Discovered that GCP BackupDR MVP restricts `criteria.matchingConditions[].labelCondition.values` to exactly 1 value per condition.
  8. Verified all tests pass: `TestFocusedMappers`, `TestDirectResourceFileNaming`, `TestGenerateScripts`, `TestRegisteredTemplatesMatchCAI`, and real GCP E2E validation checks (7/7 passed).
- **Impact**: Delivers complete direct controller, roundtrip fuzzer, and real GCP verified E2E fixtures for `BackupDRAutoProtectionPolicy`.

### [2026-11-13] Greenfield Step 1b: Triage judgement queue and finalize direct KRM types and identity for BackupDRRestoreVerificationPlan
- **Context**: Triaged `apis/backupdr/judgement_queue.yaml` and finalized KRM types and identity for `BackupDRRestoreVerificationPlan` (Issue #15568).
- **Details**:
  1. Inlined `*parent.ProjectAndLocationRef` in `BackupDRRestoreVerificationPlanSpec`, replacing `ProjectRef` and `Location`.
  2. Removed `Labels map[string]string` from `Spec` in favor of top-level KRM `metadata.labels`.
  3. Confirmed resource ID is client-specified via `restore_verification_plan_id` in `CreateRestoreVerificationPlanRequest`.
  4. Verified CAI URL template `//backupdr.googleapis.com/projects/{project}/locations/{location}/restoreVerificationPlans/{restoreVerificationPlan}` matching proto resource definition.
  5. Removed unverified REST documentation URL (`+kcc:guess=source-link reason=verify-resource-docs-link` and `+kcc:source:resource-docs=...`) as public documentation page does not exist yet.
  6. Resolved all entries in `apis/backupdr/judgement_queue.yaml`.
  7. Ran `./apis/backupdr/generate.sh` to update `zz_generated.deepcopy.go` and CRD definitions, and updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: Finalized direct KRM types, identity, and CRDs for `BackupDRRestoreVerificationPlan`.

### [2026-11-13] Greenfield Step 1a: Prepopulate direct KRM types, identity, and judgement queue for BackupDRRestoreVerificationPlan
- **Context**: Prepopulating direct KRM types, identity, reference, and `judgement_queue.yaml` for `BackupDRRestoreVerificationPlan` under `backupdr.cnrm.cloud.google.com/v1alpha1` (Issue #15530).
- **Details**:
  1. Updated `mockgcp/apis/google/cloud/backupdr/v1/` with `restore_verification_plan.proto` and updated `backupdr.proto` (including CRUD RPCs for `RestoreVerificationPlan`), configured `dev/tools/controllerbuilder/generate-proto.sh` to copy them, and re-generated `.build/googleapis.pb`.
  2. Updated `apis/backupdr/generate.sh` to add `generate-types --prepopulate-resource --allow-non-declarative`, `generate-identity`, and updated `generate-mapper` with `--prepopulate-resource` for `BackupDRRestoreVerificationPlan:RestoreVerificationPlan`.
  3. Configured `generate-mapper` in `apis/backupdr/generate.sh` with `--skip-proto RestoreVerificationPlan,RestoreVerificationCleanupRule` so mapper generation succeeds without requiring an incompatible upgrade to `cloud.google.com/go/backupdr` in Step 1a.
  4. Executed `./apis/backupdr/generate.sh` to generate `backupdrrestoreverificationplan_types.go`, `backupdrrestoreverificationplan_identity.generated.go`, `backupdrrestoreverificationplan_reference.generated.go`, `backupdrrestoreverificationplan_identity_generated_test.go`, CRD, and `judgement_queue.yaml`.
  5. Added `BackupDRRestoreVerificationPlan` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  6. Verified all unit tests and `apichecks` pass, updating `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
- **Impact**: Establishes initial scaffolding and judgement queue for `BackupDRRestoreVerificationPlan` ready for Step 1b triage.

### [2026-11-12] BackupDRAutoProtectionPolicy Proto Overlay, Prepopulation, and Judgement Queue
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `BackupDRAutoProtectionPolicy` under `apis/backupdr/v1alpha1`.
- **Problem**: The pinned googleapis commit in `apis/git.versions` does not contain `AutoProtectionPolicy`, which was added upstream in `google/cloud/backupdr/v1/autoprotectionpolicy.proto` and `backupdr.proto`.
- **Solution**:
  1. Created a proto overlay `mockgcp/apis/google/cloud/backupdr/v1/autoprotectionpolicy.proto` and `mockgcp/apis/google/cloud/backupdr/v1/backupdr.proto` that preserves the pinned base for existing BackupDR resources while adding `AutoProtectionPolicy`, its RPCs, and its request/response messages.
  2. Registered the overlay in `dev/tools/controllerbuilder/generate-proto.sh` and in `kccProtoOverrides` in `dev/tools/controllerbuilder/pkg/sourcelinks/sourcelinks.go`.
  3. Configured `generate-mapper` in `apis/backupdr/generate.sh` with `--skip-proto` for `AutoProtectionPolicy` and its nested messages so mapper generation succeeds without requiring an upgrade to `cloud.google.com/go/backupdr` or any `replace` directives in `go.mod`.
  4. Added `BackupDRAutoProtectionPolicy` to `dev/tasks/build-release-bundle` `BLOCKED_KINDS` list in alphabetical order.
  5. Added `generate-types` with `--prepopulate-resource`, `generate-identity`, and updated `generate-mapper` in `apis/backupdr/generate.sh`.
  6. Updated `alpha-missingfields.txt` and `spec_dislike_etag.txt` in `tests/apichecks/testdata/exceptions/`.
- **Impact**: Enables clean mechanical scaffolding of `BackupDRAutoProtectionPolicy` with types, IdentityV2, and judgement queue open for Step 1b triage without polluting `go.mod` or risking dependency drift.
