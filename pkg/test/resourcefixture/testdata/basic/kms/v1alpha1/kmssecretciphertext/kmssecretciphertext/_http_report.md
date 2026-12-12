# HTTP Lifecycle Report: `kmssecretciphertext`

- **Primary Resource:** `KMSSecretCiphertext` (`kms.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `kmssecretciphertext-${uniqueId}`
- **Source Log:** `_http.log` (12 total HTTP entries, 11 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d2d34062e983f5ae`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 6 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `POST` `200` | `.../locations/us-central1/keyRings/kmssecretciphertext-${uniqueId}/cryptoKeys/`<br>`kmssecretciphertext-${uniqueId}:encrypt` | Created resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_kmssecretciphertext.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
