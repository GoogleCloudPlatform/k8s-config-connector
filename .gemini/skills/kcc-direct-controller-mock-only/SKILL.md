---
name: kcc-direct-controller-mock-only
description: Implement the direct controller, round-trip fuzzer, MockGCP service, mock-only E2E fixtures (_http_mock.log only — no real-GCP recording), and BLOCKED_KINDS release for an approved mock-only KCC greenfield resource Kind.
---

# KCC Direct Controller & MockGCP Implementer (Mock-Only Greenfield)

Use this skill ONLY for the `controller-mockgcp` step of `.agents/graphs/kcc-greenfield-mock-only.yaml`, where real-GCP recording has been explicitly waived (for example, resources requiring dedicated bare-metal hardware, external OCI/partner tenancies, paid SLAs, uncancellable commitments, or throwaway billing projects).

> [!CAUTION]
> **DO NOT run `hack/record-gcp` or call live GCP APIs.**
> - Never commit `_http.log`, `_http_report.md`, or `_audit_probe.log` for a mock-only resource.
> - **NEVER copy `_http_mock.log` to `_http.log`** (`TestRealHTTPLogsDoNotContainMockGCP` explicitly fails if `_http.log` contains `(mockgcp)`).
> - Never create standalone unit test files (`*_test.go`) under `pkg/controller/direct/<service>/` or `mockgcp/mock<service>/`. Controllers are verified via centralized fuzzers (`TestFocusedMappers`) and E2E fixtures (`tests-e2e-fixtures-suite`).

---

## Step 1: Verify Preconditions & Autogenerate Controller + Fuzzer

1. **Verify Allowlist & Step 1b (`types-judgement`) Preconditions**:
   - Confirm `<Kind>` is listed in `tests/apichecks/testdata/experimental_kinds.txt` and its CRD is `v1alpha1`-only (no `v1beta1` or `v1` version). If NOT listed, stop and report that `<Kind>` must be approved in `tests/apichecks/testdata/experimental_kinds.txt` first.
   - Confirm `apis/<service>/v1alpha1/<kind_lower>_types.go` exists and `apis/<service>/judgement_queue.yaml` has zero `status: open` entries for `<Kind>`.

2. **One-Shot Controller & Fuzzer Generation** (exact same standards as `.gemini/skills/kcc-direct-controller-logic-greenfield-implementer/generated/SKILL.md`):
   - Run `controllerbuilder generate-controller --prepopulate-resource` and `controllerbuilder generate-fuzzer --prepopulate-resource` once from the CLI.
   - **Never** add `generate-controller` or `generate-fuzzer` to `apis/<service>/generate.sh`.
   - Register the controller package in `pkg/controller/direct/register/register.go` and add `<Kind>` with `DefaultController: k8s.ReconcilerTypeDirect` in `pkg/controller/resourceconfig/static_config.go`.

3. **Verify the 5 Canonical Greenfield Controller Standards**:
   1. **GAPIC REST Client (`New<Service>RESTClient`)** with `m.config.RESTClientOptions()` (falling back to `New<Service>Client` with `m.config.GRPCClientOptions()` only if the Go client library has no REST client).
   2. **`common.NormalizeGreenfieldReferences(ctx, reader, obj, nil)`** called first in `AdapterForObject`.
   3. **`IdentityV2` (`obj.GetIdentity`) or `ServerGeneratedIdentity`** handled cleanly in `AdapterForObject`, `Create`, and `setStatus`.
   4. **`common.CompareSpecifiedSpec(ctx, &a.desired.Spec, a.actual, krm.<Kind>Spec_FromProto, krm.<Kind>Spec_ToProto)`** (or `common.CompareSpecifiedSpecAndLabels(...)` when reconciling top-level proto `labels` via `metadata.labels`) used in `Update`. Inspect `diffRes` (`*common.SpecDiffResult`), check `diffRes.Empty()`, set `diffRes.Diff.Object = updateOp.GetUnstructured()`, call `structuredreporting.ReportDiff(ctx, diffRes.Diff)`, and pass `diffRes.FieldMask` and `diffRes.MergedDesired` (or unmerged desired) to the update request. See `.gemini/skills/kcc-direct-proto-comparison/SKILL.md`.
   5. **LRO waiting (`op.Wait(ctx)`), post-LRO `Get`, and mandatory `setStatus`** setting `status.ObservedState` and `status.ExternalRef = direct.LazyPtr(...)` on every `Create` and `Update` path (including no-op / no-diff updates when `diffRes.Empty()` and immutable resources). Never return early with `return nil` without calling `setStatus`, ensuring acquired or pre-existing resources have their status fully populated.

4. **Verify Compilation & 200-Seed Round-Trip Fuzzing**:
   ```bash
   go test ./pkg/controller/direct/<service>/...
   FOCUS=<Kind> go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers
   go test -v ./tests/apichecks -run "TestGenerateScripts|TestDirectResourceFileNaming|TestDirectControllersSetExternalRef"
   ```

---

## Step 2: Create Minimal and Maximal E2E Fixtures

