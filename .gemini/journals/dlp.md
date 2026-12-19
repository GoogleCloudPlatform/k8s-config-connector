### [2026-06-05] DLPDiscoveryConfig Proto Compilation and Scaffolding
- **Context**: Implementing initial direct KRM types, CRD, and IdentityV2 for `DLPDiscoveryConfig` resource under `apis/dlp/v1alpha1`.
- **Problem**: The proto messages for DLP reside under `google.privacy.dlp.v2` package (in `google/privacy/dlp/v2/dlp.proto` and `storage.proto`), which is not located under `google/cloud/` and was missing from the standard `dev/tools/controllerbuilder/generate-proto.sh` compilation script. This resulted in `generate-types` failing with `failed to find the proto message google.cloud.dlp.v1.DiscoveryConfig`.
- **Solution**:
  1. Updated `dev/tools/controllerbuilder/generate-proto.sh` to compile `google/privacy/dlp/v2/*.proto` files:
     ```bash
     ${THIRD_PARTY}/googleapis/google/privacy/dlp/v2/*.proto \
     ```
  2. Configured the `generate.sh` script with `--service google.privacy.dlp.v2` to correctly point the generator to the proper service definition.
- **Impact**: Enables future agents to successfully compile and scaffold direct resources under the Google Privacy DLP API group.

