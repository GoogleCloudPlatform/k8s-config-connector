# HTTP Lifecycle Report: `computeglobalfrontendsetting-maximal`

- **Primary Resource:** `ComputeGlobalFrontendSetting` (`compute.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `computeglobalfrontendsetting-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:047e431fb52f9de3`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.bundleType` | **from:** `"GLOBAL_FRONT_END"`<br>**to:** `"INDIVIDUAL"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../global/${globalID}` | Pre-create read |
| 2 | `CREATE` | `PATCH` `200` | `.../global/${globalID}` | Created resource |
| 3 | `CREATE` | `POST` `200` | `.../global/operations/${operationID}/`<br>`wait` | LRO: patch -> done (sync)<br>Composite create follow-up (`POST`) |
| 4 | `CREATE` | `GET` `200` | `.../global/${globalID}` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `PATCH` `200` | `.../global/${globalID}` | updateMask: bundle_type |
| 6 | `UPDATE` | `POST` `200` | `.../global/operations/${operationID}/`<br>`wait` | LRO: patch -> done (sync)<br>Updated resource (`POST`) |
| 7 | `UPDATE` | `GET` `200` | `.../global/${globalID}` | Post-update read (matches `update.yaml`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent across 2 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computeglobalfrontendsetting-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
