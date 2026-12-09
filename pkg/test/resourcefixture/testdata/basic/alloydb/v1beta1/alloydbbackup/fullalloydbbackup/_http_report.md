# HTTP Lifecycle Report: `fullalloydbbackup`

- **Primary Resource:** `AlloyDBBackup` (`alloydb.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `alloydbbackup-${uniqueId} (resourceID: alloydbbackup${uniqueId})`
- **Source Log:** `_http.log` (63 total HTTP entries, 57 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:62f855bf338cf409`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `AlloyDBCluster` | 7 | `CREATE`, `DELETE` |
| `AlloyDBInstance` | 6 | `CREATE`, `DELETE` |
| `ComputeAddress` | 9 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `KMSCryptoKey` | 11 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |
| `Project` | 5 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |
| `ServiceNetworkingConnection` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 35 | `CREATE` | `GET` `404` | `.../locations/europe-west10/backups/`<br>`alloydbbackup${uniqueId}` | Pre-create existence check |
| 36 | `CREATE` | `POST` `200` | `.../locations/europe-west10/backups`<br>`?backupId=alloydbbackup${uniqueId}` | LRO: create -> done (#37)<br>Created resource |
| 38 | `CREATE` | `GET` `200` | `.../locations/europe-west10/backups/`<br>`alloydbbackup${uniqueId}` | Post-create read (matches `create.yaml`) |
| 39 | `DELETE` | `DELETE` `200` | `.../locations/europe-west10/backups/`<br>`alloydbbackup${uniqueId}` | LRO: delete -> done (#40)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_fullalloydbbackup.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
