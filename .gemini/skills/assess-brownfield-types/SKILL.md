---
name: assess-brownfield-types
description: Assess a KCC Brownfield Group 1 PR (step/types, step/identity, step/fuzzer - standalone or grouped) on strict CRD schema parity, identity/reference conventions, and round-trip fuzzer quality, and grade it good, fair or poor.
---

# Assess a Brownfield Group 1 PR (types, identity, fuzzer)

Grade a brownfield PR carrying any subset of `step/types`, `step/identity`, or
`step/fuzzer` (either a standalone ungrouped PR or a grouped PR combining the
first three steps of `kcc-brownfield`) **good**, **fair** or **poor** on how
likely a maintainer is to approve it as it is.

This is an assessment, not a review: you change nothing. Do not look for
reasons to pass: flag schema drift, broken identity/reference semantics, or
unregistered fuzzers directly.

For full implementation and review details, see:
- [`reviewgen-brownfield-new-types`](../reviewgen-brownfield-new-types/SKILL.md)
- [`crd-mapper-fuzzer-existing-type`](../crd-mapper-fuzzer-existing-type/SKILL.md)
- [`kcc-identity-reference`](../kcc-identity-reference/SKILL.md)
- [`create-fuzzer`](../create-fuzzer/SKILL.md)

## How to assess

The PR is checked out at its head; `refs/factory/pr/base` is its base branch,
so `git diff refs/factory/pr/base...HEAD` is the PR's change. (Outside the
overseer, use the PR's merge base with `master`.)

The recipe provides `crd-diff.md`: a deterministic run of `dev/tasks/diff-crds`
from the base branch against the merge base of `refs/factory/pr/base` and
`HEAD`, both with `--allow-status-external-ref-addition` and strictly (without
it), plus `git diff --stat`. Read it in full, then inspect the changed files.

### 1. Detect which steps are in the PR

Check the PR's `step/*` labels (when available) and the changed files in
`git diff --name-only refs/factory/pr/base...HEAD`:
- **Types (`step/types`)**: adds or updates `apis/<service>/<version>/*_types.go`,
  `apis/<service>/generate.sh`, and/or `config/crds/resources/*.yaml`.
- **Identity (`step/identity`)**: adds or updates `*_identity.go`,
  `*_identity.generated.go`, `*_reference.go`, `*_reference.generated.go`,
  `*_identity_test.go`, or `_identities.yaml`. (Note: a `step/types` PR
  sometimes includes identity and reference files too; check them whenever
  present.)
- **Fuzzer (`step/fuzzer`)**: adds or updates
  `pkg/controller/direct/<service>/*_fuzzer.go`, mappers, or
  `pkg/controller/direct/register/register.go`.

Assess **every** step/artifact present in the PR diff.

### 2. CRD schema compatibility (all PRs)

- Read `crd-diff.md`.
- **When `step/types` is in the PR:** `diff-crds --allow-status-external-ref-addition`
  must report **zero** diffs and exit `0`. Only adding `status.externalRef`
  (`ExternalRef *string`), removing the trailing top-level CRD `status:` block
  (`acceptedNames`/`conditions`/`storedVersions`), and description-only edits
  are allowed. Do **not** allow new proto fields, added `spec.projectRef`, or
  added `status.observedState` that were not already in the baseline CRD
  (brownfield requires strict parity, not full proto coverage).
- **When `step/types` is NOT in the PR** (standalone `step/identity` or
  `step/fuzzer` PR): **strict** `diff-crds` (without
  `--allow-status-external-ref-addition`) must report zero diffs — identity and
  fuzzer steps must not change the CRD schema at all.

### 3. Types checks (when `*_types.go` / `generate.sh` / CRD changed)

- **API version:** KRM version and directory (`apis/<service>/<version>/`) match
  the existing CRD version (do not confuse GCP API version with KRM version).
- **Legacy reconciler labels & versions:** retain existing
  `cnrm.cloud.google.com/tf2crd=true` or `cnrm.cloud.google.com/dcl2crd=true`
  labels and any `internal.cloud.google.com/additional-versions=...` label from
  the baseline CRD. Do **not** add `cnrm.cloud.google.com/default-controller=direct`
  or switch `DefaultController` to `direct` in
  `pkg/controller/resourceconfig/static_config.go`.
- **Go scalar pointers:** optional scalar primitives (`string`, `bool`, `int`,
  `int32`, `int64`, `float64`) are pointers; required scalar primitives are
  values; slices and maps are **not** pointers.
- **Canonical references:** reuse `refs.ProjectRef` and existing canonical
  `<Kind>Ref` types from `apis/<service>/<version>` rather than duplicating
  them locally, except where the baseline CRD's reference shape requires a
  local struct.
- **`generate.sh`:** configured for the kind, running `generate-mapper` once
  with `--multiversion` when applicable.

### 4. Identity & reference checks (when `*_identity*.go` or `*_reference*.go` changed)

- **Interfaces & template:** implements `identity.IdentityV2` (or
  `identity.ServerGeneratedIdentity` with `HasIdentitySpecified()` when the ID
  is server-generated) and `identity.Resource`; uses `gcpurls.Template`
  matching `docs/ai/metadata/cloudassetinventory_names.jsonl` (or a justified
  exception in `pkg/gcpurls/registry_test.go`); no underscores in template
  variables or Go struct fields; `// +k8s:deepcopy-gen=false` on the identity
  struct.
