# ApiHub Service Journal

### 2026-05-24 Initial Scaffolding and Identity for APIHubAPI
- **Context**: Greenfield implementation of APIHubAPI types, CRD, and IdentityV2 under `apihub.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: Scarce local build cache for `googleapis.pb` caused `generate-types` to fail.
- **Solution**: Executed `./dev/tools/controllerbuilder/generate-proto.sh` to compile googleapis proto definitions into `.build/googleapis.pb` using the pinned Google API SHA in `apis/git.versions`.
- **Impact**: Provides clean scaffolding, deepcopy, CRD, and client generation workflow. Also maps system defined attribute references to KRM `APIHubAttributeValueRef`.

### 2026-06-05 Scaffolding and Identity for ApiHubRuntimeProjectAttachment
- **Context**: Greenfield implementation of ApiHubRuntimeProjectAttachment types, CRD, and IdentityV2 under `apihub.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: `gcpurls.Template` failed with a runtime panic during initialization because the snake_case template variable `{runtime_project_attachment}` did not match standard Go field casing mapping when defined as camelCase `RuntimeProjectAttachment string`.
- **Solution**: Defined the Identity Go struct field name with underscores: `Runtime_project_attachment string`. This correctly matches the `gcpurls.Template` parser's expectations.
- **Impact**: Other direct resource types with snake_case variables in their GCP URL template formats must follow this pattern to avoid initialization panics.

### 2026-06-05 Initial Scaffolding and Identity for ApiHubPlugin
- **Context**: Greenfield implementation of ApiHubPlugin types, CRD, and IdentityV2 under `apihub.cnrm.cloud.google.com/v1alpha1`.
- **Problem**: Need to manually define KRM Spec/ObservedState fields in `plugin_types.go` that align with proto-defined `Plugin` structures.
- **Solution**: Hand-coded `ApiHubPluginSpec` with `DisplayName` (Required, `*string`), `Type` (Required, `*AttributeValues`), and `Description` (Optional, `*string`). Implemented `ApiHubPluginIdentity` utilizing `gcpurls.Template` for the path pattern `projects/{project}/locations/{location}/plugins/{plugin}` and wrote unit tests for `FromExternal`.
- **Impact**: Provides valid schema and identity parsing matching GCP's ApiHub Plugin resource specifications.

### 2026-09-01 Greenfield Implementation of APIHubExternalAPI Controller
- **Context**: Implement direct controller, E2E fixtures, and fuzzer for APIHubExternalAPI.
- **Problem**: E2E harness requires static registration of GroupKind controller type in the resourceconfig static map, or it fails with unconfigured controller config errors.
- **Solution**: Implemented `apihubexternalapi_controller.go` and `apihubexternalapi_fuzzer.go` under package `apihubexternalapi` and registered it in `register.go` and `static_config.go` maps.
- **Impact**: Provides full lifecycle reconciliation, validation, round-trip fuzzing, and live GCP golden recording/verification for `APIHubExternalAPI`.

### 2026-11-05 Greenfield Types and Identity Finalization for APIHubPluginInstance
- **Context**: Triaged `judgement_queue.yaml` and finalized KRM types and identity for APIHubPluginInstance.
- **Problem**: APIHubPluginInstance is a child resource under `projects/{project}/locations/{location}/plugins/{plugin}/instances/{instance}`. Initial scaffolding had separate `projectRef` and `location`, and lacked `APIHubPluginRef`.
- **Solution**: Generated `APIHubPluginRef` and added `APIHubPlugin:Plugin` to `apis/apihub/generate.sh`. Modeled parent as required immutable `spec.parentRef` (`*APIHubPluginRef`). Triaged all `judgement_queue.yaml` entries.
- **Impact**: Clean identity resolution conforming to `IdentityV2` and `refs.Ref`, passing all apichecks and unit tests.

