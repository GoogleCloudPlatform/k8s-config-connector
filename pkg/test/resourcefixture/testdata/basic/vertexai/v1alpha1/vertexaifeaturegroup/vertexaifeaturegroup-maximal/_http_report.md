# HTTP Lifecycle Report: `vertexaifeaturegroup-maximal`

- **Primary Resource:** `VertexAIFeatureGroup` (`vertexai.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `vertexaifeaturegroupmaximal${uniqueId}`
- **Source Log:** `_http.log` (16 total HTTP entries, 10 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:47a40887c9ed4360`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A maximal Vertex AI Feature Group"`<br>**to:** `"An updated maximal Vertex AI Feature Group"` | Yes (#10 `PATCH`) | Yes |
| `spec.labels.environment` | **from:** `"production"`<br>**to:** `"staging"` | Yes (#10 `PATCH`) | Yes |
| `spec.labels.label-one` | **from:** `"value-one"`<br>**to:** `"value-two"` | Yes (#10 `PATCH`) | Yes |
| `spec.labels.label-three` | **from:** *(unset)*<br>**to:** `"value-three"` | Yes (#10 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `BigQueryDataset` | 5 | `CREATE`, `DELETE` |
| `BigQueryTable` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `.../locations/us-central1/featureGroups/`<br>`vertexaifeaturegroupmaximal${uniqueId}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `.../locations/us-central1/`<br>`featureGroups`<br>`?featureGroupId=vertexaifeaturegroupmaximal${uniqueId}` | LRO: create -> done (sync)<br>Created resource |
| 9 | `CREATE` | `GET` `200` | `.../locations/us-central1/featureGroups/`<br>`vertexaifeaturegroupmaximal${uniqueId}` | Post-create read (matches `create.yaml`) |
| 10 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/featureGroups/`<br>`vertexaifeaturegroupmaximal${uniqueId}` | LRO: update -> done (sync)<br>updateMask: description, labels |
| 11 | `UPDATE` | `GET` `200` | `.../locations/us-central1/featureGroups/`<br>`vertexaifeaturegroupmaximal${uniqueId}` | Post-update read (matches `update.yaml`) |
| 12 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/featureGroups/`<br>`vertexaifeaturegroupmaximal${uniqueId}` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_vertexaifeaturegroup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
