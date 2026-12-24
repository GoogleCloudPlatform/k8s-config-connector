# HTTP Lifecycle Report: `apihubruntimeprojectattachment-maximal`

- **Primary Resource:** `APIHubRuntimeProjectAttachment` (`apihub.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `apihubruntimeprojectattachment-${uniqueId} (resourceID: ${TEST_DEPENDENT_ORG_PROJECT_ID_WITHOUT_QUOTATION})`
- **Source Log:** `_http.log` (6 total HTTP entries, 1 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:43218aa067a78119`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `Project` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `200` | `/v1/projects/cnrm-barni-2/billingInfo` | Pre-create read |
| 3 | `CREATE` | `GET` `404` | `.../locations/us-central1/runtimeProjectAttachments/`<br>`cnrm-barni-2` | Pre-create existence check |
| 4 | `CREATE` | `POST` `200` | `.../locations/us-central1/`<br>`runtimeProjectAttachments`<br>`?runtimeProjectAttachmentId=cnrm-barni-2` | Created resource |
| 5 | `DELETE` | `GET` `200` | `.../locations/us-central1/runtimeProjectAttachments/`<br>`cnrm-barni-2` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/runtimeProjectAttachments/`<br>`cnrm-barni-2` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_apihubruntimeprojectattachment-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
