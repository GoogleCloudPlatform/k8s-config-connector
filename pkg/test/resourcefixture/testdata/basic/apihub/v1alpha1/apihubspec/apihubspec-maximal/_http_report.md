# HTTP Lifecycle Report: `apihubspec-maximal`

- **Primary Resource:** `ApihubSpec` (`apihub.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `spec-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 8 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:f2f1c62ba16d4ad3`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Maximal ApihubSpec"`<br>**to:** `"Updated Maximal ApihubSpec"` | Yes (#8 `PATCH`) | Yes |
| `spec.sourceURI` | **from:** `"https://raw.githubusercontent.com/OAI/OpenAPI-Specification/...`<br>**to:** `"https://raw.githubusercontent.com/OAI/OpenAPI-Specification/...` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `APIHubAPI` | 4 | `CREATE`, `DELETE` |
| `APIHubVersion` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `.../locations/us-central1/apis/api-${uniqueId}/versions/ver-${uniqueId}/specs/`<br>`spec-${uniqueId}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/ver-${uniqueId}/`<br>`specs`<br>`?specId=spec-${uniqueId}` | Created resource |
| 7 | `UPDATE` | `GET` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/ver-${uniqueId}/specs/`<br>`spec-${uniqueId}` | Pre-update read |
| 8 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/ver-${uniqueId}/specs/`<br>`spec-${uniqueId}` | updateMask: displayName, sourceUri, specType |
| 9 | `DELETE` | `GET` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/ver-${uniqueId}/specs/`<br>`spec-${uniqueId}` | Pre-delete read |
| 10 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/ver-${uniqueId}/specs/`<br>`spec-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_apihubspec-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
