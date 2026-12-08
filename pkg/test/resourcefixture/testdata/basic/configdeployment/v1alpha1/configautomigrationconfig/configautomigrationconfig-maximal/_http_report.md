# HTTP Lifecycle Report: `configautomigrationconfig-maximal`

- **Primary Resource:** `ConfigAutoMigrationConfig` (`configdeployment.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `configautomigrationconfig-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9c93371556f2dc28`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.autoMigrationEnabled` | **from:** `true`<br>**to:** `false` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../locations/us-central1/`<br>`autoMigrationConfig` | Pre-create read |
| 2 | `CREATE` | `PATCH` `200` | `.../locations/us-central1/`<br>`autoMigrationConfig` | LRO: update -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/us-central1/`<br>`autoMigrationConfig` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/`<br>`autoMigrationConfig` | LRO: update -> done (#6)<br>updateMask: autoMigrationEnabled |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-central1/`<br>`autoMigrationConfig` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_configautomigrationconfig-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