### 2026-12-11 Greenfield Types and Identity Finalization for APIHubVersion
- **Context**: Triaged `judgement_queue.yaml` and finalized KRM types and identity for APIHubVersion.
- **Problem**: APIHubVersion is a child resource under `projects/{project}/locations/{location}/apis/{api}/versions/{version}`. Initial scaffolding had `projectRef`, `location`, and a commented-out guessed `apiRef`. It also had string fields for `deployments` and `selectedDeployment` which reference `apihub.googleapis.com/Deployment`, while `APIHubDeploymentRef` did not exist. Attribute fields (`accreditation`, `compliance`, `lifecycle`, `attributes`) contain `AttributeValues` rather than resource references, but are flagged by `TestMissingRefs` due to proto comments mentioning attribute resource name templates.
- **Solution**: Generated `APIHubDeploymentRef` by registering `APIHubDeployment:Deployment` in `apis/apihub/generate.sh`. Modeled parent as required immutable `spec.parentRef` (`*APIHubAPIRef`). Replaced `deployments` with `deploymentRefs ([]APIHubDeploymentRef)` and `selectedDeployment` with `selectedDeploymentRef (*APIHubDeploymentRef)`. Triaged all 15 entries in `apis/apihub/judgement_queue.yaml`. Added deferred reference entries in `refs_deferred.txt` for the attribute value fields that contain nested `AttributeValues`. Regenerated controller, mappers, and fuzzers in lockstep.
- **Impact**: Clean identity resolution conforming to `IdentityV2` and `refs.Ref`, passing all apichecks, unit tests, and round-trip mapper fuzz tests.

### 2026-12-11 Greenfield Direct Controller and E2E Fixtures for APIHubVersion
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal/maximal E2E fixtures for APIHubVersion.
- **Problem**: The generated controller and fuzzer were already scaffolded and passing all unit and round-trip fuzz tests. For E2E fixtures against real GCP, `APIHubVersion` requires a parent `APIHubAPI` dependency. Additionally, the system attribute `system-lifecycle` is an enum attribute requiring valid allowed values (`id: design`, `displayName: Design` in create, and `id: develop`, `displayName: Develop` in update). `APIHubDeployment` dependencies also verify `deploymentRefs` and `selectedDeploymentRef` references.
- **Solution**: Added `apihubversion-minimal` and `apihubversion-maximal` test fixtures with `dependencies.yaml` (providing parent `APIHubAPI` and `APIHubDeployment` resources), `create.yaml`, and `update.yaml`. Recorded real GCP golden HTTP traffic and generated object golden files using `hack/record-gcp` with `RECORD_AUDIT_PROBE=1`. Re-ran `TestCRDFieldPresenceInTestsForAlpha` to update `alpha-missingfields.txt`.
- **Impact**: Full lifecycle validation verified against real GCP with clean 7/7 HTTP lifecycle checks and audit probe logs.

### 2026-12-12 Greenfield Types and Identity Finalization for ApihubSpec
- **Context**: Triaged `judgement_queue.yaml` and finalized KRM types and identity for ApihubSpec.
- **Problem**: ApihubSpec is a child resource under `projects/{project}/locations/{location}/apis/{api}/versions/{version}/specs/{spec}`. Initial scaffolding had `projectRef`, `location`, and a commented-out guessed `versionRef`. Attribute fields (`attributes` and `specType`) contain `AttributeValues` rather than resource references, but are flagged by `TestMissingRefs` due to proto comments mentioning attribute resource name templates.
- **Solution**: Reused existing `APIHubVersionRef` for parent reference. Modeled parent as required immutable `spec.parentRef` (`*APIHubVersionRef`), replacing `projectRef`, `location`, and `versionRef`. Triaged all 9 entries for `ApihubSpec` in `apis/apihub/judgement_queue.yaml`. Added deferred reference entries in `refs_deferred.txt` for `.spec.attributes` and `.spec.specType`. Regenerated controller and fuzzer using `generate-controller` and `generate-fuzzer` with `--prepopulate-resource`. Verified with `TestMissingRefs`, `TestCRDFieldPresenceInTestsForAlpha`, fuzzer tests (`FOCUS=ApihubSpec`), and identity conformance tests.
- **Impact**: Clean identity resolution conforming to `IdentityV2` and `refs.Ref`, passing all apichecks, unit tests, and round-trip mapper fuzz tests.