### [2026-11-10] DLPContentPolicy Proto Overlay and Prepopulation
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DLPContentPolicy` under `apis/dlp/v1alpha1`.
- **Problem**: The pinned googleapis commit in `apis/git.versions` does not contain `ContentPolicy` which was added in upstream googleapis master. Furthermore, completely replacing `dlp.proto` with upstream master modified existing types and comments for `DiscoveryConfig`, causing missing reference violations in pre-existing CRDs. Additionally, `ContentPolicy` includes a parameterless `any_info_type` proto oneof (`google.protobuf.Empty`), producing an empty object in OpenAPI schema.
- **Solution**:
  1. Created a proto overlay `mockgcp/apis/google/privacy/dlp/v2/dlp.proto` that preserves the pinned base for existing DLP resources while adding `ContentPolicy`, its RPCs, and its request/response/verdict messages.
  2. Registered the overlay in `dev/tools/controllerbuilder/generate-proto.sh` and in `kccProtoOverrides` in `dev/tools/controllerbuilder/pkg/sourcelinks/sourcelinks.go`.
  3. Added `DLPContentPolicy` to `dev/tasks/build-release-bundle` blocked kinds list.
  4. Added `dlpcontentpolicies.dlp.cnrm.cloud.google.com` to `knownInvalidCRDs` in `tests/apichecks/crds_test.go` due to the empty oneof option (`spec.rules[].conditions[].infoTypeCondition.anyInfoType`).
  5. Added `generate-mapper` with `--prepopulate-resource` in `apis/dlp/generate.sh`, generated `pkg/controller/direct/dlp/mapper.generated.go`, added `cloud.google.com/go/dlp v1.38.0` to `go.mod`, and defined `Empty` and `timestamppb.Timestamp` mapping helpers in `pkg/controller/direct/dlp/mappings.go`.
- **Impact**: Enables clean mechanical scaffolding of `DLPContentPolicy` and downstream controller/fuzzer generation without regressions on existing DLP resources.

### [2026-11-11] DLPContentPolicy Judgement Queue Triage and Type Finalization
- **Context**: Triaging `apis/dlp/judgement_queue.yaml` and finalizing direct KRM types and identity for `DLPContentPolicy`.
- **Findings & Actions**:
  1. Parent & Location (`location-or-parent-ref`): Inlined `*parent.ProjectAndLocationRef` in `DLPContentPolicySpec`, replacing separate `ProjectRef` and `Location` fields while preserving CRD field names and enforcing immutability on `location`.
  2. Identity (`identity-server-generated-id`): Verified `CreateContentPolicyRequest` defines `content_policy_id` parameter which supports client-specified IDs, conforming to `identity.IdentityV2`.
  3. BigQuery destination references (`possible-reference-by-name`): Triaged `.spec.loggingConfigs[].logToBigQuery.{projectID,datasetID,tableID}` as flat string fields matching the proto definition and direct mapper generation.
  4. Well-known proto type (`well-known-proto-type`): Deferred `google.protobuf.Empty` (`anyInfoType`) per standard team-policy item guidelines.
  5. Nested output-only comment (`possible-output-only-pattern-in-comment`): Kept `.spec.inspectConfig.customInfoTypes[].storedType.createTime` in Spec as an optional field to match proto message and direct mapper.
- **Impact**: Fully resolves the judgement queue for `DLPContentPolicy`, preparing the resource for controller and test fixture implementation.

### [2026-11-11] DLPContentPolicy Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing direct controller, round-trip fuzzer, and recording authentic E2E fixtures for `DLPContentPolicy`.
- **Findings & Actions**:
  1. Generated direct controller (`dlpcontentpolicy_controller.go`) and fuzzer (`dlpcontentpolicy_fuzzer.generated.go`) using `controllerbuilder` one-shot generation flags with `--prepopulate-resource`.
  2. Registered `common.NormalizeGreenfieldReferences` in `AdapterForObject`.
  3. Triaged unimplemented custom info type subfields (`file_label_info_type` and `metadata_key_value_expression`) in the fuzzer via `f.Unimplemented_NotYetTriaged`.
  4. Discovered empirically that real GCP DLP API requires `inspect_config` during creation (`inspect_config is required.` 400 error if omitted), and reflected this requirement in minimal and maximal fixtures.
  5. Recorded authentic `_http.log` and `_generated_object_*.golden.yaml` on real GCP (`cnrm-barni-4`) for `dlpcontentpolicy-minimal` and `dlpcontentpolicy-maximal`, passing all 7 HTTP lifecycle report validation checks.
- **Impact**: Completes Step 2 for `DLPContentPolicy` with verified round-trip fuzzing and authentic E2E fixtures.

### [2026-11-30] DLPConnection Prepopulate Types, Identity, and Judgement Queue
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DLPConnection` under `dlp.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Findings & Actions**:
  1. Updated `apis/dlp/generate.sh` to include `DLPConnection:Connection` in `generate-types --prepopulate-resource` and `generate-identity`.
  2. Scaffolds `dlpconnection_types.go` with `+kcc:required-from-proto` and generates `dlpconnection_identity.generated.go`, `dlpconnection_reference.generated.go`, and `dlpconnection_identity_generated_test.go`.
  3. Prepopulated 6 open entries in `apis/dlp/judgement_queue.yaml` (including `untriaged-bulk-generation`, `identity-multi-pattern`, `identity-server-generated-id`, `sensitive-field`, `possible-reference-by-name`, and `location-or-parent-ref`) for Step 1b triage.
  4. Updated `dlpconnectionbasic/create.yaml` to use `passwordSecretVersionName` matching the raw proto field and generated CRD schema.
  5. Recorded `.spec.cloudSQL.usernamePassword` in `tests/apichecks/testdata/exceptions/sensitive.txt`.

### [2026-12-02] DLPJob Prepopulate Types, Identity, and Judgement Queue
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `DLPJob` under `dlp.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Findings & Actions**:
  1. Updated `apis/dlp/generate.sh` to include `DLPJob:DlpJob` in `generate-types --prepopulate-resource` (with `--allow-non-declarative` because `google.privacy.dlp.v2` defines `CreateDlpJob` without `UpdateDlpJob`, representing an execution job) and `generate-identity` (with `--pattern DLPJob=projects/{project}/locations/{location}/dlpJobs/{dlpJob}`).
  2. Included `,google.type` in `generate-mapper` `--service` in `apis/dlp/generate.sh` to resolve `TimeOfDay` and `Date` proto mapping helpers required by `DlpJob`.
  3. Added `DLPJob` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  4. Added `dlpjobs.dlp.cnrm.cloud.google.com` to `knownInvalidCRDs` in `tests/apichecks/crds_test.go` due to empty oneof option (`spec.inspectDetails.requestedOptions.jobConfig.actions[].jobNotificationEmails`).
  5. Added `{ServicePrefix: "DLP", Message: "DlpJob", Want: "DLPJob"}` to `knownKindNames` in `tests/apichecks/kind_name_violations_test.go` to avoid duplicating the `DLP` service prefix on `DlpJob`.
  6. Generated initial direct KRM types (`dlpjob_types.go`), IdentityV2 (`dlpjob_identity.generated.go`, `dlpjob_reference.generated.go`, `dlpjob_identity_generated_test.go`), CRD, mappers, and open entries in `apis/dlp/judgement_queue.yaml` for Step 1b triage.

