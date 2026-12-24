# VertexAIIndex Direct Migration Journal

## Overview
Successfully implemented the direct controller for `VertexAIIndex` (`vertexai.cnrm.cloud.google.com/v1beta1`) and verified dual-controller compatibility, real GCP recording, and MockGCP golden log alignment.

## Key Implementation Details

1. **Client & Transport**:
   - Used GAPIC REST client (`aiplatform.NewIndexRESTClient`) with endpoint scoped to the resource location (`https://{location}-aiplatform.googleapis.com`).

2. **Service-Generated ID**:
   - `VertexAIIndex` uses server-generated resource IDs. Guarded `Find()` to return `false, nil` when `a.id.Index == ""`.
   - In `Create()`, avoided setting `Index.Name` to allow GCP to assign the ID, and parsed `created.GetName()` to set `a.id.Index`. Set `spec.resourceID` via `createOp.SetSpecResourceID` for backwards compatibility with legacy fixtures.

3. **Mutable-But-Unreadable Fields**:
   - `spec.metadata.contentsDeltaUri` is unreadable from the GCP GET response. Used `createOp.SetMBUR` / `updateOp.CompareMBUR` (and checked legacy `cnrm.cloud.google.com/mutable-but-unreadable-fields` during direct takeover) to avoid spurious updates when `contentsDeltaUri` is unchanged.
   - Handled `metadata.config` immutability in GCP by aligning `metadata.config` to `actual` in diff normalization, eliminating spurious re-reconciliation update loops.

4. **Mapper Alignment**:
   - Handled GCP returning `leafNodeEmbeddingCount` as a string (e.g. `"500"`) in `IndexMetadata_v1beta1_FromProto` by normalizing it to an integer before unmarshaling into `krmv1beta1.IndexMetadata`.
   - Set `isCompleteOverwrite = true` on `metadata` in `IndexMetadata_v1beta1_ToProto` when `contentsDeltaUri` is present, matching real GCP expectations.

5. **Reconciliation & Brownfield Alignment**:
   - **Create**: Calls `CreateIndex` with `Parent` (`projects/{project}/locations/{location}`). Waits on LRO (`CreateIndexOperation.Wait(ctx)`), then performs a follow-up `GetIndex` call to retrieve the fully-populated resource before updating status.
   - **Update**: Uses `common.CompareBrownfieldSpecAndLabels` to compare desired KRM spec/labels against actual proto state. Reports diff via `structuredreporting.ReportDiff`. Populates `UpdateMask` (e.g., `description`, `displayName`, `labels`, `metadata`) and calls `UpdateIndex`, waiting for LRO.
   - **No-Diff / Acquisition**: Populates `status.ExternalRef` on all paths including no-diff paths to satisfy direct controller invariants.
   - **Delete**: Calls `DeleteIndex` and waits for LRO completion. Gracefully handles 404 / NotFound for idempotency.
   - **Export**: Generates KRM object with canonical project reference, region, resourceID, and labels.

6. **Validation & Verification**:
   - Removed ratcheting exclusion from `tests/e2e/ratcheting.go`.
   - Adjusted `update.yaml` to update `description` (a mutable field) while keeping immutable `config` unchanged.
   - Recorded real GCP logs with `hack/record-gcp "fixtures/^vertexaiindex$"` against GCP project `cnrm-barni-4`, passing all 7/7 automated validation checks.
   - Verified against MockGCP via `hack/compare-mock "fixtures/^vertexaiindex$"`.
   - Golden log alignment verified with `TestGoldenLogAlignment` passing with 0 errors.
   - All unit tests and fuzzer roundtrippers pass.
