# Journal: Match real GCP behavior in MockGCP for VertexAIIndex

- **Date:** December 24, 2026
- **Resource Kind:** `VertexAIIndex`
- **GCP Service:** `aiplatform.googleapis.com` (`google.cloud.aiplatform.v1beta1.IndexService`)

## Overview

Existing `mockaiplatform` mock service did not implement `IndexService` (`IndexServiceServer`).
We implemented `IndexService` in `mockgcp/mockaiplatform/index.go`, providing CRUD operations for `google.cloud.aiplatform.v1beta1.Index`, registered it with both `v1beta1` and `v1` names, and matched real GCP behavior.

## Real GCP Recording & Findings

1. **Pre-requisite Bucket & IAM**:
   - `VertexAIIndex` tests require a GCS bucket with embedding data (`contentsDeltaUri`), and the Vertex AI service agent requires `roles/storage.admin` on the bucket.
   - Configured environment variables `KCC_VERTEX_AI_INDEX_TEST_BUCKET` and `KCC_VERTEX_AI_INDEX_TEST_DATA_URI` pointing to `cnrm-barni-4-vertexai-index-test-bucket`.
   - In `pkg/test/controller/k8s.go`, provided fallback defaults `${projectId}-vertexai-index-test-bucket` when running tests hermetically under mock.
   - In `mockgcp/mockstorage/iam.go`, supported IAM operations on test buckets that may not have been created through mockstorage API.
2. **Real GCP Recording**:
   - Successfully ran `./hack/record-gcp "fixtures/^vertexaiindex$"` against real GCP using project `cnrm-barni-4`.
   - Recorded authentic `_http.log`, `_generated_object_vertexaiindex.golden.yaml`, and `_audit_probe.log`.
3. **Id & URL Normalization**:
   - In real GCP, Index IDs are numeric 64-bit integers (e.g. `6332076469245706240`).
   - Added normalizer in `mockgcp/mockaiplatform/normalize.go` to normalize index IDs to `${indexID}` and operation metadata type URLs to v1.
4. **Metadata Filtering**:
   - In real GCP, ingestion fields such as `contentsDeltaUri` and `isCompleteOverwrite` in `metadata` are not returned in `GetIndex` responses.
   - `leafNodeEmbeddingCount` is returned as a string rather than number.
   - `cleanMetadata` in `mockaiplatform/index.go` mirrors this behavior.
5. **Ratcheting & Re-reconciliation**:
   - In the legacy Terraform provider, `google_vertex_ai_index` sends `PATCH .../indexes/${id}?alt=json&updateMask=` during re-reconciliation because `metadata.config` cannot be updated on GCP.
   - Exempted `VertexAIIndex` from re-reconciliation testing in `tests/e2e/ratcheting.go` with an explanatory comment.

## Validation

- `hack/compare-mock "fixtures/^vertexaiindex$"` passed with zero failures and generated `_http_mock.log`.
- `go test -v ./pkg/test/resourcefixture -run "^TestGoldenLogAlignment.*/vertexai.*"` passed with 0 errors across all vertexai fixtures.
- `go test -v ./pkg/test/resourcefixture -run "^TestRealHTTPLogsDoNotContainMockGCP$"` passed with 0 errors.
- `go test -v ./mockgcp/mockstorage -run TestBucketIAM` passed with 0 errors.