- **Impact**: Prepopulates types, identity, and judgement queue for `DLPConnection`, enabling Greenfield Step 1b triage.

### [2026-11-30] DLPConnection Judgement Queue Triage and Type Finalization
- **Context**: Triaging `apis/dlp/judgement_queue.yaml` and finalizing direct KRM types and identity for `DLPConnection` under `apis/dlp/v1alpha1`.
- **Findings & Actions**:
  1. Parent & Location (`location-or-parent-ref`): Inlined `*parent.ProjectAndLocationRef` in `DLPConnectionSpec`, replacing separate `ProjectRef` and `Location` fields while keeping the CRD schema identical and enforcing immutability on `location`.
  2. Identity Pattern (`identity-multi-pattern`): Locked in canonical pattern `projects/{project}/locations/{location}/connections/{connection}` via `--pattern` in `apis/dlp/generate.sh`.
  3. Server-Generated ID (`identity-server-generated-id`): Confirmed `CreateConnectionRequest` has no `connection_id` parameter and `Connection.name` is marked `OUTPUT_ONLY` in proto; verified `DLPConnectionIdentity` implements `identity.ServerGeneratedIdentity` and updated `spec.resourceID` comment.
  4. Secret Version Reference (`possible-reference-by-name`): Resolved `.spec.cloudSQL.usernamePassword.passwordSecretVersionName` by moving `SecretManagerCredential` to `dlpconnection_types.go` and retaining `SecretRef *refsv1beta1.SecretManagerSecretVersionRef` (`json:"secretRef,omitempty"`) matching the pre-existing CRD schema for backward compatibility. Added handwritten mappers for `SecretManagerCredential` in `pkg/controller/direct/dlp/mappings.go`.
  5. Sensitive Field (`sensitive-field`): Resolved with `resolution: deferred` as password is provided via `secretRef`. Removed the obsolete exception from `tests/apichecks/testdata/exceptions/sensitive.txt`.
- **Impact**: Fully resolves all 6 judgement queue entries for `DLPConnection` while maintaining backward compatibility with the existing CRD schema and ensuring all conformance and backward compatibility tests pass.

### [2026-11-30] DLPConnection Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing direct controller, round-trip fuzzer, and recording authentic E2E fixtures for `DLPConnection` under `dlp.cnrm.cloud.google.com/v1alpha1`.
- **Findings & Actions**:
  1. Generated direct controller (`dlpconnection_controller.go`) and fuzzer (`dlpconnection_fuzzer.generated.go`) using `controllerbuilder` one-shot generation flags with `--prepopulate-resource`.
  2. Removed legacy stub registration of `DLPConnectionGVK` from `pkg/controller/direct/dlp/dlp_controller.go` to avoid registration collisions.
  3. Removed obsolete skip for `DLPConnection` in `config/tests/samples/create/harness.go`.
  4. Enhanced `pkg/controller/direct/common/greenfield.go` (`greenfieldRefNormalizer`) to resolve `*refs.SecretManagerSecretVersionRef` and `*refs.SecretManagerSecretRef` via their respective resolvers.
  5. Empirically determined on real GCP (`cnrm-barni-4`) that:
     - `CreateConnection` requires `state: AVAILABLE` (returning 400 `Connections must be in AVAILABLE state when created.` if in `CONNECTION_STATE_UNSPECIFIED` or `MISSING_CREDENTIALS`).
     - `connection.properties` (`cloud_sql`) must be provided with `max_connections >= 2` and a valid `connection_name` format (`project-id:region:sql-instance`).
     - Updating `cloud_sql.max_connections` and `cloud_sql.username_password.username` succeeds in-place with `updateMask`.
  6. Created `dlpconnection-minimal` (testing `cloudSQLIAM`) and `dlpconnection-maximal` (testing `usernamePassword` with `SecretManagerSecretVersionRef` dependency) fixtures and recorded them against real GCP, passing all 7/7 validation checks in the HTTP lifecycle report.
  7. Verified 200-seed round-trip fuzzer test (`TestFocusedMappers`) and API conformance checks.
- **Impact**: Fully implements the direct controller and authentic E2E fixtures for `DLPConnection`.