Create fixture directories under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind_lower>/`:

1. **`<kind_lower>-minimal/`**:
   - `create.yaml`: Bare minimum required Spec fields (use `${uniqueId}` and `${projectId}` as appropriate; omit `spec.resourceID` when identical to `metadata.name`).
   - `update.yaml`: Modify mutable Spec fields (MANDATORY if the resource has mutable fields; omit or exempt in `pkg/test/resourcefixture/resourcefixture_test.go` only if the API has no Update RPC or zero mutable fields).
   - `dependencies.yaml`: All referenced KCC resources (for child resources, create the parent resource unless its reference type is external-only).
2. **`<kind_lower>-maximal/`**:
   - `create.yaml`: Cover **every** supported Spec field (removing `<Kind>` entries from `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` if present).
   - `update.yaml`: Modify all mutable Spec fields.
   - `dependencies.yaml`: All referenced KCC resources.
3. **Parent fields**: Match `<Kind>Spec` verbatim (`spec.parentRef` for child resources; `projectRef`/`folderRef`/`organizationRef` + `location` for top-level resources). Never change parent fields in `update.yaml`.

---

## Step 3: Implement MockGCP Strictly from Upstream Proto & Docs

1. **Study the authoritative upstream protobuf definition** (under `.build/third_party/googleapis` or the vendored Go SDK `pb` package) for `<Kind>`:
   - Exact HTTP/gRPC paths, query parameters (`<resource>_id`, `update_mask`, `request_id`), LRO response/metadata types, server-populated output-only fields (`name`, `uid`, `create_time`, `update_time`, `state`, `etag`), and delete semantics (hard delete, soft delete, or no-op/reset for singletons).
2. **Add or extend `mockgcp/mock<service>/`**:
   - Follow `mockgcp/GEMINI.md` and `mockgcp/README.md`.
   - Implement Create, Get, Update (honoring `update_mask` when applicable), Delete, and List (if needed) accurately in `mockgcp/mock<service>/<kind_lower>.go`.
   - Ensure the mock actually enforces field persistence, `update_mask`, state transitions, and NotFound after Delete — do **not** return hardcoded canned stubs.
   - Register new mock services in `mockgcp/register.go` and enable `<Kind>` in `config/tests/samples/create/harness.go` if required.
   - Check `git diff mockgcp/go.mod` to ensure no unrelated bumps or `replace` directives.
3. **Remove from Ratcheting Exclusions (MANDATORY)**:
   - Check `tests/e2e/ratcheting.go` (`ShouldTestRereconiliation`) and ensure `<Kind>` is NOT excluded so re-reconciliation runs during E2E testing.

---

## Step 4: Record Mock-Only Golden Files & Run Presubmits

1. **Generate mock golden files (`_http_mock.log`, `_generated_object_*.golden.yaml`, `_identities.yaml`)**:
   ```bash
   E2E_KUBE_TARGET=envtest \
   E2E_GCP_TARGET=mock \
   GOLDEN_REQUEST_CHECKS=1 \
   GOLDEN_OBJECT_CHECKS=1 \
   WRITE_GOLDEN_OUTPUT=1 \
   RUN_E2E=1 \
   go test -v ./tests/e2e -run "TestAllInSeries/fixtures/<kind_lower>-(minimal|maximal)$"
   ```
   Verify that:
   - Every fixture directory contains `_http_mock.log` and `_generated_object_*.golden.yaml` ending with `status: "True"`, `reason: UpToDate`, `type: Ready`, and a populated `status.externalRef`.
   - **Zero** `_http.log`, `_http_report.md`, or `_audit_probe.log` files were created.
2. **Run full verification presubmits**:
   ```bash
   ./dev/ci/presubmits/tests-e2e-fixtures-suite <service>
   go test -v ./pkg/test/resourcefixture/...
   go test -v ./tests/apichecks/... -run "TestCRDFieldPresenceInTestsForAlpha|TestGenerateScripts|TestDirectResourceFileNaming|TestDirectControllersSetExternalRef|TestExperimentalCRDs"
   scripts/validate-prereqs.sh
   ```
   Confirm re-reconciliation passes with zero spurious updates and `git status` is clean of untracked artifacts (`artifactz/`, etc.).

---

## Step 5: Stamp Experimental CRD Label, Verify Parent Fields, Release (`BLOCKED_KINDS`), and Release Note

1. **Stamp the experimental CRD label (MANDATORY)**:
   - Add `// +kubebuilder:metadata:labels="cnrm.cloud.google.com/experimental=true"` on `type <Kind> struct` in `apis/<service>/v1alpha1/<kind_lower>_types.go`.
   - Regenerate CRDs via `./dev/tasks/generate-crds` and verify the generated CRD under `config/crds/resources/` carries `cnrm.cloud.google.com/experimental: "true"` and has only `v1alpha1`.
   - Verify `go test -v ./tests/apichecks -run TestExperimentalCRDs` passes.
2. **Parent fields check**: Follow *Parent fields* in `.gemini/skills/kcc-greenfield-release/SKILL.md` — if `<Kind>` is a child resource, confirm `<Kind>Spec` has exactly one hierarchy field, a required `spec.parentRef`, and no `projectRef`, `folderRef`, `organizationRef`, `location`, `region`, or `zone`. If it fails, stop and report the mismatch instead of removing `<Kind>` from `BLOCKED_KINDS`.
3. **Remove from `BLOCKED_KINDS`**: Remove only `"<Kind>"` from `BLOCKED_KINDS=( ... )` in `dev/tasks/build-release-bundle`.
4. **Experimental release note**: Include the following release-note block in the PR description:
   ```release-note
   New Alpha Resources (Direct Reconciler, Experimental): `<Kind>`
   ```
