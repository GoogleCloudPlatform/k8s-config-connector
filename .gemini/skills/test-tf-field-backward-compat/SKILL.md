---
name: test-tf-field-backward-compat
description: Verify upgrade backward compatibility when adding new field(s) to a non-alpha KCC CRD (Terraform-, DCL-, or Direct-default) - run old controller + old CRD to create an existing resource, kill old controller, apply new CRD + start new controller, and assert zero Update/Patch GCP API requests during re-reconciliation.
---

# KCC Field Upgrade Backward-Compatibility Testing (Terraform / DCL / Direct)

Use this skill when adding new field(s) to an existing **non-alpha** (`v1beta1` or `v1`) KCC resource (whether its default controller is Terraform, DCL, or Direct). It proves that upgrading an existing cluster from the base branch's CRD + controller to the PR's CRD + controller does **NOT** trigger unexpected `Update` / `Patch` / `Put` / `Post` / `Delete` API calls or `ImmutableFieldsMutationError` against pre-existing resources that omit the newly added field(s).

---

## 1. Check Applicability (Non-Alpha CRDs Only)

Inspect `spec.versions[].name` in the resource's CRD file under `config/crds/resources/`:
- **Alpha-only (`v1alpha1` only, no `v1beta1` or `v1`)**: backward-compatibility upgrade testing is **not required**. Stop here and state that the CRD is alpha-only (in `kcc-tf-field`, make no commit — `no-change: ok` closes the step).
- **Non-alpha (`v1beta1` or `v1` present)**: proceed with all steps below.

---

## 2. Select an Existing Fixture (Without the New Field)

