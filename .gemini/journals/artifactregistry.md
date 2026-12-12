### [2026-05-12] VPCSCConfig requires manual Enum field addition in KRM Spec
- **Context**: Implementing direct controller for `ArtifactRegistryVPCSCConfig:VPCSCConfig`.
- **Problem**: The `VPCSCConfig` proto contains only one configurable field `VpcscPolicy`, which is an enum. `generate-types` skips adding it to the KRM `Spec` struct in `vpcscconfig_types.go`.
- **Solution**: Manually added `VpcscPolicy *string` to the `ArtifactRegistryVPCSCConfigSpec` struct and ran `generate-mapper` again. The mapper generator then correctly identified it and generated `direct.Enum_FromProto` / `direct.Enum_ToProto` logic in `mapper.generated.go`.
- **Impact**: When scaffolding new resources with enum-only fields or where `generate-types` skips enums, developers must manually declare them in `_types.go` before generating mappers.

### [2026-10-27] ArtifactRegistryRule repository rules and CEL expression support
- **Context**: Implementing direct controller, E2E fixtures, and fuzzer for `ArtifactRegistryRule:Rule` (`artifactregistry.cnrm.cloud.google.com/v1alpha1`).
- **Problem**: `Rule` resources represent repository-level or package-level download policies under an `ArtifactRegistryRepository`. The resource schema uses nested `google.type.Expr` for conditions along with enum fields (`action`, `operation`) and packageID.
- **Solution**: The rule condition CEL expression, title, description, location, action, operation, and packageID are fully supported and round-tripped by GCP Artifact Registry v1 API without field loss on create or update. The controller operates via unary RPCs (`CreateRule`, `UpdateRule`, `DeleteRule`) rather than LROs.
- **Impact**: Subsequent steps (MockGCP implementation and promotion) can reference the recorded golden fixtures covering both minimal and maximal configurations with all CEL condition fields.

### [2026-10-29] MockGCP ArtifactRegistryRule implementation and test harness registration
- **Context**: Implementing MockGCP support for `ArtifactRegistryRule` (Step 3).
- **Problem**: `ArtifactRegistryRule` uses unary RPCs (`CreateRule`, `GetRule`, `UpdateRule`, `DeleteRule`, `ListRules`) on `ArtifactRegistryServer`. When running E2E mock tests, `ArtifactRegistryRule` was initially skipped by `harness.go` because its GroupKind was not registered in `MaybeSkip`.
- **Solution**: Implemented unary CRUD methods in `mockartifactregistry/artifactregistryrule.go`, supported `ruleName` parsing in `mockartifactregistry/names.go`, cleaned up child rules on `DeleteRepository`, and registered `schema.GroupKind{Group: "artifactregistry.cnrm.cloud.google.com", Kind: "ArtifactRegistryRule"}` in `config/tests/samples/create/harness.go`.
- **Impact**: Fixture tests for `ArtifactRegistryRule` can now run hermetically in MockGCP during CI presubmit.

### [2026-12-08] Prepopulated direct KRM types, identity, and judgement queue for ArtifactRegistryProjectSettings
- **Context**: Prepopulating direct KRM types, identity, and judgement queue for `ArtifactRegistryProjectSettings:ProjectSettings` (`artifactregistry.cnrm.cloud.google.com/v1alpha1`).
- **Details**: `ProjectSettings` is a project-scoped singleton resource with URL pattern `projects/{project}/projectSettings`. Because its Kind name ends in "Settings" rather than the singular "Setting", `kind_name_violations.txt` records an exception for `TestKindNamesFollowServicePrefixes`.
- **Impact**: Step 1a mechanical prepopulation complete with open entries in `judgement_queue.yaml` for Step 1b triage.

### [2026-12-08] Triaged judgement queue and finalized direct KRM types for ArtifactRegistryProjectSettings
- **Context**: Greenfield Step 1b (types judgement) for `ArtifactRegistryProjectSettings:ProjectSettings`.
- **Details**: `ArtifactRegistryProjectSettings` is a singleton resource directly under `projects/{project}` without a sub-resource ID placeholder. The proto defines no output-only fields (`ObservedState` commented out). `ResourceID` was removed from `Spec` as it is not applicable for this singleton resource. The REST resource doc link was updated to `https://cloud.google.com/artifact-registry/docs/reference/rest/v1/ProjectSettings`. All `judgement_queue.yaml` entries were triaged and resolved.
- **Impact**: KRM types, CRD schema, identity, and reference definitions are finalized for controller implementation in Step 2.

### [2026-12-08] Direct controller, E2E fixtures, and fuzzer for ArtifactRegistryProjectSettings
- **Context**: Greenfield Step 2 (controller, fuzzer, and real-GCP E2E fixtures) for `ArtifactRegistryProjectSettings:ProjectSettings`.
- **Details**:
  - `ProjectSettings` is a project-level singleton with `GetProjectSettings` and `UpdateProjectSettings` RPCs (no GCP Create or Delete RPC). `Find()` retrieves existing settings, `Create()` safely detects existing settings or creates them via `UpdateProjectSettings`, and `Delete()` acknowledges deletion is unsupported and removes finalizers.
  - Registered `ArtifactRegistryProjectSettings` in `pkg/test/httplogreport/fixture/loader.go` under non-deletable kinds so HTTP log validation check V4 recognizes it requires no DELETE RPC.
  - In real GCP, legacy repository redirection from `gcr.io` is permanently enabled and frozen following Container Registry shutdown; updating `legacyRedirectionState` to any other state is rejected by GCP with `400: This field can no longer be updated: all gcr.io urls use Artifact Registry.`.
  - `pullPercent` is only retained on GCP during partial redirection. Added `normalizeProjectSettings` to zero out `PullPercent` when `legacyRedirectionState != REDIRECTION_FROM_GCR_IO_PARTIAL_AND_COPYING`, preventing infinite reconciliation loops.
  - Minimal and maximal E2E fixtures were recorded against real GCP project `cnrm-barni-4` with authentic golden logs (`_http.log`, `_audit_probe.log`, golden objects, and CAIS identities), passing all 7 validation checks (V1-V7).
