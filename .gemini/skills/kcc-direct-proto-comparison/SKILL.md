---
name: kcc-direct-proto-comparison
description: Standards and rules for comparing desired and actual protobuf messages in KCC direct controllers without triggering infinite update loops from output-only or unmapped fields.
---

# KCC Direct Controller Protobuf Comparison Rules

This skill defines the mandatory rules for comparing desired state (`desiredPb` mapped via `*_ToProto`) against actual GCP state (`a.actual`) in `Adapter.Update()` across KCC direct controllers.

## Background & Root Cause of Infinite Update Loops

When a direct controller reconciles an existing GCP resource in `Update()`:
1. `desiredPb` is constructed from the KRM `Spec` using `<Kind>Spec_ToProto(mapCtx, &desired.Spec)` (or sub-message `*_ToProto` mappers). Any proto fields that are output-only (`[(google.api.field_behavior) = OUTPUT_ONLY]`), server-computed (`etag`, `update_time`, `uid`), or mapped only to `status.observedState` (`// MISSING:` in `*_ToProto`) remain unpopulated (zero/nil) in `desiredPb`.
2. `a.actual` (and nested sub-messages like `a.actual.GetSpec()`, `a.actual.GetQuotaConfig()`, `a.actual.GetBackupSchedule()`, `a.actual.GetNetworkConfig()`, `a.actual.Fields`, `a.actual.GetGitRemoteSettings()`) is returned directly by the GCP API and has those output-only / server-populated fields set.

### The Anti-Pattern (Causes Endless Update Loops)
Directly comparing raw `a.actual` (or a nested sub-message/map/slice of `a.actual`) against `desiredPb` using `proto.Equal` or `reflect.DeepEqual`:

```go
// ANTI-PATTERN 1: proto.Equal on raw actual sub-message containing output-only fields (e.g. etag, update_time)
if proto.Equal(a.actual.GetSpec(), desiredPb.GetSpec()) { ... }

// ANTI-PATTERN 2: reflect.DeepEqual on protobuf messages or maps of protobuf messages
// reflect.DeepEqual compares both output-only fields AND unexported protobuf internal fields (sizeCache, state).
if !reflect.DeepEqual(resource.QuotaConfig, a.actual.QuotaConfig) { ... }
```