### 2026-12-12 Greenfield Direct Controller and E2E Fixtures for APIHubPluginInstance
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal/maximal E2E fixtures for APIHubPluginInstance.
- **Problem**: For `APIHubPluginInstance` created against Google-provided system plugins (e.g., `system-api-gateway` and `system-apigee-api-observations`), GCP requires `source_project_id` matching a runtime project attached via `APIHubRuntimeProjectAttachment` in the same location. In addition, within each plugin, GCP permits only one plugin instance per `source_project_id`.
- **Solution**: Added `common.NormalizeGreenfieldReferences` in `AdapterForObject`. Attached the project `cnrm-barni-4` as an `APIHubRuntimeProjectAttachment` in `us-central1`. Configured `apihubplugininstance-minimal` using parent `system-api-gateway` and `apihubplugininstance-maximal` using parent `system-apigee-api-observations` (with `curationConfig: { curationType: DEFAULT_CURATION_FOR_API_METADATA }`), ensuring zero collision on `sourceProjectId`. Tested in-place mutation of `spec.displayName` in both fixtures. Recorded golden HTTP traffic (`_http.log`), audit probe logs, and generated object goldens using `hack/record-gcp` with `RECORD_AUDIT_PROBE=1`. Updated `alpha-missingfields.txt`.
- **Impact**: Clean 7/7 HTTP lifecycle verification and successful round-trip fuzzing for `APIHubPluginInstance`.

### 2026-12-12 Greenfield Direct Controller and E2E Fixtures for APIHubPlugin
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal/maximal E2E fixtures for APIHubPlugin.
- **Problem**: The original `APIHubPluginSpec` hand-coded in June 2026 marked `type` as required and omitted `pluginCategory` and `actionsConfig`. Live GCP API Hub rejects user-created plugins that supply `type` (`Error 400: Invalid value specified for "plugin.type", reason: type should not be provided`), while requiring `plugin_category` and `actions_config`. Furthermore, `.build/googleapis.pb` vendored an antique 5-field `Plugin` proto schema, which caused V7 HTTP report validator to fail on `actionsConfig`.
- **Solution**: Updated `APIHubPluginSpec` to make `type` optional and added `pluginCategory`, `actionsConfig`, and other proto fields (`hostingService`, `documentation`, `configTemplate`, `gatewayType`). Regenerated mappers and CRDs via `apis/apihub/generate.sh`. Generated deterministic direct controller `apihubplugin_controller.go` and round-trip fuzzer `apihubplugin_fuzzer.generated.go` under package `apihub`, removing the outdated handwritten controller subpackage. Added `google.cloud.apihub.v1.Plugin` to `protovalidate.go` to discard unknown proto fields from live GCP. Recorded authentic minimal and maximal real GCP E2E fixtures with `RECORD_AUDIT_PROBE=1` and updated `alpha-missingfields.txt`.
- **Impact**: Full lifecycle reconciliation and E2E golden tests verified against real GCP with 7/7 HTTP lifecycle checks passing.

