# HTTP Lifecycle Report: `taskscmekconfig-minimal`

- **Primary Resource:** `TasksCMEKConfig` (`cloudtasks.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `taskscmekconfig-${uniqueId}`
- **Source Log:** `_http.log` (34 total HTTP entries, 29 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9313c6dc2b9cd0c7`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.kmsKeyRef` | **from:** `"kmscryptokey1-${uniqueId}"`<br>**to:** `"kmscryptokey2-${uniqueId}"` | Yes (#20 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 24 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 17 | `CREATE` | `GET` `200` | `.../locations/us-central1/cmekConfig` | Pre-create read |
| 18 | `CREATE` | `PATCH` `200` | `.../locations/us-central1/cmekConfig` | Created resource |
| 19 | `UPDATE` | `GET` `200` | `.../locations/us-central1/cmekConfig` | Pre-update read |
| 20 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/cmekConfig` | updateMask: kmsKey |
| 21 | `DELETE` | `GET` `200` | `.../locations/us-central1/cmekConfig` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_taskscmekconfig-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
