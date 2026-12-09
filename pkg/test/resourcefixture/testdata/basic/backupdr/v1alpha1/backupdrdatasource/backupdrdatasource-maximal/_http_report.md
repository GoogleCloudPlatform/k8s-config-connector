# HTTP Lifecycle Report: `backupdrdatasource-maximal`

- **Primary Resource:** `BackupDRDataSource` (`backupdr.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `backupdrdatasource-maximal-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e2ea0cf1dd7dbd54`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.labels.env` | **from:** `"dev"`<br>**to:** `"prod"` | Yes (#8 `PATCH`) | Yes |
| `spec.labels.owner` | **from:** `"dev-team"`<br>**to:** `"prod-team"` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BackupDRBackupVault` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-maximal-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `PATCH` `200` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-maximal-${uniqueId}`<br>`?allowMissing=true` | LRO: update -> done (#6)<br>Created resource |
| 7 | `UPDATE` | `GET` `200` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-maximal-${uniqueId}` | Pre-update read |
| 8 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-maximal-${uniqueId}` | LRO: update -> done (#9)<br>updateMask: labels |
| 10 | `DELETE` | `GET` `200` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-maximal-${uniqueId}` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_backupdrdatasource-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