- **Impact**: Controller, mappers, fuzzer, and verified golden fixtures are ready for MockGCP implementation in Step 3.

### [2026-12-11] Triaged judgement queue and finalized direct KRM types for ArtifactRegistryAttachment
- **Context**: Greenfield Step 1b (types judgement) for `ArtifactRegistryAttachment:Attachment` (`artifactregistry.cnrm.cloud.google.com/v1alpha1`).
- **Details**:
  - `Attachment` is a child resource under `projects/{project}/locations/{location}/repositories/{repository}/attachments/{attachment}`.
  - Per `go/kcc-oneparent` (Case B), replaced `ProjectRef` and `Location` in `ArtifactRegistryAttachmentSpec` with `ParentRef *v1beta1.ArtifactRegistryRepositoryRef` (`json:"parentRef"`), marked `+required` and immutable.
  - `files` (`authoritative-proto-reference`) refers to data-plane artifact file objects (`projects/{project}/locations/{location}/repositories/{repository}/files/{file}`) uploaded within the repository, which are not managed by KCC. Marked `status: resolved`, `resolution: not-applicable`.
  - Regenerated identity, controller, fuzzer, CRD, and updated `alpha-missingfields.txt` golden exception list.
  - Verified with `go test` across `apis/artifactregistry/...`, `pkg/controller/direct/artifactregistry/...`, fuzzer, and `tests/apichecks/...`.
- **Impact**: KRM types, CRD, and identity are finalized for `ArtifactRegistryAttachment`.

### [2026-12-11] Greenfield Step 2: Direct controller, E2E fixtures, and fuzzer for ArtifactRegistryAttachment
- **Context**: Greenfield Step 2 (controller, fuzzer, and real-GCP E2E fixtures) for `ArtifactRegistryAttachment:Attachment` (`artifactregistry.cnrm.cloud.google.com/v1alpha1`).
- **Details**:
  - `ArtifactRegistryAttachment` represents metadata attachments (such as SBOMs or vulnerability attestations) associated with package versions in Artifact Registry.
  - Controller CRUD operates via `CreateAttachment` LRO, `GetAttachment` unary RPC, and `DeleteAttachment` LRO. The resource is immutable in GCP (PATCH is not supported by the API; `Update` verifies immutability via `common.CompareGreenfieldSpec`).
  - In `Export()`, updated `u.SetName(a.id.Attachment)` to set the leaf resource ID instead of the full resource path string, and populated `obj.Spec.ParentRef = &v1beta1.ArtifactRegistryRepositoryRef{External: a.id.ParentString()}` so exported resources include the required parent reference.
  - Created minimal (`target`, `type`, `files`) and maximal (`attachmentNamespace`, `annotations`) test fixtures under `pkg/test/resourcefixture/testdata/basic/artifactregistry/v1alpha1/artifactregistryattachment/`.
  - Recorded live GCP execution against project `cnrm-barni-4` with `RECORD_AUDIT_PROBE=1 ./hack/record-gcp`. Both minimal and maximal fixtures passed all 7 automated lifecycle validation checks (V1-V7) with authentic `_http.log`, `_audit_probe.log`, and golden objects. Generated `_http_mock.log` baseline for Step 3 MockGCP alignment.
  - Mapper and round-trip fuzz tests passed (`FOCUS=ArtifactRegistryAttachment go test ./pkg/fuzztesting/fuzztests -run TestFocusedMappers`).
- **Impact**: Controller, fuzzer, and verified golden fixtures are ready for Step 3 MockGCP implementation.

### [2026-12-11] Direct controller, E2E fixtures, and fuzzer for ArtifactRegistryVPCSCConfig
- **Context**: Greenfield Step 2 (direct controller, fuzzer, and E2E fixtures) for `ArtifactRegistryVPCSCConfig:VPCSCConfig` (#17777).
- **Details**:
  - `VPCSCConfig` is a project/location singleton resource with unary `GetVPCSCConfig` and `UpdateVPCSCConfig` RPCs (no GCP Create or Delete RPC).
  - Aligned direct controller `artifactregistryvpcscconfig_controller.go` to Greenfield invariants: `common.NormalizeGreenfieldReferences` in `AdapterForObject`, singleton reconciliation in `Create` and `Update` via `common.CompareGreenfieldSpec` and `structuredreporting.ReportDiff`, and no-op `Delete` acknowledging deletion is unsupported on GCP and removing finalizers cleanly.
  - Generated round-trip fuzzer `artifactregistryvpcscconfig_fuzzer.generated.go` via `controllerbuilder generate-fuzzer --prepopulate-resource`, passing 200-seed round-trip fuzz testing.
  - Registered `ArtifactRegistryVPCSCConfig` in `pkg/test/httplogreport/fixture/loader.go` and `loader_test.go` under non-deletable kinds.
  - Created minimal and maximal E2E fixtures covering `projectRef`, `location`, and `vpcscPolicy` create/update lifecycles, and updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - In real GCP, `GetVPCSCConfig` / `UpdateVPCSCConfig` requires organization-level access policy read permissions (`accesscontextmanager.accessPolicies.list` on `organizations/<orgID>`) because the Artifact Registry service queries Access Context Manager to determine whether the project is within a VPC Service Controls perimeter.
- **Impact**: Controller, fuzzer, and fixtures are verified and ready for MockGCP implementation in Step 3.






