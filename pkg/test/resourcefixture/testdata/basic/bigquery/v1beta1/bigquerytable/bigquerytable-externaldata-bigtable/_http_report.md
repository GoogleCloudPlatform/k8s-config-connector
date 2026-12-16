# HTTP Lifecycle Report: `bigquerytable-externaldata-bigtable`

- **Primary Resource:** `BigQueryTable` (`bigquery.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigquerytable-${uniqueId}`
- **Source Log:** `_http.log` (44 total HTTP entries, 29 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:5bb931f8fc9a51c1`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A BigQuery external table backed by Bigtable."`<br>**to:** `"An updated BigQuery external table backed by Bigtable."` | Yes (#29 `PUT`) | Yes |
| `spec.externalDataConfiguration.`<br>`.bigtableOptions.columnFamilies` | **from:** `[{"columns": [{"encoding": "BINARY", "fieldName": "col_one", ...`<br>**to:** `[{"columns": [{"encoding": "BINARY", "fieldName": "col_one", ...` | Yes (#29 `PUT`) | Yes |
| `spec.externalDataConfiguration.`<br>`.bigtableOptions.`<br>`.ignoreUnspecifiedColumnFamilies` | **from:** `true`<br>**to:** `false` | Yes (#29 `PUT`) | Yes |
| `spec.externalDataConfiguration.`<br>`.bigtableOptions.`<br>`.outputColumnFamiliesAsJson` | **from:** `false`<br>**to:** `true` | Yes (#29 `PUT`) | Yes |
| `spec.externalDataConfiguration.`<br>`.bigtableOptions.`<br>`.readRowkeyAsString` | **from:** `true`<br>**to:** `false` | Yes (#29 `PUT`) | Yes |
| `spec.friendlyName` | **from:** `"BigQuery Bigtable External Table"`<br>**to:** `"BigQuery Bigtable External Table Updated"` | Yes (#29 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryDataset` | 5 | `CREATE`, `DELETE` |
| `BigtableInstance` | 6 | `CREATE`, `DELETE` |
| `BigtableSchemaBundle` | 18 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListInstances` | Pre-create read |
| 8 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Pre-create read |
| 10 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Pre-create read |
| 11 | `CREATE` | `GRPC` `404` | `/google.bigtable.admin.v2.BigtableTableAdmin/`<br>`GetTable` | Pre-create existence check |
| 12 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableTableAdmin/`<br>`CreateTable` | Created resource |
| 13 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableTableAdmin/`<br>`GetTable` | Post-create read (matches `create.yaml`) |
| 26 | `CREATE` | `GET` `404` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Post-create eventual-consistency poll |
| 27 | `CREATE` | `POST` `200` | `.../datasets/${datasetID}/tables` | Composite create follow-up (`POST`) |
| 28 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Pre-update read |
| 29 | `UPDATE` | `PUT` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Updated resource (`PUT`) |
| 30 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 31 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}/tables/`<br>`bigquerytable-${uniqueId}` | Deleted resource |
| 38 | `DELETE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableTableAdmin/`<br>`GetTable` | Pre-delete read |
| 39 | `DELETE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableTableAdmin/`<br>`DeleteTable` | Deleted resource |
| 41 | `DELETE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerytable-externaldata-bigtable.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
