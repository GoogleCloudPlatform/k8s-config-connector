# HTTP Lifecycle Report: `firebasewebappautogen`

- **Primary Resource:** `FirebaseWebApp` (`firebase.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `firebasewebapp-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d4f7fc2b6bc0149a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Display Name Basic"`<br>**to:** `"Display Name Basic Updated"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../webApps` | LRO: create -> done (#2..#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../webApps/`<br>`1:${projectNumber}:web:d845db9c6118f7948b7d90` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `PATCH` `200` | `.../webApps/`<br>`1:${projectNumber}:web:d845db9c6118f7948b7d90` | updateMask: displayName |
| 6 | `UPDATE` | `GET` `200` | `.../webApps/`<br>`1:${projectNumber}:web:d845db9c6118f7948b7d90` | Post-update read (matches `update.yaml`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_firebasewebappautogen.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