Because `a.actual` contains output-only fields that `*_ToProto` never populates on `desiredPb`, the equality check **always returns `false`**, causing the controller to issue an `Update`/`PATCH` API call on every single reconciliation loop (violating KCC's zero-write steady-state invariant).

---

## Mandatory Rules for Comparing Desired vs. Actual State in `Update()`

### Rule 1: Prefer Canonical Whole-Spec Comparison Helpers
Whenever possible, use KCC's canonical spec comparison helpers—**`common.CompareSpecifiedSpec`** (or **`common.CompareSpecifiedSpecAndLabels`**)—which automatically round-trip `a.actual` through `<Kind>Spec_FromProto` and `<Kind>Spec_ToProto` (ignoring unmapped `// MISSING:` and output-only proto fields on `a.actual`):
- **Options (`CompareOption`):**
  - **List order:** List sorting defaults to **off** so repeated-field order is preserved:
    - **Brownfield:** Pass `common.WithSortAllListFields()` by default to sort all repeated fields deterministically during diffing (treating lists atomically), unless specific lists are order-sensitive (`common.WithOrderedListPaths(...)` or `common.WithUnorderedListPaths(...)`).
    - **Greenfield:** Keep the default (off), opting into `common.WithUnorderedListPaths(...)`, `common.WithOrderedListPaths(...)`, or `common.WithSortAllListFields()` only for unordered lists. Path options require valid proto `repeated` (`fd.IsList()`) `snake_case` field paths; KRM-slice-to-proto-map fields are proto maps rather than lists and need `common.WithSortAllListFields()` if they must stay atomic.
  - **Diff / `FieldMask` granularity:** Pass `common.WithFineGrained()` when the API expects nested subfield `FieldMask` paths instead of top-level field paths. Note that switching a `oneof` arm emits both old and new arm names (consistent with top-level diffs); if a GCP API rejects multiple arms of the same `oneof` in `update_mask`, filter the cleared arm via `diffRes.RemovePathWithPrefix(...)`.
- **Diff normalization callback (`normalizeProtoForDiff`):** Pass `nil` if unnecessary, or pass `func(ctx context.Context, pb ProtoT) error` to canonicalize or suppress known diff noise on cloned diff copies of both desired and actual protos before computing `Diff`/`FieldMask` (without mutating `MergedDesired`)—for example, normalizing resource-link formats or clearing unreadable fields.
- **`INPUT_ONLY` and `IMMUTABLE` annotations:** Both `INPUT_ONLY` and `IMMUTABLE` (`google.api.field_behavior`) are purely informational annotations in proto definitions—neither the generated Go API library nor `CompareSpecifiedSpec` enforces or strips them automatically:
  - **`INPUT_ONLY` fields:** Treat an `INPUT_ONLY` field as an **unreadable field** if it is not returned in the GCP `GET` response. `CompareSpecifiedSpec` intentionally does **not** auto-drop unreadable fields so valid updates and invalid post-create edits aren't silently ignored. Handle unreadable fields based on their lifecycle:
    - **Creatable + updatable unreadable (MBUR):** Suppress false steady-state `GET` diffs (for example, by adding logic to clear the field on cloned diff inputs in `normalizeProtoForDiff` without modifying `MergedDesired`) **and** track changes via the MBUR field hash (`SetMBUR` / `CompareMBUR` on `directbase` operations; see `pkg/controller/direct/configdelivery/configdeliveryvariant_controller.go` and `pkg/controller/direct/run/runworkerpool_controller.go`), emitting the field in `diffRes.Diff` and `diffRes.FieldMask` when `!mburMatch`. Because `CompareMBUR` sees no stored hash yet during **resource acquisition**, setting a non-empty MBUR field on acquisition always triggers an initial `Update`.
    - **Create-only unreadable:** Do **not** suppress diffs via `normalizeProtoForDiff` alone, or post-create KRM edits are silently ignored by both KCC and the GCP API; pair any `GET` diff suppression with immutability enforcement (e.g., CRD CEL validation, or hash/state tracking returning `k8s.NewImmutableFieldsMutationError`) and explicitly decide how **resource acquisition** handles a populated value (reject as invalid vs. allow).
  - **`IMMUTABLE` fields:** Let the GCP API handle immutability. `CompareSpecifiedSpec` intentionally returns changed immutable paths in `diffRes.FieldMask` rather than rejecting them early so the API enforces them (only reject in the controller—e.g., `k8s.NewImmutableFieldsMutationError`—if the resource has no `Update` RPC or the controller omits/routes specific paths rather than forwarding them).
- **Update RPC Payload (`unmerged desired` vs. `MergedDesired`):** When using `CompareSpecifiedSpec` / `CompareSpecifiedSpecAndLabels` with fine-grained `FieldMask`s, send unmerged desired (`<Kind>Spec_ToProto(mapCtx, &a.desired.Spec)`) by default. Only send `diffRes.MergedDesired` (which preserves original list ordering, explicit empty collections, and desired `oneof` selections) when the GCP API requires full sub-trees, top-level `UpdateMask`s (to avoid wiping sibling live fields), no `UpdateMask`, or server-computed values in the update payload. Note that `normalizeProtoForDiff` runs on a clone for diffing only and never mutates `MergedDesired`.

### Rule 2: Never Use `reflect.DeepEqual` on Protobuf Messages
- Never pass `proto.Message` structs (or slices/maps of `proto.Message`) to `reflect.DeepEqual`. Protobuf structs contain unexported internal state (`state`, `sizeCache`, `unknownFields`) that can differ between freshly constructed protos and deserialized API responses even when all proto fields match.
- Always use `proto.Equal` (after masking/stripping output-only fields) or `common.CompareProtoMessage`.

### Rule 3: Mask or Strip Output-Only / `// MISSING:` Fields Before `proto.Equal`
When comparing individual sub-messages, maps, or slices manually in `Update()`:
1. **Inspect the `*_ToProto` mapper** for that message (and all nested child messages) in `mapper.generated.go` or manual mapper files. Check for any `// MISSING:` comments or proto fields annotated with `Output only` in the Go protobuf struct definition.
2. **Option A — Round-trip `actual` through `*_FromProto` -> `*_ToProto` (Preferred when mappers exist):**
   ```go
   func quotaConfigEqual(mapCtx *direct.MapContext, desired, actual *pb.QuotaConfig) bool {
       if desired == nil && actual == nil {
           return true
       }
       if desired == nil || actual == nil {
           return false
       }
       maskedActual := QuotaConfig_ToProto(mapCtx, QuotaConfig_FromProto(mapCtx, actual))
       return proto.Equal(desired, maskedActual)
   }
   ```
3. **Option B — Clone `actual` and clear output-only fields before `proto.Equal`:**
   ```go
   func policySpecEqual(actual, desired *orgpolicypb.PolicySpec) bool {
       if actual == nil && desired == nil {
           return true
       }
       if actual == nil || desired == nil {
           return false
       }
       actualCopy := proto.Clone(actual).(*orgpolicypb.PolicySpec)
       actualCopy.Etag = ""
       actualCopy.UpdateTime = nil
       return proto.Equal(actualCopy, desired)
   }
   ```

### Rule 4: Unit-Test Custom Equality Helpers with Populated Output-Only Fields
Whenever a controller defines a custom equality helper (such as `policySpecEqual`, `quotaConfigEqual`, `backupSchedulesEqual`, `networkConfigEqual`, `tagFieldsEqual`, `gitRemoteSettingsEqual`), add a unit test in `<resource>_controller_test.go` verifying that the helper returns `true` when `actual` has its output-only fields populated and all spec-mapped fields match `desired`.