### 2026-12-12 Greenfield Direct Controller and E2E Fixtures for ApihubSpec
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal/maximal E2E fixtures for ApihubSpec.
- **Problem**: The GCP Apihub `UpdateSpec` API requires that `spec_type` be present in `updateMask` whenever `contents` or `source_uri` is present in `updateMask`, returning an `INVALID_ARGUMENT` 400 error otherwise. Furthermore, `contents` and `source_uri` are mutually exclusive on GCP Apihub Specs (`Cannot set both contents and source_uri in spec`), and `documentation` cannot be directly updated via PATCH (it is parsed out from the OpenAPI specification contents/source).
- **Solution**: Updated `apihubspec_controller.go` to ensure `spec_type` is appended to `updateMask` when `contents` or `source_uri` is present. Designed `apihubspec-minimal` with inline OpenAPI base64-encoded `contents` and `apihubspec-maximal` with external `sourceURI`. Recorded live HTTP traffic and audit probes against real GCP with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Updated `alpha-missingfields.txt` with `WRITE_GOLDEN_OUTPUT=1`.
- **Impact**: Clean 7/7 HTTP lifecycle verification and audit probe logging against real GCP, passing all tests and presubmits.

### 2026-12-13 Greenfield Direct Controller and E2E Fixtures for APIHubInstance
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal E2E fixture for APIHubInstance.
- **Problem**: GCP limits API Hub to exactly one instance per project (`ApiHubInstance` is a project singleton). In the shared test project `cnrm-barni-4`, an existing instance (`projects/cnrm-barni-4/locations/us-central1/apiHubInstances/apihub-instance-1`) hosts all other active API Hub resources (APIs, specs, versions, plugins, deployments) and cannot be deleted or re-created without deleting all child resources. In addition, `ApiHubInstance` returned `agentRegistrySyncConfig` which is a newer GCP field not present in the vendored protobuf descriptors.
- **Solution**: Generated direct controller (`apihubinstance_controller.go`) and round-trip fuzzer (`apihubinstance_fuzzer.generated.go`) using `controllerbuilder` one-shot commands, and registered it in `static_config.go`. Added `.config.agentRegistrySyncConfig` to `mockgcp/mockapihub/normalize.go`. Created an acquisition/management E2E fixture `apihubinstance-minimal` with `cnrm.cloud.google.com/deletion-policy: "abandon"` targeting the existing instance `apihub-instance-1`. Recorded authentic HTTP logs and audit probe logs against real GCP using `hack/record-gcp` with `RECORD_AUDIT_PROBE=1`, achieving 7/7 passing HTTP lifecycle checks.
- **Impact**: Full lifecycle reconciliation and golden test validation verified against real GCP with clean 7/7 HTTP checks and zero fuzzer mismatches.

### 2026-12-13 Greenfield MockGCP and Alignment for APIHubInstance
- **Context**: Greenfield Step 3 MockGCP implementation and log alignment for APIHubInstance.
- **Problem**: APIHubInstance uses `google.cloud.apihub.v1.Provisioning` service, which was not registered in `mockgcp/mockapihub`. The E2E fixture `apihubinstance-minimal` tests acquisition of a pre-existing singleton instance (`apihub-instance-1`) with an abandon deletion policy, meaning the baseline `_http.log` contains only a `GET` request. In MockGCP, a fresh storage instance starts empty and would return 404 on the initial `GetApiHubInstance`, prompting KCC to attempt creation (`POST`), diverging from the golden baseline.
- **Solution**: Implemented `GetApiHubInstance`, `CreateApiHubInstance`, `DeleteApiHubInstance`, and `LookupApiHubInstance` in `mockapihub/apihubinstance.go`. Registered `ProvisioningServer` on the gRPC server and `pbhttp.RegisterProvisioningHandler` in the HTTP multiplexer, with DELETE requests routed via `provisioningMux` (backed by `httptogrpc`). For `apihub-instance-1`, `GetApiHubInstance` populates the singleton defaults (active state, GMEK encryption, regional vertex location) on initial get, matching the pre-existing singleton behavior from real GCP. Added `APIHubInstance` to the supported mock kinds in `config/tests/samples/create/harness.go`. Generated `_http_mock.log` with zero payload diffs.
- **Impact**: Hermetic E2E tests and log alignment tests pass cleanly across all APIHub fixtures with 0 discrepancies.

