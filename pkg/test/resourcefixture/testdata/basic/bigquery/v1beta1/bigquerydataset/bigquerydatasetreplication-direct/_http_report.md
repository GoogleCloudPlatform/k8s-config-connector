# HTTP Lifecycle Report: `bigquerydatasetreplication-direct`

- **Primary Resource:** `BigQueryDataset` (`bigquery.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigquerydatasetcrr${uniqueId}`
- **Source Log:** `_http.log` (60 total HTTP entries, 46 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:71a36216044d10c2`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Cross-region replicated BigQuery dataset"`<br>**to:** `"Cross-region replicated BigQuery dataset updated"` | Yes (#33 `PATCH`) | Yes |
| `spec.friendlyName` | **from:** `"bigquerydataset-replicated"`<br>**to:** `"bigquerydataset-replicated-updated"` | Yes (#33 `PATCH`) | Yes |
| `spec.replicas` | **from:** `[{"id": "us-replica", "location": "US", "replicaOptions": {"d...`<br>**to:** `[{"id": "us-replica", "location": "US", "replicaOptions": {"d...` | Yes (#33 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 33 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 12 | `CREATE`, `DELETE` |
| `Service` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 29 | `CREATE` | `GET` `404` | `.../datasets/${datasetID}`<br>`?datasetView=BASIC_REPLICA_METADATA_VIEW` | Pre-create existence check |
| 30 | `CREATE` | `POST` `200` | `.../datasets` | Created resource |
| 31 | `CREATE` | `GET` `200` | `.../datasets/${datasetID}`<br>`?datasetView=BASIC_REPLICA_METADATA_VIEW` | Post-create read (matches `create.yaml`) |
| 32 | `CREATE` | `GET` `200` | `.../datasets/${datasetID}`<br>`?datasetView=BASIC_REPLICA_METADATA_VIEW` | Post-create read (matches `create.yaml`) |
| 33 | `UPDATE` | `PATCH` `200` | `.../datasets/${datasetID}` | Updated resource (`PATCH`) |
| 34 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}`<br>`?datasetView=BASIC_REPLICA_METADATA_VIEW` | Post-update read (matches `update.yaml`) |
| 35 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}`<br>`?datasetView=BASIC_REPLICA_METADATA_VIEW` | Post-update read (matches `update.yaml`) |
| 36 | `UPDATE` | `GET` `200` | `.../datasets/${datasetID}`<br>`?accessPolicyVersion=3&datasetView=BASIC_REPLICA_METADATA_VIEW` | Post-update read (matches `update.yaml`) |
| 37 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}`<br>`?datasetView=BASIC_REPLICA_METADATA_VIEW` | Pre-delete read |
| 38 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}/tables`<br>`?maxResults=1` | Pre-delete read |
| 39 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}/routines`<br>`?maxResults=1` | Pre-delete read |
| 40 | `DELETE` | `GET` `200` | `.../datasets/${datasetID}/models`<br>`?maxResults=1` | Pre-delete read |
| 41 | `DELETE` | `PATCH` `200` | `.../datasets/${datasetID}` | Teardown (`PATCH`) |
| 42 | `DELETE` | `DELETE` `204` | `.../datasets/${datasetID}`<br>`?deleteContents=false` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigquerydatasetreplication-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`204 No Content`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
