# HTTP Lifecycle Report: `dataproccluster-driverpool`

- **Primary Resource:** `DataprocCluster` (`dataproc.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `dataproccluster-${uniqueId}`
- **Source Log:** `_http.log` (26 total HTTP entries, 15 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:cf28801937f5bdf7`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `metadata.labels.label-one` | **from:** `"value-one"`<br>**to:** `"new-value"` | Yes (#14 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `GET` `404` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Pre-create existence check |
| 4 | `CREATE` | `POST` `200` | `.../regions/us-central1/clusters` | LRO: create -> done (#5)<br>Created resource |
| 6 | `CREATE` | `GET` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 13 | `UPDATE` | `GET` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Pre-update read |
| 14 | `UPDATE` | `PATCH` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | LRO: update -> done (#15)<br>updateMask: labels |
| 16 | `UPDATE` | `GET` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 18 | `DELETE` | `GET` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Pre-delete read |
| 19 | `DELETE` | `DELETE` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | LRO: delete -> done (#20)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataproccluster-driverpool.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
