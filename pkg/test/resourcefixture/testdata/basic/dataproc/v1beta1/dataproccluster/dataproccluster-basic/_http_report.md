# HTTP Lifecycle Report: `dataproccluster-basic`

- **Primary Resource:** `DataprocCluster` (`dataproc.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `dataproccluster-${uniqueId}`
- **Source Log:** `_http.log` (18 total HTTP entries, 9 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0b65a592950610f6`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `metadata.labels.label-one` | **from:** `"value-one"`<br>**to:** `"new-value"` | Yes (#10 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DataprocAutoscalingPolicy` | 6 | `CREATE`, `DELETE` |
| `IAMPolicy` | 3 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 6 | `CREATE` | `GET` `404` | `.../regions/us-east1/clusters/`<br>`dataproccluster-${uniqueId}` | Pre-create existence check |
| 7 | `CREATE` | `POST` `200` | `.../regions/us-east1/clusters` | LRO: create -> done (#8)<br>Created resource |
| 9 | `CREATE` | `GET` `200` | `.../regions/us-east1/clusters/`<br>`dataproccluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 10 | `UPDATE` | `PATCH` `200` | `.../regions/us-east1/clusters/`<br>`dataproccluster-${uniqueId}` | LRO: update -> done (#11)<br>updateMask: labels |
| 12 | `DELETE` | `GET` `200` | `.../regions/us-east1/clusters/`<br>`dataproccluster-${uniqueId}` | Pre-delete read |
| 13 | `DELETE` | `DELETE` `200` | `.../regions/us-east1/clusters/`<br>`dataproccluster-${uniqueId}` | LRO: delete -> done (#14)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataproccluster-basic.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
