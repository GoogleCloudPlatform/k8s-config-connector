# HTTP Lifecycle Report: `backupdrdatasource-minimal`

- **Primary Resource:** `BackupDRDataSource` (`backupdr.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `backupdrdatasource-minimal-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9c27b1883539afcc`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BackupDRBackupVault` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-minimal-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `PATCH` `200` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-minimal-${uniqueId}`<br>`?allowMissing=true` | LRO: update -> done (#6)<br>Created resource |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-central1/backupVaults/backupdrbackupvault-${uniqueId}/dataSources/`<br>`backupdrdatasource-minimal-${uniqueId}` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_backupdrdatasource-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
