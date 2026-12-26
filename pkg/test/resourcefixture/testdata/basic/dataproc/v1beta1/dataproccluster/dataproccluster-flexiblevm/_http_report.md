# HTTP Lifecycle Report: `dataproccluster-flexiblevm`

- **Primary Resource:** `DataprocCluster` (`dataproc.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `dataproccluster-${uniqueId}`
- **Source Log:** `_http.log` (20 total HTTP entries, 11 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:8d3f73484c505115`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `metadata.labels.label-one` | **from:** `"value-one"`<br>**to:** `"new-value"` | Yes (#15 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 11 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 11 | `CREATE` | `GET` `404` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Pre-create existence check |
| 12 | `CREATE` | `POST` `200` | `.../regions/us-central1/clusters` | LRO: create -> done (#13)<br>Created resource |
| 14 | `CREATE` | `GET` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 15 | `UPDATE` | `PATCH` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | LRO: update -> done (#16)<br>updateMask: labels |
| 17 | `DELETE` | `GET` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `DELETE` `200` | `.../regions/us-central1/clusters/`<br>`dataproccluster-${uniqueId}` | LRO: delete -> done (#19)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataproccluster-flexiblevm.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
