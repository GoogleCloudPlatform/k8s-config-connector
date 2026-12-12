# HTTP Lifecycle Report: `dialogflowencryptionspec-minimal`

- **Primary Resource:** `DialogflowEncryptionSpec` (`dialogflow.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowencryptionspec-min-${uniqueId}`
- **Source Log:** `_http.log` (29 total HTTP entries, 22 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d47e9af0742b0fab`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 16 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 5 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 13 | `CREATE` | `GET` `200` | `.../locations/australia-southeast1/`<br>`encryptionSpec` | Pre-create read |
| 14 | `CREATE` | `POST` `200` | `.../locations/australia-southeast1/`<br>`encryptionSpec:initialize` | LRO: create -> done (#16)<br>Created resource |
| 17 | `CREATE` | `GET` `200` | `.../locations/australia-southeast1/`<br>`encryptionSpec` | Post-create read (matches `create.yaml`) |
| 18 | `CREATE` | `GET` `200` | `.../locations/australia-southeast1/`<br>`encryptionSpec` | Post-create read (matches `create.yaml`) |
| 19 | `DELETE` | `GET` `200` | `.../locations/australia-southeast1/`<br>`encryptionSpec` | Pre-delete read |
| 20 | `DELETE` | `GET` `200` | `.../locations/australia-southeast1/`<br>`encryptionSpec` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowencryptionspec-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