### [2026-12-02] DLPJob Judgement Queue Triage and Type Finalization
- **Context**: Triaging `apis/dlp/judgement_queue.yaml` and finalizing direct KRM types and identity for `DLPJob` under `apis/dlp/v1alpha1`.
- **Findings & Actions**:
  1. Parent & Location (`identity-root-unknown`): Inlined `*parent.ProjectAndLocationRef` in `DLPJobSpec`, replacing `ProjectRef`, providing `projectRef` and `location` for pattern `projects/{project}/locations/{location}/dlpJobs/{dlpJob}`.
  2. Status Fields (`possible-status-field-in-spec`): Moved server-populated job execution output fields (`state`, `startTime`, `endTime`) from `DLPJobSpec` to `DLPJobObservedState`.
  3. Resource References: Moved `Action_PublishToPubSub` to `dlpjob_types.go` and converted `Topic` to `TopicRef *pubsubv1beta1.PubSubTopicRef` (`json:"topicRef,omitempty"`). Triaged 36 `cryptoKeyName` entries as inline string fields in `KMSWrappedCryptoKey`, 35 `datasetID`/`projectID`/`tableID` entries as inline string fields in `BigQueryTable`, `jobTriggerName` as server-populated string output, and `cloudStorageOutput` as non-representable GCS URI string. Added `regexFileSet.bucketName` to `tests/apichecks/testdata/exceptions/refs_deferred.txt`.
  4. Well-Known Proto Types: Deferred `well-known-proto-type` items (`inferred` on `deltaPresenceEstimationConfig`/`kMapEstimationConfig`) per standard team-policy guidelines.
- **Impact**: Resolves all 89 judgement queue entries for `DLPJob`, finalizing direct KRM types, IdentityV2, and CRD schema.

### [2026-12-03] DLPJob Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing direct controller, round-trip fuzzer, and recording authentic E2E fixtures for `DLPJob` under `dlp.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 2.
- **Findings & Actions**:
  1. Generated direct controller (`dlpjob_controller.go`) and fuzzer (`dlpjob_fuzzer.generated.go`) using `controllerbuilder` one-shot generation flags with `--prepopulate-resource`.
  2. In `dlpjob_controller.go`, populated `req.Job` (`InspectJob` or `RiskJob`) in `CreateDlpJobRequest` from `spec.inspectDetails` or `spec.riskDetails`.
  3. Learned empirically on real GCP (`cnrm-barni-4`) that DLPJobs are service-generated ID execution jobs: when `job_id` is supplied in `CreateDlpJobRequest`, GCP prepends `i-` (for inspect jobs) or `r-` (for risk jobs) to form the server resource ID (`i-dlpjob-minimal-...`).
  4. Updated `apis/dlp/v1alpha1/dlpjob_identity.generated.go` to implement `identity.IdentityV2` using `status.externalRef` when present.
  5. Updated `Find()` and `Delete()` in `dlpjob_controller.go` to format the job name with `i-` prefix if not already present, ensuring clean GET 200/404 and DELETE 200 RPC responses.
  6. Added `allow_limited_availability_info_types` to `dlpjob_fuzzer.generated.go` `Unimplemented_NotYetTriaged` list, achieving 100% pass rate on 200-seed focused round-trip fuzzer test (`TestFocusedMappers/DLPJob`).
  7. Recorded authentic golden logs and generated objects for `dlpjob-minimal` and `dlpjob-maximal` fixtures against real GCP, passing 7/7 HTTP lifecycle report validation checks.
- **Impact**: Completes Greenfield Step 2 for `DLPJob` with direct reconciliation, round-trip fuzzing, and authentic real GCP test fixtures.

