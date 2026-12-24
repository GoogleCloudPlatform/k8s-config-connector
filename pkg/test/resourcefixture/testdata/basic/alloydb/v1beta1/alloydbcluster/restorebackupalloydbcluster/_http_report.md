# HTTP Lifecycle Report: `restorebackupalloydbcluster`

- **Primary Resource:** `AlloyDBCluster` (`alloydb.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `restored-alloydbcluster-${uniqueId}`
- **Source Log:** `_http.log` (53 total HTTP entries, 41 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:13cd0eb02f373431`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `AlloyDBBackup` | 7 | `CREATE`, `DELETE` |
| `AlloyDBInstance` | 6 | `CREATE`, `DELETE` |
| `ComputeAddress` | 9 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `Project` | 5 | `CREATE`, `DELETE` |
| `ServiceNetworkingConnection` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `.../locations/europe-west4/clusters/`<br>`alloydbcluster-${uniqueId}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `.../locations/europe-west4/clusters`<br>`?clusterId=alloydbcluster-${uniqueId}` | LRO: create -> done (#7)<br>Created resource |
| 28 | `CREATE` | `GET` `404` | `.../locations/europe-west4/clusters/`<br>`restored-alloydbcluster-${uniqueId}` | Post-create eventual-consistency poll |
| 29 | `CREATE` | `POST` `200` | `.../locations/europe-west4/`<br>`clusters:restore` | LRO: create -> done (#30)<br>Composite create follow-up (`POST`) |
| 31 | `DELETE` | `GET` `200` | `.../locations/europe-west4/clusters/`<br>`restored-alloydbcluster-${uniqueId}` | Pre-delete read |
| 32 | `DELETE` | `DELETE` `200` | `.../locations/europe-west4/clusters/`<br>`restored-alloydbcluster-${uniqueId}` | LRO: delete -> done (#33)<br>Deleted resource |
| 48 | `DELETE` | `GET` `200` | `.../locations/europe-west4/clusters/`<br>`alloydbcluster-${uniqueId}` | Pre-delete read |
| 49 | `DELETE` | `DELETE` `200` | `.../locations/europe-west4/clusters/`<br>`alloydbcluster-${uniqueId}` | LRO: delete -> done (#50)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_restorebackupalloydbcluster.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
