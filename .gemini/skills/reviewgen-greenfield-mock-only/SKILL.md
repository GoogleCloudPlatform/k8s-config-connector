---
name: reviewgen-greenfield-mock-only
description: Review guide for KCC Greenfield Mock-Only PRs (direct controller, fuzzer, MockGCP service, mock-only E2E fixtures, and BLOCKED_KINDS release without real-GCP recording).
---

# Review Guide for KCC Greenfield Mock-Only PRs

Use this guide when reviewing a PR from `.agents/graphs/kcc-greenfield-mock-only.yaml` (labelled `greenfield` and `mock-only`, covering `step/controller`, `step/mockgcp`, and/or `step/release`).

Real-GCP recording (`_http.log`, `_audit_probe.log`) is **intentionally waived** for these PRs. Do NOT fail the PR for lacking `_http.log` or `_audit_probe.log`; instead, enforce strict controller, fuzzer, MockGCP fidelity, re-reconciliation, and release hygiene.

---

## 1. Allowlist, Post-Judgement, Generation & Registration
- Confirm `<Kind>` is listed in `tests/apichecks/testdata/experimental_kinds.txt` and its CRD is `v1alpha1`-only.
- Confirm `apis/<service>/judgement_queue.yaml` has no open entries for `<Kind>`.
- Confirm `apis/<service>/generate.sh` does **NOT** invoke `generate-controller` or `generate-fuzzer` for `<Kind>`.
- Confirm `<Kind>` is registered in `pkg/controller/direct/register/register.go` and `pkg/controller/resourceconfig/static_config.go` (`DefaultController: k8s.ReconcilerTypeDirect`).
- Confirm no standalone unit tests (`*_test.go`) were added under `pkg/controller/direct/<service>/` or `mockgcp/mock<service>/`.
- Confirm `go.mod` and `mockgcp/go.mod` contain no unrelated dependency changes or `replace` directives.

## 2. Canonical Direct Controller & Fuzzer Standards
- **Client**: GAPIC REST client (`New<Service>RESTClient` + `RESTClientOptions()`), falling back to gRPC only when REST is unavailable in the Go SDK.
- **References & Identity**: `common.NormalizeGreenfieldReferences` called first in `AdapterForObject`; `IdentityV2` or `ServerGeneratedIdentity` used cleanly (never `cnrm.cloud.google.com/project-id` annotation, `refs.ResolveProjectID`, or `refs.GetLocation`).
- **Update diffing**: `common.CompareSpecifiedSpec` (or `CompareSpecifiedSpecAndLabels`) with `diffRes` (`*common.SpecDiffResult`), `diffRes.Empty()`, `diffRes.Diff.Object = updateOp.GetUnstructured()`, and `structuredreporting.ReportDiff(ctx, diffRes.Diff)`.
- **LRO & Status**: `op.Wait(ctx)` on all LROs; `setStatus` writes full status (`status.ObservedState`, `status.ExternalRef`) on every `Create` and `Update` path (including no-op / no-diff updates when `diffRes.Empty()`). Never return early with `return nil` without updating status.
- **Fuzzer**: `<kind_lower>_fuzzer.generated.go` registered via `init()` and passes `TestFocusedMappers`.

## 3. MockGCP Fidelity & Mock-Only Fixtures
- **MockGCP matches upstream proto**: Verify HTTP/gRPC endpoints, `update_mask` handling, LRO metadata/response types, server-generated fields, and delete behavior match the upstream protobuf definition (no hardcoded no-op stubs that ignore request fields).
- **Fixture coverage**: Minimal and maximal fixtures exist under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind_lower>/`, covering all spec fields (`alpha-missingfields.txt` cleaned up), with `update.yaml` for mutable kinds, `dependencies.yaml` for referenced resources, and no redundant `spec.resourceID` matching `metadata.name`.
- **Mock-only log hygiene**:
  - Every fixture has `_http_mock.log` and `_generated_object_*.golden.yaml` ending in `Ready: True` / `UpToDate` with populated `status.externalRef`.
  - **CRITICAL**: Neither `_http.log` nor `_audit_probe.log` may be committed (and `_http_mock.log` must never be copied to `_http.log`).
- **Re-reconciliation**: `<Kind>` is NOT excluded in `tests/e2e/ratcheting.go` (`ShouldTestRereconiliation`), and mock E2E tests pass re-reconciliation without spurious updates.
- **Normalizer hygiene**: No overly broad normalizers added to `mockgcp/mock_http_roundtrip.go` or `tests/e2e/normalize.go` that mask real bugs.

## 4. Release Checks
- **Experimental CRD label**: Confirm `type <Kind> struct` carries `// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"`, the regenerated CRD under `config/crds/resources/` has `cnrm.cloud.google.com/experimental: "true"` and is `v1alpha1`-only, and `TestExperimentalCRDs` passes.
- **Parent fields**: Follow *Parent fields* in `.gemini/skills/kcc-greenfield-release/SKILL.md` — if `<Kind>` is a child resource, `<Kind>Spec` must have exactly one hierarchy field (required `spec.parentRef`) and no `projectRef`/`folderRef`/`organizationRef`/`location`/`region`/`zone`.
- **`BLOCKED_KINDS`**: Only `"<Kind>"` is removed from `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- **Release note**: PR body contains ``New Alpha Resources (Direct Reconciler, Experimental): `<Kind>` ``.

---

# Review Comment Template

```markdown
### KCC Greenfield Mock-Only Auto-Review Results
* **Generation, Registration & Hygiene**: [Pass/Fail]
* **Canonical Direct Controller & Fuzzer**: [Pass/Fail]
* **MockGCP Fidelity & Re-reconciliation**: [Pass/Fail]
* **Mock-Only Fixtures (`_http_mock.log`, no `_http.log`)**: [Pass/Fail]
* **Release Readiness (`experimental` CRD Label, `parentRef`, `BLOCKED_KINDS`, Experimental Release Note)**: [Pass/Fail]

#### Detailed Findings / Actions Required:
1. [Specify file, line number, and exact issue]
```