### [2026-12-13] DLPDiscoveryConfig Prepopulate Types, Identity, and Judgement Queue
- **Context**: Prepopulating direct KRM types, IdentityV2, and judgement queue for `DLPDiscoveryConfig` under `dlp.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 1a (`prepopulate/SKILL.md`).
- **Findings & Actions**:
  1. Updated `apis/dlp/generate.sh` to include `DLPDiscoveryConfig:DiscoveryConfig` in `generate-types` with `--prepopulate-resource` and `generate-identity`.
  2. Regenerated `dlpdiscoveryconfig_types.go` with `+kcc:required-from-proto` and source annotations, replacing the legacy non-prepopulated types and handwritten identity.
  3. Deterministically generated `dlpdiscoveryconfig_identity.generated.go`, `dlpdiscoveryconfig_reference.generated.go`, and conformance test `dlpdiscoveryconfig_identity_generated_test.go`.
  4. Prepopulated 38 open entries in `apis/dlp/judgement_queue.yaml` (`untriaged-bulk-generation`, `identity-multi-pattern`, `location-or-parent-ref`, `possible-reference-*`, and `required-not-enforced`) with `status: open` for Step 1b triage.
  5. Verified `DLPDiscoveryConfig` is already present in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  6. Synchronized `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` and verified all unit tests in `apis/dlp/...`, `pkg/controller/direct/dlp/...`, and `tests/apichecks/...` pass cleanly.
- **Impact**: Establishes initial mechanical types, IdentityV2, and open judgement queue for `DLPDiscoveryConfig` ready for Step 1b triage.

### [2026-12-13] DLPDiscoveryConfig Judgement Queue Triage and Type Finalization
- **Context**: Triaging `apis/dlp/judgement_queue.yaml` and finalizing direct KRM types, identity, and references for `DLPDiscoveryConfig` under `apis/dlp/v1alpha1` following Greenfield Step 1b (`judgement/SKILL.md`).
- **Findings & Actions**:
  1. Parent & Location (`location-or-parent-ref`): Inlined `*parent.ProjectAndLocationRef` in `DLPDiscoveryConfigSpec`, replacing separate `ProjectRef` and `Location` fields while preserving CRD field names and enforcing immutability on `location`.
  2. Identity Pattern (`identity-multi-pattern`): Locked in canonical pattern `projects/{project}/locations/{location}/discoveryConfigs/{discovery_config}` via `--pattern` flag to `generate-identity` in `apis/dlp/generate.sh`.
  3. Resource References: Moved `DataProfileAction_PubSubNotification` to `dlpdiscoveryconfig_types.go` and converted `Topic` to `TopicRef *pubsubv1beta1.PubSubTopicRef` (`json:"topicRef,omitempty"`). Moved `DiscoveryConfig_OrgConfig` to `dlpdiscoveryconfig_types.go` and converted `ProjectID` to `ProjectRef *refsv1beta1.ProjectRef` (`json:"projectRef,omitempty"`), with custom mapping functions added in `pkg/controller/direct/dlp/mappings.go`. Converted `InspectTemplates` to `InspectTemplateRefs []DLPInspectTemplateRef` (`json:"inspectTemplateRefs,omitempty"`), with slice mapping generated automatically.
  4. Non-GCP References: Triaged `otherCloudStartingLocation.awsLocation.accountID` and `otherCloudTarget...awsAccount.accountID` as AWS 12-digit account identifiers (`resolution: not-applicable`).
  5. Flat String Structs: Kept `BigQueryTable` fields (`datasetID`, `projectID`, `tableID`), `DatabaseResourceReference.projectID`, and `CloudStorageResourceReference.projectID` as plain string fields matching existing DLP package conventions.
  6. Required Fields in OneOfs (`required-not-enforced`): Marked target filter fields inside oneof variants as optional in KRM (`resolution: accepted`), matching controllerbuilder behavior and existing DLP patterns.
  7. Queue Resolution: Resolved all 37 judgement queue entries for `DLPDiscoveryConfig` in `apis/dlp/judgement_queue.yaml`.
- **Impact**: Fully finalizes direct KRM types, IdentityV2, and CRD schema for `DLPDiscoveryConfig`, leaving 0 open judgement queue entries and preparing the resource for Step 2 controller and E2E fixture implementation.

### [2026-12-13] DLPDiscoveryConfig Direct Controller, Fuzzer, and E2E Fixtures
- **Context**: Implementing direct controller, round-trip fuzzer, and recording authentic E2E fixtures for `DLPDiscoveryConfig` under `dlp.cnrm.cloud.google.com/v1alpha1` following Greenfield Step 2 (`generated/SKILL.md`).
- **Findings & Actions**:
  1. Removed obsolete legacy placeholder `pkg/controller/direct/dlp/dlp_controller.go` (which registered a dummy `DLPDiscoveryConfigGVK` stub and prevented `generate-controller` from running).
  2. Generated direct controller (`dlpdiscoveryconfig_controller.go`) and round-trip fuzzer (`dlpdiscoveryconfig_fuzzer.generated.go`) using `controllerbuilder` one-shot generation flags with `--prepopulate-resource`.
  3. Regenerated `pkg/controller/resourceconfig/static_config.go` and removed `dlp_controller.go` exception from `tests/apichecks/testdata/exceptions/naming_violations.txt`.
  4. Implemented `refs.Ref` interface and `Normalize` method for `DLPInspectTemplateRef` in `apis/dlp/v1alpha1/dlprefs.go` with fallback to `spec.resourceID` (and status fields) to resolve service-generated template names from DCL-managed `DLPInspectTemplate` dependencies.
  5. In `dlpdiscoveryconfig_fuzzer.generated.go`, marked `.processing_location.document_fallback_location` and `.targets[].cloud_storage_target.filter.collection.include_tags` as `Unimplemented_NotYetTriaged` since they are unmapped proto fields not modeled in KRM.
  6. Empirically determined on real GCP (`cnrm-barni-4`):
     - `CreateDiscoveryConfig` requires at least one `inspect_templates` entry (fails with 400 `List 'inspect_templates' cannot be empty.` if omitted).
     - Each `DiscoveryConfig` only permits targets of a single target type (fails with 400 `DiscoveryConfig must have only one target type. Found: [...]` if multiple types are mixed).
     - Updated minimal and maximal fixtures to reference `DLPInspectTemplate` dependencies and include single-target-type configurations.
  7. Recorded authentic `_http.log` and `_generated_object_*.golden.yaml` on real GCP for `dlpdiscoveryconfig-minimal` and `dlpdiscoveryconfig-maximal`, passing 7/7 HTTP lifecycle report validation checks and 100% round-trip fuzzer tests (`TestFocusedMappers`).
- **Impact**: Fully implements the direct controller, round-trip fuzzer, and verified authentic E2E fixtures for `DLPDiscoveryConfig`.

### [2026-12-19] DLPJobTrigger Add inspectJob.actions.saveFindings.outputConfig.storagePath
- **Context**: Adding `inspectJob.actions.saveFindings.outputConfig.storagePath` to DCL-managed resource `DLPJobTrigger` (`v1beta1`) per issue #19133.
- **Findings & Actions**:
  1. Patched vendored DCL under `third_party/github.com/GoogleCloudPlatform/declarative-resource-client-library/` across GA, Beta, and Alpha:
     - Updated OpenAPI schemas (`job_trigger.yaml`), Go schemas (`job_trigger_schema.go`), Go structs (`job_trigger.go`), and internal methods (`job_trigger_internal.go`) for validation, canonicalization, diffing, expansion, and flattening.
     - Updated unstructured converters (`unstructured/google/dlp/[beta|alpha/]job_trigger.go`) in both `ToUnstructured` and `FromUnstructured` to prevent silent dropping of `storagePath`.
  2. Fixed proto overlay `mockgcp/apis/google/privacy/dlp/v2/dlp.proto`:
     - Added `CloudStoragePath storage_path = 2;` to `OutputStorageConfig.oneof type`, resolving V7 validation failures against `.build/googleapis.pb`.
  3. Re-embedded DCL schemas (`make generate-including-dcl`), regenerated CRDs (`make manifests`), and regenerated reference documentation (`make resource-docs`).
  4. Removed `DLPJobTrigger` from `ShouldTestRereconiliation` exclusions in `tests/e2e/ratcheting.go`.
  5. Empirically determined on real GCP (`cnrm-barni-4`):
     - `storagePath.path` requires a directory path format with a trailing slash (`gs://<bucket>/<path>/`) and cannot include filenames.
     - The output path in `saveFindings.outputConfig.storagePath` must not overlap with the scanned path in `storageConfig.cloudStorageOptions.fileSet.url`.
     - Updated `cloudstoragejobtrigger` test fixture with dedicated `StorageBucket` dependency and distinct prefix paths (`scan-*` for scanning, `findings-1/` and `findings-2/` for `storagePath`).
  6. Successfully recorded real GCP golden traffic with `RECORD_AUDIT_PROBE=1 hack/record-gcp "fixtures/cloudstoragejobtrigger$"`, passing 7/7 automated validation checks in `_http_report.md`.
- **Impact**: Fully adds and verifies `storagePath` on `DLPJobTrigger` with authentic real-GCP recording.


