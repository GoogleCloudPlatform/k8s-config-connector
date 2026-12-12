# HTTP Lifecycle Report: `firebaseandroidappautogen`

- **Primary Resource:** `FirebaseAndroidApp` (`firebase.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `firebaseandroidapp-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2a5f5a9739297580`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Display Name Basic"`<br>**to:** `"Display Name Basic Updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.sha1Hashes` | **from:** `["2145bdf698b8715039bd0e83f2069bed435ac21c"]`<br>**to:** `["2145bdf698b8715039bd0e83f2069bed435ac21c", "3145bdf698b8715...` | Yes (#5 `PATCH`) | Yes |
| `spec.sha256Hashes` | **from:** `["2145bdf698b8715039bd0e83f2069bed435ac21ca1b2c3d4e5f61234567...`<br>**to:** `["2145bdf698b8715039bd0e83f2069bed435ac21ca1b2c3d4e5f61234567...` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../androidApps` | LRO: create -> done (#2..#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../androidApps/`<br>`1:${projectNumber}:android:e0ec16c940d75f1d8b7d90` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `PATCH` `200` | `.../androidApps/`<br>`1:${projectNumber}:android:e0ec16c940d75f1d8b7d90` | updateMask: displayName, sha1Hashes, sha256Hashes |
| 6 | `UPDATE` | `GET` `200` | `.../androidApps/`<br>`1:${projectNumber}:android:e0ec16c940d75f1d8b7d90` | Post-update read (matches `update.yaml`) |
| 7 | `DELETE` | `POST` `200` | `.../androidApps/`<br>`1:${projectNumber}:android:e0ec16c940d75f1d8b7d90:remove` | LRO: create -> done (sync)<br>Teardown (`POST`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_firebaseandroidappautogen.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
