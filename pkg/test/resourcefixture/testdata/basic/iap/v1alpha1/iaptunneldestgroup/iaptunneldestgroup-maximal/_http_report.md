# HTTP Lifecycle Report: `iaptunneldestgroup-maximal`

- **Primary Resource:** `IAPTunnelDestGroup` (`iap.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `iaptunneldestgroup-maximal-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:354b07eb297bf339`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.cidrs` | **from:** `["10.0.0.0/8"]`<br>**to:** `["10.2.0.0/16"]` | Yes (#4 `PATCH`) | Yes |
| `spec.fqdns` | **from:** `["example.internal"]`<br>**to:** `["updated.example.internal"]` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-central1/destGroups/`<br>`iaptunneldestgroup-maximal-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-central1/destGroups`<br>`?tunnelDestGroupId=iaptunneldestgroup-maximal-${uniqueId}` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/us-central1/destGroups/`<br>`iaptunneldestgroup-maximal-${uniqueId}` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/destGroups/`<br>`iaptunneldestgroup-maximal-${uniqueId}` | updateMask: cidrs, fqdns |
| 5 | `DELETE` | `GET` `200` | `.../locations/us-central1/destGroups/`<br>`iaptunneldestgroup-maximal-${uniqueId}` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/destGroups/`<br>`iaptunneldestgroup-maximal-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iaptunneldestgroup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