### 2026-12-16 Greenfield Direct Controller, E2E Fixtures, and Fuzzer for APIHubRuntimeProjectAttachment
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal/maximal E2E fixtures for APIHubRuntimeProjectAttachment.
- **Problem**: 
  1. An obsolete handwritten controller subpackage (`pkg/controller/direct/apihub/apihubruntimeprojectattachment`) existed without `// +generated:controller`, which blocked deterministic controller generation and was not wired into the root `apihub` package or `register.go`.
  2. GCP API Hub strictly requires `runtimeProjectAttachmentId` (the resource ID) to match the runtime project ID (`INVALID_ARGUMENT: runtime project attachment ID must match the runtime project ID`), and the runtime project must have `apihub.googleapis.com` enabled.
  3. When an attachment is created, GCP accepts `projects/<project_id>` or `projects/<project_number>` as input, but always returns `projects/<project_number>` in `actual.RuntimeProject`. When comparing desired (normalized to `projects/<project_id>`) with actual in `common.CompareGreenfieldSpec`, this caused a false positive diff on immutable field `runtime_project`.
- **Solution**:
  1. Removed the obsolete handwritten subpackage and autogenerated `apihubruntimeprojectattachment_controller.go` and `apihubruntimeprojectattachment_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer` commands.
  2. In `Update`, passed a `normalize` callback to `common.CompareGreenfieldSpec` to normalize `desired.RuntimeProject` to `actual.RuntimeProject` when the attachment ID matches the runtime project ID.
  3. Configured `apihubruntimeprojectattachment-minimal` and `apihubruntimeprojectattachment-maximal` fixtures using `dependencies.yaml` targeting `${TEST_DEPENDENT_ORG_PROJECT_ID}` (`cnrm-barni-2`, which has `apihub.googleapis.com` enabled) with `deletion-policy: "abandon"`. In `maximal`, used `${TEST_DEPENDENT_ORG_PROJECT_ID_WITHOUT_QUOTATION}` to avoid literal quotes in URI paths.
  4. Recorded authentic real-GCP golden HTTP traffic (`_http.log`), audit probe logs (`_audit_probe.log`), and golden objects (`_generated_object...golden.yaml`) using `hack/record-gcp` with `RECORD_AUDIT_PROBE=1`.
- **Impact**: Clean 7/7 HTTP lifecycle validation for both minimal and maximal fixtures against real GCP, 0-diff re-reconciliation, and 100% round-trip fuzzing coverage passing for both Spec and Status.

### 2026-12-19 Greenfield Types Prepopulation for APIHubStyleGuide
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, identity, reference, CRD, and judgement queue for APIHubStyleGuide.
- **Problem**: APIHubStyleGuide is a singleton resource under `projects/{project}/locations/{location}/plugins/{plugin}/styleGuide` backed by `google.cloud.apihub.v1.StyleGuide` in `google.cloud.apihub.v1.LintingService`.
- **Solution**: Added `APIHubStyleGuide:StyleGuide` to `generate-types` and `generate-identity` in `apis/apihub/generate.sh`. Ran `generate.sh` to scaffold types, IdentityV2, reference, and CRD. Added `APIHubStyleGuide` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`. Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` using `WRITE_GOLDEN_OUTPUT=1`.
- **Impact**: Clean initial scaffolding with open judgement queue items ready for Step 1b triage.

