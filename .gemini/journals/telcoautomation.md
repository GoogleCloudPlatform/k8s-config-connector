### [2026-12-04] Prepopulate direct KRM types, identity, and judgement queue for TelcoAutomationEdgeSLM
- **Context**: Prepopulating TelcoAutomationEdgeSLM under `apis/telcoautomation/v1alpha1` (Step 1a).
- **Generation**: Added `TelcoAutomationEdgeSLM:EdgeSlm` to `generate-types` and `generate-identity` in `apis/telcoautomation/generate.sh`. Generated types, identity, reference, deepcopy, CRD, and mapper.
- **Identity & References**: Generated `telcoautomationedgeslm_identity.generated.go` and `telcoautomationedgeslm_reference.generated.go` with pattern `projects/{project}/locations/{location}/edgeSlms/{edge_slm}`. Conformance tests pass.
- **Release Bundle**: Updated `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` from `TelcoAutomationEdgeSlm` to `TelcoAutomationEdgeSLM` to align with the canonical acronym casing.
- **Judgement Queue**: Added 5 open items to `apis/telcoautomation/judgement_queue.yaml` (`untriaged-bulk-generation`, `identity-not-in-cai`, `verify-resource-docs-link`, `location-or-parent-ref`, and `authoritative-proto-reference`) for Step 1b triage.

### [2026-12-04] Triage judgement queue and finalize direct KRM types and identity for TelcoAutomationEdgeSLM
- **Context**: Greenfield Step 1b (`step/types-judgement`) for `TelcoAutomationEdgeSLM`.
- **Parent & Location**: Replaced `projectRef` and `location` with inlined `*parent.ProjectAndLocationRef` on `TelcoAutomationEdgeSLMSpec` (Case A regional project-parented resource).
- **References**: Converted `spec.orchestrationCluster` to `spec.orchestrationClusterRef (*TelcoAutomationOrchestrationClusterRef)`.
- **Labels**: Preserved `spec.labels` as required for greenfield direct resources where proto defines a `labels` field.
- **Identity & Docs**: Verified template `//telcoautomation.googleapis.com/projects/{project}/locations/{location}/edgeSlms/{edge_slm}` against proto; resolved unverified REST resource docs link since no public REST documentation page exists yet for edgeSlms while `service-docs` links to valid overview documentation.
- **Queue**: Resolved all 5 `judgement_queue.yaml` entries for `TelcoAutomationEdgeSLM`.

### [2026-12-04] Greenfield Step 2: Implement direct controller, fuzzer, and E2E fixtures for TelcoAutomationEdgeSLM
- **Context**: Greenfield Step 2 (`step/controller`) for `TelcoAutomationEdgeSLM` (`telcoautomation.cnrm.cloud.google.com/v1alpha1`).
- **Controller & Fuzzer**: Generated deterministic direct controller (`pkg/controller/direct/telcoautomation/telcoautomationedgeslm_controller.go`) and round-trip fuzzer (`pkg/controller/direct/telcoautomation/telcoautomationedgeslm_fuzzer.generated.go`) using `controllerbuilder` one-shot commands.
- **Registration**: Registered `TelcoAutomationEdgeSLM` with `ReconcilerTypeDirect` in `pkg/controller/resourceconfig/static_config.go`.
- **E2E Test Fixtures**: Added minimal and maximal test fixtures under `pkg/test/resourcefixture/testdata/basic/telcoautomation/v1alpha1/telcoautomationedgeslm/`. TelcoAutomationEdgeSLM has no Update RPC in its protobuf service definition, so `update.yaml` is omitted per skill guidelines.
- **API Allowlist Restriction**: `telcoautomation.googleapis.com` is a private preview / allowlist-restricted API that is not publicly available (`gcloud services list --available` omits it). Enabling it fails with `PERMISSION_DENIED` requiring `servicemanagement.services.bind`. Consequently, live GCP recording via `hack/record-gcp` encounters `403 SERVICE_DISABLED`. MockGCP emulation in Step 3 will provide hermetic testing.


