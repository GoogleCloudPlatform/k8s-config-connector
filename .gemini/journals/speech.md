### 2026-06-01 Support snake_case `display_name` in MockGCP CustomClass update
- **Context**: Implementing Phase 2 direct controller and E2E fixtures for `SpeechCustomClass` ([Issue #8909](https://github.com/GoogleCloudPlatform/k8s-config-connector/issues/8909)).
- **Problem**: The `SpeechCustomClass` direct controller sends update requests with path `display_name` in the field mask. However, the MockGCP implementation for `UpdateCustomClass` in `mockgcp/mockspeech/customclass.go` only handled `displayName` (camelCase) in its switch statement. This resulted in an error from the mock: `update_mask path "display_name" not valid for CustomClass update`.
- **Solution**: Updated the MockGCP switch case in `customclass.go` to handle both `"displayName"` and `"display_name"` as follows:
  ```go
  case "displayName", "display_name":
      obj.DisplayName = req.GetCustomClass().GetDisplayName()
      req.UpdateMask.Paths[i] = "display_name"
  ```
- **Impact**: Ensures that direct controllers sending snake_case update paths (as is standard in direct KCC controllers) are fully supported and correctly reconciled against MockGCP.

### 2026-12-10 Prepopulate direct KRM types, identity, and judgement queue for SpeechConfig
- **Context**: Prepopulating Step 1a direct KRM types, IdentityV2, references, and judgement queue for `SpeechConfig` backing proto `google.cloud.speech.v2.Config` (Issue #17590).
- **Details**:
  - `SpeechConfig` maps to GCP proto `google.cloud.speech.v2.Config` with resource URL format `projects/{project}/locations/{location}/config`.
  - Added `generate-types` (with `--prepopulate-resource` and `--include-skipped-output`) and `generate-identity` for `SpeechConfig:Config` in `apis/speech/generate.sh`.
  - Generated `speechconfig_types.go`, `speechconfig_identity.generated.go`, `speechconfig_reference.generated.go`, and conformance test `speechconfig_identity_generated_test.go` in `apis/speech/v1alpha1`.
  - Added `SpeechConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - `untriaged-bulk-generation` entry initialized in `apis/speech/judgement_queue.yaml` with `status: open`.

### 2026-12-10 Triage judgement queue and finalize direct KRM types for SpeechConfig
- **Context**: Greenfield Step 1b judgement queue triage and type finalization for `SpeechConfig` (Issue #17631).
- **Details**:
  - Inlined `parent.ProjectAndLocationRef` in `SpeechConfigSpec` replacing separate `ProjectRef` and `Location` fields.
  - Converted `kmsKeyName` from `*string` to `KMSKeyNameRef *kmsv1beta1.KMSCryptoKeyRef` (`json:"kmsKeyNameRef,omitempty"`).
  - Updated resource-docs URL in `speechconfig_types.go` to `https://cloud.google.com/speech-to-text/docs/reference/rest/v2/projects.locations.config`.
  - Confirmed singleton identity semantics: `projects/{project}/locations/{location}/config` with `GetConfig`/`UpdateConfig` operations implements `identity.IdentityV2`.
  - Resolved all entries in `apis/speech/judgement_queue.yaml` and marked `untriaged-bulk-generation` resolved (`edited`).
  - Regenerated mappers and CRDs via `./apis/speech/generate.sh` and updated golden exception `alpha-missingfields.txt`.