### 2026-12-19 Greenfield Types and Identity Finalization for APIHubStyleGuide
- **Context**: Triaged `judgement_queue.yaml` and finalized KRM types and identity for APIHubStyleGuide.
- **Problem**: APIHubStyleGuide is a singleton child resource under `projects/{project}/locations/{location}/plugins/{plugin}/styleGuide`. The prepopulated scaffolding included `projectRef`, `location`, `resourceID`, and an unmodelled `pluginRef`. Furthermore, the proto `StyleGuide` message has no `OUTPUT_ONLY` fields, generating an empty `ObservedState` warning in `judgement_queue.yaml`.
- **Solution**: Modeled parent as required immutable `spec.parentRef` (`*APIHubPluginRef`), and removed `projectRef`, `location`, and singleton `resourceID`. Resolved all 5 entries for `APIHubStyleGuide` in `apis/apihub/judgement_queue.yaml`. Kept `ObservedState` commented out in `apihubstyleguide_types.go` because the proto has no output-only fields. Re-ran `apis/apihub/generate.sh` to regenerate deterministic identity (`apihubstyleguide_identity.generated.go`), deepcopy, and CRDs. Updated `alpha-missingfields.txt`.
- **Impact**: Clean single-parent hierarchy conforming to `IdentityV2`, `refs.Ref`, and `go/kcc-oneparent`. All apichecks, unit tests, and gcpurls tests pass.

### 2026-12-19 Greenfield Direct Controller, E2E Fixtures, and Fuzzer for APIHubStyleGuide
- **Context**: Greenfield Step 2 implementation of direct controller, round-trip fuzzer, and minimal/maximal E2E fixtures for APIHubStyleGuide.
- **Problem**:
  1. APIHubStyleGuide is a singleton resource under `plugins/{plugin}/styleGuide` (such as `plugins/standard-linter/styleGuide`). It is managed via `GetStyleGuide`, `UpdateStyleGuide`, and `GetStyleGuideContents`. GCP does not support a `DeleteStyleGuide` RPC or a separate `CreateStyleGuide` RPC (creation/updating is performed via `UpdateStyleGuide`).
  2. In the proto definition `google.cloud.apihub.v1.StyleGuide`, field `contents` is marked `INPUT_ONLY` and `GetStyleGuide` omits the contents. GCP provides a dedicated RPC `GetStyleGuideContents` to retrieve the contents. Because `contents` is `INPUT_ONLY`, standard `common.CompareGreenfieldSpec` automatically strips `contents` from comparison.
  3. Deletion is not supported by the GCP API for style guides.
- **Solution**:
  1. Generated `apihubstyleguide_controller.go` and `apihubstyleguide_fuzzer.generated.go` via one-shot `controllerbuilder generate-controller` and `generate-fuzzer` commands. Registered in `static_config.go` and marked with `registry.CannotBeDeleted()`.
  2. In `Find()`, called `GetStyleGuideContents` and attached the returned `*apihubpb.StyleGuideContents` to `styleguidepb.Contents`.
  3. In `Update()`, compared `a.desired.Spec.Contents` with `a.actual.Contents` using `bytes.Equal` on raw byte contents and comparing mimeType. Added `"contents"` to `updateMask` and added the diff to structured reporting when changed.
  4. Registered `APIHubStyleGuide` in `pkg/test/httplogreport/fixture/loader.go` as non-deletable (`IsNonDeletable`).
  5. Created `apihubstyleguide-minimal` and `apihubstyleguide-maximal` test fixtures targeting `standard-linter` plugin. Ran `hack/record-gcp` with `RECORD_AUDIT_PROBE=1` to record authentic golden HTTP logs, audit probes, and golden objects against real GCP.
- **Impact**: 100% field coverage in fixtures, clean 7/7 HTTP lifecycle validation, 0-diff re-reconciliation, and 100% round-trip fuzzing coverage passing for Spec.

