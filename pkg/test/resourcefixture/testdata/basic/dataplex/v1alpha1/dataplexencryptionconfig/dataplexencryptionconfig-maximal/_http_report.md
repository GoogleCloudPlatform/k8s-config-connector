# HTTP Lifecycle Report: `dataplexencryptionconfig-maximal`

- **Primary Resource:** `DataplexEncryptionConfig` (`dataplex.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dataplexencryptionconfig-maximal-${uniqueId} (resourceID: default)`
- **Source Log:** `_http.log` (21 total HTTP entries, 17 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d1ed2acf1f6451a8`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 12 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 11 | `CREATE` | `GET` `404` | `.../locations/europe-west2/encryptionConfigs/`<br>`default` | Pre-create existence check |
| 12 | `CREATE` | `POST` `200` | `.../locations/europe-west2/`<br>`encryptionConfigs`<br>`?encryptionConfigId=default` | LRO: create -> done (#13)<br>Created resource |
| 14 | `DELETE` | `GET` `200` | `.../locations/europe-west2/encryptionConfigs/`<br>`default` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataplexencryptionconfig-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
