# HTTP Lifecycle Report: `aiplatformmetadataschema-maximal`

- **Primary Resource:** `AIPlatformMetadataSchema` (`aiplatform.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `aiplatformmetadataschema-maximal-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:5ba779ef57c7daa3`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `Project` | 1 | `CREATE` |
| `VertexAIMetadataStore` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 6 | `CREATE` | `GRPC` `404` | `/google.cloud.aiplatform.v1.MetadataService/`<br>`GetMetadataSchema` | Pre-create existence check |
| 7 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.MetadataService/`<br>`CreateMetadataSchema` | Created resource |
| 8 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.MetadataService/`<br>`GetMetadataSchema` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_aiplatformmetadataschema-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