### 2026-12-25 Greenfield Types Prepopulation for APIHubHostProjectRegistration
- **Context**: Greenfield Step 1a prepopulation of direct KRM types, identity, reference, CRD, and judgement queue for APIHubHostProjectRegistration (Issue #19746).
- **Proto Source**: `google.cloud.apihub.v1.HostProjectRegistration` in `google/cloud/apihub/v1/host_project_registration_service.proto`.
- **Non-Declarative Handling**: The GCP HostProjectRegistrationService provides `CreateHostProjectRegistration`, `GetHostProjectRegistration`, and `ListHostProjectRegistrations`, but lacks an `UpdateHostProjectRegistration` or `DeleteHostProjectRegistration` RPC. To allow scaffolding the resource, `--allow-non-declarative` was passed to `generate-types` in `apis/apihub/generate.sh`. APIHubHostProjectRegistration is already approved in `tests/apichecks/testdata/experimental_kinds.txt`.
- **Generation & Identity**: Configured `APIHubHostProjectRegistration:HostProjectRegistration` in `apis/apihub/generate.sh` for `generate-types` and `generate-identity`. Scaffolding generated `apihubhostprojectregistration_types.go`, identity, reference, deepcopy, CRD, and mapper functions. Added `APIHubHostProjectRegistration` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`. Open items recorded in `apis/apihub/judgement_queue.yaml` for Step 1b triage.

### 2026-12-25 Greenfield Types and Identity Finalization for APIHubHostProjectRegistration
- **Context**: Triaged `judgement_queue.yaml` and finalized KRM types and identity for APIHubHostProjectRegistration (Issue #19782).
- **Hierarchy & Parent**: APIHubHostProjectRegistration is a regional project-parented resource under `projects/{project}/locations/{location}/hostProjectRegistrations/{hostProjectRegistration}`. Inlined `*parent.ProjectAndLocationRef` in `APIHubHostProjectRegistrationSpec` to replace separate `projectRef` and `location`.
- **References**: Converted `spec.gcpProject` (`google.api.resource_reference` to `cloudresourcemanager.googleapis.com/Project`) to typed reference `spec.gcpProjectRef` (`*refsv1beta1.ProjectRef`).
- **Generation & Alignment**: Re-ran `apis/apihub/generate.sh` to update mappers, deepcopy, and CRDs. Triaged all 3 open entries in `apis/apihub/judgement_queue.yaml`. Re-recorded golden exceptions in `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`. All apichecks, unit tests, and identity conformance tests pass.

### 2026-12-25 Greenfield Mock-Only Controller, MockGCP, and Release for APIHubHostProjectRegistration
- **Context**: Greenfield Mock-Only controller, fuzzer, MockGCP service, E2E fixtures, and release for APIHubHostProjectRegistration (Issue #19787).
- **Controller & Fuzzer**: Generated `apihubhostprojectregistration_controller.go` and `apihubhostprojectregistration_fuzzer.generated.go` via one-shot controllerbuilder commands. Registered in `static_config.go` with `registry.CannotBeDeleted()`. Configured custom comparison normalization in `Update()` to account for GCP project ID vs project number returned by the API.
- **MockGCP Implementation**: Added `hostProjectRegistrationName` and `parseHostProjectRegistrationName` to `mockgcp/mockapihub/names.go`. Implemented `GetHostProjectRegistration`, `CreateHostProjectRegistration`, and `ListHostProjectRegistrations` in `mockgcp/mockapihub/apihubhostprojectregistration.go`, normalizing `gcpProject` to project numbers matching real GCP semantics. Registered the gRPC and HTTP handlers in `mockgcp/mockapihub/service.go`.
- **E2E Fixtures & Golden Outputs**: Created `apihubhostprojectregistration-minimal` and `apihubhostprojectregistration-maximal` test fixtures without redundant `spec.resourceID`. Recorded `_http_mock.log`, `_generated_object_*.golden.yaml`, and `_identities.yaml` hermetically via MockGCP. Zero real-GCP logs or audit probe logs were generated or committed.
- **Experimental Marking & Release**: Stamped `// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"` on `APIHubHostProjectRegistration` in `apihubhostprojectregistration_types.go` and regenerated CRDs. Verified parent hierarchy (`ProjectAndLocationRef`), passed all apichecks, and removed `APIHubHostProjectRegistration` from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.










