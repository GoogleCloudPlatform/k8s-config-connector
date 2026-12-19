---
name: kcc-direct-greenfield-types-judgement
description: Step 2 of the KCC Greenfield pipeline. Triages and resolves all `judgement_queue.yaml` entries for a bulk-prepopulated greenfield resource `<Kind>`, finalizes KRM types/identity/references/mappers/CRDs, and verifies `apichecks`.
---

# KCC Direct Greenfield Types Implementer — Step 2: Judgement Queue Triage Workflow

Use this workflow for **Greenfield Step 2** when `apis/<service_short>/<version>/<kind>_types.go` and `apis/<service_short>/judgement_queue.yaml` already exist (either from a Step 1 single-resource prepopulate PR or a multi-resource batch prepopulate PR).

## Prerequisites
You **must** also apply the baseline KRM standards in:
- [`.gemini/skills/kcc-direct-base-types-implementer/SKILL.md`](file:///usr/local/google/home/lmadariaga/github/k8s-config-connector/.gemini/skills/kcc-direct-base-types-implementer/SKILL.md)
- [`.gemini/skills/kcc-identity-reference/SKILL.md`](file:///usr/local/google/home/lmadariaga/github/k8s-config-connector/.gemini/skills/kcc-identity-reference/SKILL.md)

---

## Core Rules & Invariants of `judgement_queue.yaml`

1. **Canonical `(Kind, Field, Reason)` Grouping**:
   - `judgement_queue.yaml` groups entries contiguously by `(Group, Kind)` -> `untriaged-bulk-generation` -> Kind-level entries (`field: ""`) -> field-level entries grouped by `field`.
   - Work through `<Kind>`'s contiguous block **field-by-field** so you evaluate all stacked signals for a `(Kind, Field)` together in one pass.
2. **Never Delete Entries**:
   - Never delete an entry from `judgement_queue.yaml`. Transition `status: open` to `status: resolved` with `resolution` (`accepted`, `edited`, `deferred`, or `not-applicable`) and a clear `note` (required for `edited`, `deferred`, and `not-applicable`).
3. **Scope of Entries to Resolve**:
   - Resolve every entry with `kind: <Kind>` (plus any legacy `protoMessage:` entry reachable from `<Kind>Spec` or `<Kind>ObservedState` if present). Leave other Kinds untouched.
   - **Well-Known Proto Types & Deferred Items**: For `well-known-proto-type` (e.g., `google.protobuf.Value` -> `struct Value`), once the KRM representation and mappers are finalized and verified, mark `status: resolved`, `resolution: accepted` with an explanatory note (do NOT leave `status: open` upon completing Step 1b). For `sensitive-field`, mark `status: resolved`, `resolution: deferred` with a note (or leave `open` only if policy is undecided).
4. **Matching Statuses for Multi-Signal Reference Fields**:
   - `TestJudgementQueueIsWellFormed` **fails** if reference entries (`authoritative-proto-reference`, `possible-reference*`) for the same `(kind, group, field)` disagree on `status`. Always resolve all contiguous reference signals for a field together.
5. **Remove `+kcc:guess` Markers from Handwritten Files**:
   - Remove resolved `// +kcc:guess=...` comments from `<kind>_types.go` and `<kind>_identity*.go` (and from any struct moved out of `types.generated.go`). Do not manually edit `types.generated.go`.
6. **Never Reward-Hack `TestMissingRefs`**:
   - **NEVER** delete, truncate, or alter proto doc comments (such as `"Format: projects/{project}/..."`) in `<kind>_types.go` or `types.generated.go` to silence `TestMissingRefs`, and **NEVER** add entries to `tests/apichecks/testdata/exceptions/missingrefs.txt`.
7. **Resolve `untriaged-bulk-generation` Last**:
   - Keep `untriaged-bulk-generation` `open` while iterating on edits, and mark it `resolved` only after all other actionable entries for `<Kind>` are resolved and Phase 3 is complete.

---

## Workflow

### Phase 1: Inventory, `generate-mapper` Check, & Proto Discovery
1. Read `apis/<service>/judgement_queue.yaml` (locating `<Kind>`'s contiguous block), `apis/<service>/generate.sh`, and `apis/<service>/v1alpha1/<kind>_types.go`.
2. Verify that `apis/<service>/generate.sh` runs in the canonical order:
   - `generate-types --prepopulate-resource`
   - `generate-identity`
   - `generate-mapper --prepopulate-resource` (plus `--multiversion` if the service has both `v1alpha1` and `v1beta1`, and `--proto-source-path ${PROTO_OUT}` if `generate.sh` pins a custom `PROTO_SHA`)
   - `cd ${REPO_ROOT}`, `dev/tasks/generate-crds`, and `goimports`.

   > [!IMPORTANT]
   > **`generate.sh` must NOT invoke `generate-controller` or `generate-fuzzer`.** `generate.sh` runs continuously in CI (`make generate` → `dev/tasks/generate-types-and-mappers` → `validate-generated-files`), and `generate-controller --prepopulate-resource` overwrites any file marked `// +generated:controller` on every run, silently discarding later Step 2 customizations. The controller and fuzzer are generated with **one-shot** commands (see Phase 4). If `apis/<service>/generate.sh` already contains `generate-controller` / `generate-fuzzer` invocations with `--resource <Kind>:<ProtoMessage>`, remove that `--resource` flag in this PR (and delete the whole invocation if no `--resource` flags remain).
   *(Note for multi-service or legacy packages such as `dialogflow`, `iam`, `mapmanagement`, `networkconnectivity`, or `bigqueryanalyticshub`: if running `generate-mapper` in `generate.sh` would overwrite existing mockgcp/legacy or multi-service mappers in `pkg/controller/direct/<service>/mapper.generated.go`, keep `<Kind>`'s mapper functions isolated in `pkg/controller/direct/<service>/<kind_lower>_mapper.go` using the exact lowercase `<kind_lower>_` prefix required by `TestDirectResourceFileNaming`.)*
3. Locate the proto definition in `.build/third_party/googleapis/google/...` matching `+kcc:spec:proto=<full_proto_name>` (run `./dev/tools/controllerbuilder/generate-proto.sh` if `.build/third_party/googleapis` is missing). Inspect the resource message, `option (google.api.resource)`, and `Create<Resource>Request`.

### Phase 2: Resolve Queue Entries by `reason`

- **If `<Kind>` has Parent, Location, Root, or Identity reasons** (`location-or-parent-ref`, `parent-ref-guessed`, `parent-ref-not-modelled`, `parent-multiple-patterns`, `location-parent-unknown`, `root-*`, `identity-*`):
  - Read and follow **[`references/PARENT_AND_IDENTITY.md`](file:///usr/local/google/home/lmadariaga/github/k8s-config-connector/.gemini/skills/kcc-direct-greenfield-types-implementer/judgement/references/PARENT_AND_IDENTITY.md)** using `view_file`.
- **If `<Kind>` has Reference, Output-Only Comment, `required-not-enforced`, or Shared Nested Struct reasons** (`authoritative-proto-reference`, `possible-reference*`, `reference-not-representable`, `*-output-only-pattern-in-comment`, `required-not-enforced`):
  - Read and follow **[`references/REFERENCES_AND_NESTED_STRUCTS.md`](file:///usr/local/google/home/lmadariaga/github/k8s-config-connector/.gemini/skills/kcc-direct-greenfield-types-implementer/judgement/references/REFERENCES_AND_NESTED_STRUCTS.md)** using `view_file`.
- **For all other reasons, use this Quick-Resolution Table**:

| `reason` | Resolution Action |
| :--- | :--- |
| `ambiguous-proto-name` | Qualify `--resource <Kind>:<full.proto.Package.ProtoName>` in `apis/<service>/generate.sh` (or `service.yaml`), verify `+kcc:spec:proto=` in `<kind>_types.go`, re-run `generate.sh`, and mark `edited`. |
| `empty-observedstate` | Inspect `<Kind>Spec` against proto comments: if server-populated output-only fields landed in `Spec`, move them to `<Kind>ObservedState` (`edited`). If the resource genuinely has no output fields, comment out `ObservedState *<Kind>ObservedState` in `<Kind>Status` and `type <Kind>ObservedState struct` so `TestCRDObjectTypes` passes (`edited`). |
| `etag-in-spec` | Remove `Etag *string` from `<Kind>Spec` (or the nested Spec struct, isolating it per `references/REFERENCES_AND_NESTED_STRUCTS.md` if shared) and ensure `Etag *string` is in `ObservedState`. Mark `edited`. |
| `possible-status-field-in-spec` | Check the proto comment and RPC semantics for the flagged optional field (`state`, `status`, `createTime`, `updateTime`, `deleteTime`, `lastUpdateTime`, `creationTimestamp`, `startTime`, `endTime`, `uid`, `id`, `selfLink`, `selfLinkWithID`, `reconciling`): if it is server-populated output state, move it from `<Kind>Spec` to `<Kind>ObservedState` (`edited`); if `id`/`uid` duplicates `spec.resourceID` or is server-generated, remove it from `<Kind>Spec` (and place in `<Kind>ObservedState` if server-generated, `edited`); if it is genuinely user-configurable desired state (e.g., an admin state toggle or scheduled start/end window), keep it in `<Kind>Spec` (`accepted`). |
| `server-set-field-placed` | Confirm against the proto that the field belongs in `ObservedState`, remove any `+kcc:guess` comment in `<kind>_types.go`, and mark `accepted` (or `edited` if moved back to `Spec`). |
| `message-map-derived` | Verify the generated `map[string]<Struct>` field and its mapper helpers in `pkg/controller/direct/<service>/mapper.generated.go` compile cleanly. Mark `accepted`. |
| `deprecated-field` / `deprecated-message` / `deprecated-resource` | Top-level deprecated fields are already omitted (`accepted`). For `deprecated-message`, remove the deprecated field from `Spec` (see `references/REFERENCES_AND_NESTED_STRUCTS.md` if inside a nested struct) and mark `edited`. For `deprecated-resource`, confirm intent and mark `accepted`. |
| `verify-resource-docs-link` / `verify-service-docs-link` | Update the doc URL in `<kind>_types.go` to a valid `https://cloud.google.com/...` URL (or remove if no public page exists), remove `// +kcc:guess=source-link`, and mark `edited`. |
| `unsupported-field-type` | Check the `// TODO: unsupported` comment; implement a standard KRM mapping in `<kind>_types.go` (`edited`) or mark `deferred` with a note. |
| `well-known-proto-type` | When the KRM representation (e.g., `google.protobuf.Value` -> `struct Value`) and mappers are finalized and verified, mark `status: resolved`, `resolution: accepted` with an explanatory note. Do NOT leave open upon completing Step 1b. |
| `sensitive-field` | Leave `status: open` (or mark `status: resolved`, `resolution: deferred` with a note) pending team-wide greenfield conventions. |

### Phase 3: Holistic Proto-vs-KRM Audit (Before Closing `untriaged-bulk-generation`)
1. **Unflagged Subtle References**: Scan every remaining `*string` / `[]string` field in `<Kind>Spec` and reachable structs in `types.generated.go` for unflagged GCP resource references (e.g., `sourceProjectID`, `defaultDatabase`, `kmsKey`, `serviceAccount`, `network`, `repository`) and convert them to `*Ref` fields.
2. **Preserve `Spec.Labels` on Greenfield Resources**: If the proto defines `labels`, keep `Labels map[string]string` in `<Kind>Spec`. Do NOT remove `Labels` from `<Kind>Spec` (reconciling via `metadata.labels` only applies to brownfield Terraform/DCL migrations; `TestVerifyLabelsTestCasesExist` only inspects brownfield resources).
3. **Preserve `Spec.ResourceID` on All Resources**: Verify `ResourceID *string json:"resourceID,omitempty"` is present on `<Kind>Spec`. Never remove `spec.resourceID`, even for singleton or fixed-name config resources.
4. **Nested `Etag` / Output-Only Fields & Empty `ObservedState`**: Check nested Spec structs for unannotated `Etag` or output-only fields; if `<Kind>ObservedState` ends up empty, comment out `ObservedState` in `<Kind>Status` and `type <Kind>ObservedState struct`.
5. **Close `untriaged-bulk-generation`**: Mark `<Kind>`'s `untriaged-bulk-generation` entry `status: resolved` (`edited` or `accepted` with a summary `note`).

### Phase 4: Regeneration, Lockstep Controller/Fuzzer Sync, & Verification
1. Run `./apis/<service>/generate.sh` and confirm `git diff apis/<service>/judgement_queue.yaml` shows no newly opened entries for `<Kind>`.
2. **If a Pre-Generated Controller (`*_controller.go`) or Fuzzer (`<kind_lower>_fuzzer.generated.go`) Exists in `pkg/controller/direct/<service>/` (MANDATORY)**:
   - Because closing `judgement_queue.yaml` entries changes KRM fields, `*Ref` types, `ObservedState` presence, or `IdentityV2` vs `ServerGeneratedIdentity`, you **must** regenerate and fix the controller, mapper, and fuzzer in lockstep:
     - Run `generate-controller` and `generate-fuzzer` **once, directly** (never from `generate.sh`) to regenerate `pkg/controller/direct/<service>/<proto_lower>_controller.go` and `pkg/controller/direct/<service>/<kind_lower>_fuzzer.generated.go` against the finalized types and mappers:
       ```bash
       # One-shot regeneration. Do NOT add these commands to apis/<service>/generate.sh.
       REPO_ROOT="$(git rev-parse --show-toplevel)"  # needed for --proto-source-path below
       cd "${REPO_ROOT}/dev/tools/controllerbuilder"
       go run . generate-controller \
         --service <proto.service.package> \
         --api-version <service>.cnrm.cloud.google.com/v1alpha1 \
         --prepopulate-resource \
         --resource <Kind>:<ProtoMessage>
       go run . generate-fuzzer \
         --service <proto.service.package> \
         --api-version <service>.cnrm.cloud.google.com/v1alpha1 \
         --prepopulate-resource \
         --resource <Kind>:<ProtoMessage>
       cd -
       ```
       *(If `apis/<service>/generate.sh` pins a custom proto descriptor via `PROTO_SHA` / `PROTO_OUT`, pass the same `--proto-source-path ${REPO_ROOT}/.build/googleapis-<sha>.pb` flag to both commands.)*
     - **Stop** if `generate-controller` logs `could not load proto ... scaffolding will guess the resource name shape`: it still writes a controller, but without proto-driven RPC/LRO/ID handling. Ensure the descriptor exists (Phase 4 step 1's `generate.sh` run creates `.build/googleapis.pb`; pass `--proto-source-path` if the service pins one) and re-run the one-shot commands.
     - Commit the regenerated files, and confirm `apis/<service>/generate.sh` contains no `generate-controller` / `generate-fuzzer` invocation for `<Kind>`.
     - If `ambiguous-proto-name` changed `<ProtoMessage>`, remove any stale `<old_proto_lower>_controller.go` file and run `python3 dev/tasks/generate_static_config.py`.
     - Verify that `pkg/controller/direct/<service>/...` compiles cleanly and passes 200-seed round-trip fuzzing:
       ```bash
       go build ./pkg/controller/direct/<service>/...
       FOCUS=<Kind> go test -v ./pkg/fuzztesting/fuzztests -run TestFocusedMappers
       ```
3. Confirm `<Kind>` is present in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` (sorted alphabetically; if missing, add it—do **not** remove `<Kind>` from `BLOCKED_KINDS` during Step 2, as the pipeline's final Release step removes it).
4. If `go.mod` was updated, run `go mod tidy && (cd mockgcp && go mod tidy)` (or `make ensure`) so `validate-ensure` passes.
5. Re-record the golden exception lists Step 1 wrote for `<Kind>`. Step 2 changes the CRD's fields (e.g. `spec.projectRef` + `spec.location` replaced by a `spec.parentRef`), so entries recorded in Step 1 go stale, and `TestCRDFieldPresenceInTestsForAlpha` (`tests/apichecks/testdata/exceptions/alpha-missingfields.txt`) fails in CI. Do this before step 6, which checks the re-recorded lists:
   ```bash
   WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks/...
   git diff --stat tests/apichecks/testdata/
   ```
   - Keep only the changes to `<Kind>`'s own lines (its CRD, e.g. `<kind_plural>.<service>.cnrm.cloud.google.com`). Revert a file that changed only for other CRDs with `git checkout -- <file>`; in a file that changed for both, edit the other CRDs' lines back so only `<Kind>`'s differ.
   - **Never** keep changes to `missingrefs.txt` or `multi_version_crd_diff/` (fix the types instead; see above).
   - Keep `naming_violations.txt` changes only for external-only `<targetkind>_identity.go` / `<targetkind>_reference.go` files created per `references/PARENT_AND_IDENTITY.md` or `references/REFERENCES_AND_NESTED_STRUCTS.md`; revert any other change to it.
   - Re-run `go test ./tests/apichecks/...` without `WRITE_GOLDEN_OUTPUT` to confirm it passes, and commit the updated lists with the rest of the step.
6. Run verification tests (including `TestCRDBackwardCompatibility`, `TestHandWrittenProtoStructAnnotationsAndNaming`, `TestGenerateScripts`, `TestDirectResourceFileNaming`, `TestCRDFieldPresenceInTestsForAlpha`, and `TestRegisteredTemplatesMatchCAI`):
   ```bash
   go test -v ./tests/apichecks/... -run "TestMissingRefs|TestJudgementQueue|TestSourceLinks|TestCRDObjectTypes|TestCRDBackwardCompatibility|TestHandWrittenProtoStructAnnotationsAndNaming|TestGenerateScripts|TestDirectResourceFileNaming|TestCRDFieldPresenceInTestsForAlpha"
   go test -v ./pkg/gcpurls/... ./pkg/test/resourcefixture/... -run "TestRegisteredTemplatesMatchCAI|TestVerifyLabelsTestCasesExist"
   go test -v ./apis/<service>/... ./pkg/controller/direct/<service>/...
   ```
7. Record any service-specific proto or reference quirks in `.gemini/journals/<service>.md`.

