# HTTP Lifecycle Report: `databasemigrationconversionworkspace-maximal`

- **Primary Resource:** `DatabaseMigrationConversionWorkspace` (`datamigration.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `db-mw-max-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:3b37173504ff496a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Maximal Conversion Workspace"`<br>**to:** `"Maximal Conversion Workspace Updated"` | Yes (#5 `GRPC`) | Yes |
| `spec.globalSettings.`<br>`.convert_foreign_key_to_interleave` | **from:** `"true"`<br>**to:** `"false"` | Yes (#5 `GRPC`) | Yes |
| `spec.globalSettings.`<br>`.skip_triggers` | **from:** `"false"`<br>**to:** `"true"` | Yes (#5 `GRPC`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `404` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`GetConversionWorkspace` | Pre-create existence check |
| 2 | `CREATE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`CreateConversionWorkspace` | LRO: create -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`GetConversionWorkspace` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`UpdateConversionWorkspace` | LRO: update -> done (#6)<br>updateMask: displayName, globalSettings |
| 7 | `UPDATE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`GetConversionWorkspace` | Post-update read (matches `update.yaml`) |
| 8 | `DELETE` | `GRPC` `200` | `/google.cloud.clouddms.v1.DataMigrationService/`<br>`DeleteConversionWorkspace` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_databasemigrationconversionworkspace-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
