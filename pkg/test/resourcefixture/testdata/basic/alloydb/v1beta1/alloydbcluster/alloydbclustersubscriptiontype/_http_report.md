# HTTP Lifecycle Report: `alloydbclustersubscriptiontype`

- **Primary Resource:** `AlloyDBCluster` (`alloydb.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `alloydbcluster-${uniqueId}`
- **Source Log:** `_http.log` (11 total HTTP entries, 2 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:1f184acffdef8224`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `metadata.labels.label-one` | **from:** `"value-one"`<br>**to:** `"value-two"` | Yes (#7 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 1 | `CREATE` |
| `Project` | 1 | `UPDATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `404` | `.../locations/southamerica-east1/clusters/`<br>`alloydbcluster-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../locations/southamerica-east1/`<br>`clusters`<br>`?clusterId=alloydbcluster-${uniqueId}` | LRO: create -> done (#4)<br>Created resource |
| 5 | `UPDATE` | `GET` `200` | `.../locations/southamerica-east1/clusters/`<br>`alloydbcluster-${uniqueId}` | Pre-update read |
| 7 | `UPDATE` | `PATCH` `200` | `.../locations/southamerica-east1/clusters/`<br>`alloydbcluster-${uniqueId}` | LRO: update -> done (#8)<br>updateMask: labels |
| 9 | `DELETE` | `GET` `200` | `.../locations/southamerica-east1/clusters/`<br>`alloydbcluster-${uniqueId}` | Pre-delete read |
| 10 | `DELETE` | `DELETE` `200` | `.../locations/southamerica-east1/clusters/`<br>`alloydbcluster-${uniqueId}` | LRO: delete -> done (#11)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_alloydbclustersubscriptiontype.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
