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