- **Typed spec helper & status cross-check:** `getIdentityFrom<Kind>Spec` takes
  typed `*<Kind>`. `GetIdentity` cross-checks spec identity against
  `status.externalRef` (or `status.name`) whenever the `Status` struct already
  contains that field.
- **Reference struct & registration:** `<Kind>Ref` lives in its own
  `*_reference.go` / `*_reference.generated.go` (not inside `*_types.go`),
  implements `refs.Ref`, and registers via `refs.Register` in `init()`.
- **`Normalize`:** uses `refs.Normalize` (or, for legacy resources without
  `status.externalRef` only, `refs.NormalizeWithFallback` whose fallback first
  checks status readiness such as `Ready=True` and returns `""` when not
  ready). Never fall back to `spec` on a resource that is not ready.
- **Tests & goldens:** identity tests live in `*_identity_test.go` (or
  `*_identity_generated_test.go`); no separate `*_reference_test.go`. If the
  kind already has test fixtures, `_identities.yaml` is updated where expected.

### 5. Fuzzer checks (when `*_fuzzer.go` changed)

- **Registration:** registered in `init()` via `fuzztesting.RegisterKRMFuzzer`
  (or `RegisterKRMSpecFuzzer` for spec-only resources, or
  `RegisterKRMFuzzer_NoProto` for OpenAPI resources), AND the direct package is
  imported in `pkg/controller/direct/register/register.go`.
- **Helpers & naming:** uses `f.SpecField`, `f.StatusField`,
  `f.Unimplemented_*` helper wrappers (not `.Insert()` directly on sets). File
  uses the full lowercase kind name (`<kind_lowercase>_fuzzer.go`), not generic
  `fuzzers.go`. Includes field comparison comments covering the KRM Spec
  fields.
- **Mappers & tests:** hand-coded mappers live in `*_mapper.go` or `mappers.go`
  (not inside `*_fuzzer.go`). No standalone `*_fuzzer_test.go` (or other
  single-fuzzer `*_test.go`) added under `pkg/controller/direct/<service>/`.

### 6. Copyright & scope

- New `.go` and `.sh` files carry a 2026 copyright header; existing files'
  copyright years are untouched.
- In scope: `apis/<service>/`, `config/crds/resources/` for this kind,
  `pkg/controller/direct/<service>/` (fuzzer/mappers),
  `pkg/controller/direct/register/register.go`, fixture `_identities.yaml`,
  generated docs/reports, and journal files.
- Flag unrelated edits to `dev/tools/controllerbuilder`, other kinds, or
  unjustified additions to `tests/apichecks/testdata/exceptions/`.

## Grade

MAJOR findings:
- any CRD schema diff under `diff-crds --allow-status-external-ref-addition`,
  or a non-zero `diff-crds` failure;
- any strict CRD schema diff on a PR that does not include `step/types`;
- wrong KRM API version, dropped legacy reconciler label (`tf2crd`/`dcl2crd`)
  or `additional-versions` label, or `DefaultController` switched to `direct`;
- wrong `gcpurls.Template` pattern, missing `IdentityV2`/`ServerGeneratedIdentity`
  or `refs.Ref` / `refs.Register`, missing `GetIdentity` status cross-check
  when the status field already exists, or `Normalize` falling back to `spec`
  without verifying readiness;
- fuzzer not registered in `init()` or its package missing from
  `pkg/controller/direct/register/register.go`;
- silencing `tests/apichecks` via unjustified exception entries.

MINOR findings:
- Go scalar/collection pointer rule violation in `*_types.go`;
- local duplicate of an existing canonical `<Kind>Ref` or `refs.ProjectRef`;
- `generate.sh` calling `generate-mapper` multiple times or missing `--multiversion`;
- `<Kind>Ref` defined inside `*_types.go` instead of `*_reference.go`;
- fuzzer using `.Insert()` instead of helper wrappers, missing field comparison
  comments, hand-coded mappers placed in `*_fuzzer.go`, or abbreviated filename;
- standalone `*_fuzzer_test.go` or separate `*_reference_test.go`;
- copyright year wrong on a new file or modified on an existing file;
- an out-of-scope file change.

- **good**: no MAJOR findings and at most two MINOR findings.
- **fair**: no MAJOR findings and three or more MINOR findings.
- **poor**: any MAJOR finding.

## Report

Start with one line: `**Assessment: good**` (or `fair`, or `poor`), and a short
reason. Then:
- **Steps covered**: which of `types`, `identity`, `fuzzer` are in this PR
  (standalone vs grouped).
- **CRD schema parity**: result of `diff-crds` from `crd-diff.md` (with any diff
  quoted).
- **Types** (if present): API version, legacy labels, pointers, references,
  `generate.sh`.
- **Identity & references** (if present): template, interfaces, `GetIdentity`
  cross-check, `Normalize`, tests/goldens.
- **Fuzzer** (if present): registration, helper usage, field coverage comments,
  mappers, no standalone test.
- **Copyright & scope**: any issues or out-of-scope changes.

End with `To make it good:` and each required change, unless the grade is `good`.

## Keeping this skill current

Not during an assessment. Afterwards, by a separate change: when a maintainer
disagrees with a grade, update the rules here, with the PR number.
