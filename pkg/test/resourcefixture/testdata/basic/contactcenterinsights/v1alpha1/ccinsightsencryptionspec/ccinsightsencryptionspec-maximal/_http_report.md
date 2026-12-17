# HTTP Lifecycle Report: `ccinsightsencryptionspec-maximal`

- **Primary Resource:** `CCInsightsEncryptionSpec` (`contactcenterinsights.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ccinsightsencryptionspec-maximal-${uniqueId}`
- **Source Log:** `_http.log` (29 total HTTP entries, 25 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:274c92f79064be91`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 20 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 15 | `CREATE` | `GET` `200` | `.../locations/asia-northeast1/`<br>`encryptionSpec` | Pre-create read |
| 16 | `CREATE` | `POST` `200` | `.../locations/asia-northeast1/`<br>`encryptionSpec:initialize` | LRO: create -> done (#17)<br>Created resource |
| 18 | `CREATE` | `GET` `200` | `.../locations/asia-northeast1/`<br>`encryptionSpec` | Post-create read (matches `create.yaml`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_ccinsightsencryptionspec-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
