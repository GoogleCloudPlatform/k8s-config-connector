# HTTP Lifecycle Report: `netappbackup-maximal`

- **Primary Resource:** `NetAppBackup` (`netapp.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `netappbackup-maximal-${uniqueId}`
- **Source Log:** `_http.log` (33 total HTTP entries, 24 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:362a60ffbc26b6dd`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Initial description for maximal NetAppBackup"`<br>**to:** `"Updated description for maximal NetAppBackup"` | Yes (#18 `PATCH`) | Yes |
| `spec.labels.backup-tier` | **from:** `"standard"`<br>**to:** `"premium"` | Yes (#18 `PATCH`) | Yes |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"staging"` | Yes (#18 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `NetAppBackupVault` | 9 | `CREATE`, `DELETE` |
| `NetAppStoragePool` | 8 | `CREATE`, `DELETE` |
| `NetAppVolume` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 11 | `CREATE` | `GET` `404` | `.../locations/us-central1/backupVaults/netappbackup-dep-vault-${uniqueId}/backups/`<br>`netappbackup-maximal-${uniqueId}` | Pre-create existence check |
| 12 | `CREATE` | `POST` `200` | `.../locations/us-central1/backupVaults/netappbackup-dep-vault-${uniqueId}/`<br>`backups`<br>`?backupId=netappbackup-maximal-${uniqueId}` | LRO: create -> done (#16)<br>Created resource |
| 17 | `UPDATE` | `GET` `200` | `.../locations/us-central1/backupVaults/netappbackup-dep-vault-${uniqueId}/backups/`<br>`netappbackup-maximal-${uniqueId}` | Pre-update read |
| 18 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/backupVaults/netappbackup-dep-vault-${uniqueId}/backups/`<br>`netappbackup-maximal-${uniqueId}` | LRO: update -> done (#19)<br>updateMask: description, labels |
| 20 | `DELETE` | `GET` `200` | `.../locations/us-central1/backupVaults/netappbackup-dep-vault-${uniqueId}/backups/`<br>`netappbackup-maximal-${uniqueId}` | Pre-delete read |
| 21 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/backupVaults/netappbackup-dep-vault-${uniqueId}/backups/`<br>`netappbackup-maximal-${uniqueId}` | LRO: delete -> done (#24)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_netappbackup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