Choose a fixture under `pkg/test/resourcefixture/testdata/basic/<service>/<version>/<kind>/` whose `create.yaml`:
1. Represents a realistic pre-existing resource **WITHOUT** the newly added field(s) (prefer an existing minimal/basic fixture that already existed on `refs/factory/pr/base` / `master`), and
2. For the TF/DCL default controller pass (`--reconciler default`), does NOT force `alpha.cnrm.cloud.google.com/reconciler: direct` (so it reconciles via the Kind's actual `DefaultController`, reporting `reconciler=tf` or `reconciler=dcl`). For Direct-default kinds or the additional Direct pass on dual-controller TF/DCL kinds (`--reconciler direct`), `run.sh` injects `alpha.cnrm.cloud.google.com/reconciler: direct` on the target Kind automatically and asserts `reconciler == "direct"`.

If the Kind has no separate fixture without the new field (for example, the PR extended the only existing fixture in-place), copy that fixture to a temporary directory outside git (e.g. `/tmp/compat-fixture-<kind>`) and remove ONLY the newly added field(s) from `create.yaml` (and revert any changes required exclusively by the new field).

---

## 3. Run the Backward-Compatibility Upgrade Harness

Use `hack/tf-compat-test/run.sh`, which deterministically runs:
1. Persistent `envtest-server` with base-branch CRDs,
2. `old-kcc-runner` (compiled from base branch) applying the fixture without the new field until `Ready=True`,
3. Stopping `old-kcc-runner`,
4. Applying the PR's new CRD(s) (`kubectl apply --server-side --force-conflicts`),
5. Starting `new-kcc-runner` (compiled from `HEAD`) with full HTTP/gRPC traffic recording,
6. Triggering re-reconciliation via a no-op annotation and waiting for `Ready=True`,
7. Asserting `read_count >= 1` and **`mutation_count == 0`** before cleaning up all KRM/GCP resources.

### Authoritative Run (Real GCP — MANDATORY)

Run against **real GCP** (`--target real`, default) so real server-populated defaults on existing resources are exercised and the `COMPAT_UPGRADE_VERIFIED` audit marker is written to Cloud Logging (`kcc-e2e-actuation-audit`):

```bash
hack/tf-compat-test/run.sh \
  --kind <Kind> \
  --fixture <path/to/fixture-without-new-field> \
  --reconciler <direct|default> \
  --target real
```
*(Pass `--reconciler direct` when `DefaultController` is `k8s.ReconcilerTypeDirect` so `run.sh` explicitly asserts `reconciler == "direct"`, and `--reconciler default` when `DefaultController` is `Terraform` or `DCL`.)*

> [!TIP]
> **Fast local iteration with MockGCP (optional):** If MockGCP supports the resource and you are iterating on a diff fix, you can run `--target mock` first for a fast (<1 minute) feedback loop:
> ```bash
> hack/tf-compat-test/run.sh \
>   --kind <Kind> \
>   --fixture <path/to/fixture-without-new-field> \
>   --target mock
> ```
> You **MUST** still run `--target real` before completing verification; MockGCP alone can miss server-populated default values returned by real GCP.

### Dual-Controller Resources: Direct Reconciler Upgrade Run (`--reconciler direct`)

If `pkg/controller/resourceconfig/static_config.go` lists `k8s.ReconcilerTypeDirect` in `SupportedControllers` alongside `DefaultController: k8s.ReconcilerTypeTerraform` or `k8s.ReconcilerTypeDCL` (dual-controller resource), ALSO run the upgrade test against the Direct opt-in path (executed by `step/tf-field-direct` / `verify-direct` in `kcc-tf-field`):

```bash
hack/tf-compat-test/run.sh \
  --kind <Kind> \
  --fixture <path/to/fixture-without-new-field> \
  --reconciler direct \
  --target real
```

`--reconciler direct`:
1. Injects `alpha.cnrm.cloud.google.com/reconciler: direct` onto the target Kind in the rendered `create.yaml` (without modifying dependency objects or committed fixture files),
2. Asserts that `new-kcc-runner`'s Phase 2 `reconcile_end` event actually ran with `reconciler == "direct"` (exiting non-zero if it fell back to Terraform or DCL), and
3. Records `reconciler: "direct"` in `REPORT.md` and the `COMPAT_UPGRADE_VERIFIED` Cloud Logging marker.

### Optional: Verify `state-into-spec: merge`

By default, `kcc-runner` uses `StateIntoSpecDefaultValueV1Beta1` (`absent`). If the resource or new field interacts with legacy `state-into-spec: merge` clusters (where GCP defaults are merged back into `spec`), also test with `--state-into-spec merge`:

```bash
hack/tf-compat-test/run.sh \
  --kind <Kind> \
  --fixture <path/to/fixture-without-new-field> \
  --target real \
  --state-into-spec merge
```

---

## 4. Diagnosing & Fixing Failures

If `hack/tf-compat-test/run.sh` fails, inspect the receipts in `artifactz/tf-compat/<Kind>/<timestamp>/`:
- `REPORT.md` and `phase2-upgrade-http.jsonl` — shows the exact offending `PATCH`/`PUT`/`POST` call.
- `new-manager.log` — shows the TF diff or `ImmutableFieldsMutationError` details.
- `k8s/phase1-object.yaml` vs `k8s/phase2-object.yaml` — shows how KRM spec/status changed on upgrade.

Common root causes and fixes:
1. **Unintended `Default:` in TF schema (or missing DCL `ServerDefault: true` / Direct server-default handling)**: Remove `Default:` on the new optional TF field (or mark it `Optional: true, Computed: true`), set `ServerDefault: true` + `x-dcl-server-default: true` on server-defaulted DCL fields, or normalize server-populated defaults in Direct controllers (`ApplyServerSideDefaults` / `CompareBrownfieldSpec` / `CompareSpecifiedSpec`) so omitting the field in existing specs does not produce a diff.
2. **Empty nested block/struct flattened as `[{}]` or non-empty struct instead of `nil` / `Empty*`**: Update the TF flattener to return `nil` (or `[]map[string]interface{}{}`), ensure DCL `flatten*` / `canonicalize*` returns `Empty<Nested>` / `nil`, or ensure Direct `ToProto`/`FromProto` mappers do not emit non-nil empty sub-messages when all subfields are unset.
3. **Flattener/Expander, DCL `unstructured`, or Direct proto3 comparison mismatch**: Ensure TF flatteners, DCL `ToUnstructured`/`FromUnstructured` + `canonicalize*`, or Direct `Update()` comparisons handle proto3 `nil` vs zero values (`bool` / `int` / `string` / `*_UNSPECIFIED`), enum casing, and canonical resource URLs (`projectRef`, network URIs, `resourceReferences` / `x-dcl-references`) consistently without comparing unmasked output-only fields.
4. **CRD/ServiceMapping/DCL embedded schema mismatch**: Ensure the KRM camelCase field path / `resourceReferences` key matches the TF snake_case path (or for DCL, regenerate `pkg/dcl/schema/embed/dcl_assets_vfsdata.go` with `make generate-including-dcl`) so unmanaged live fields are preserved cleanly.

> [!IMPORTANT]
> **Do NOT modify test harness files**: Never modify files under `hack/tf-compat-test/` (e.g. `envtest-server/main.go`, `kcc-runner/main.go`, `run.sh`) in resource PRs. If the test harness itself exhibits an issue, report it for separate resolution; modifying the harness to mask failures is strictly prohibited.

**If you make any code/schema fix**:
1. Re-run `make generate-including-dcl` (for DCL), `make manifests` / `dev/tasks/generate-types-and-mappers`, `make resource-docs`, and `dev/ci/presubmits/validate-generated-files`.
2. Re-record the real-GCP E2E fixtures (`RECORD_AUDIT_PROBE=1 hack/record-gcp ...`) and re-run `hack/compare-mock` and `dev/ci/presubmits/tests-e2e-fixtures-suite <service>` so `_http.log` stays fresher than all controller/provider commits!
3. Re-run `hack/tf-compat-test/run.sh --target real` to confirm `verdict=PASS` (`reads >= 1`, `mutations = 0`) on the final code!
4. Commit the fixes (never commit anything under `artifactz/`).

---

## 5. Reporting Results

In the PR description or comment, include a `### Backward Compatibility Verification` section quoting from `REPORT.md`:
- Kind, CRD version(s), reconciler (`tf`, `dcl`, or `direct`), and fixture tested
- Target (`real`), GCP project ID, base SHA, and head SHA
- Phase 2 UTC window (`phase2Start` .. `phase2End`)
- Verdict (`PASS`: `reads=N`, `mutations=0`), confirmation that `COMPAT_UPGRADE_VERIFIED` audit marker was emitted, and any fixes made if an initial run failed.
