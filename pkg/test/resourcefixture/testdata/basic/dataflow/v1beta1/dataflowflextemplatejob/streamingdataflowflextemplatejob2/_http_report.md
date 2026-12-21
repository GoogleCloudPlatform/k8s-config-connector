# HTTP Lifecycle Report: `streamingdataflowflextemplatejob2`

- **Primary Resource:** `DataflowFlexTemplateJob` (`dataflow.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `streamingdataflowflextemplatejob2-${uniqueId}`
- **Source Log:** `_http.log` (23 total HTTP entries, 11 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:285c0ee5f9758da6`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.additionalUserLabels.`<br>`.user-label-key` | **from:** `"user-label-val1"`<br>**to:** `"user-label-val2"` | Yes (#12 `POST`) | Yes |
| `spec.containerSpecGcsPath` | **from:** `"gs://dataflow-templates-us-central1/2024-07-23-00_RC00/flex/...`<br>**to:** `"gs://dataflow-templates-us-central1/2024-08-06-00_RC00/flex/...` | Yes (#12 `POST`) | Yes |
| `spec.parameters.outputDirectory` | **from:** `"gs://bucket-dataflow-output-${uniqueId}/path1"`<br>**to:** `"gs://bucket-dataflow-output-${uniqueId}/path2"` | Yes (#12 `POST`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `PubSubSubscription` | 6 | `CREATE`, `DELETE` |
| `PubSubTopic` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 8 | `CREATE` | `POST` `200` | `.../locations/us-central1/`<br>`flexTemplates:launch` | Created resource |
| 9 | `CREATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Post-create read (matches `create.yaml`) |
| 10 | `CREATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Post-create read (matches `create.yaml`) |
| 11 | `CREATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Post-create read (matches `create.yaml`) |
| 12 | `UPDATE` | `POST` `200` | `.../locations/us-central1/`<br>`flexTemplates:launch` | Updated resource (`POST`) |
| 13 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Post-update read (matches `update.yaml`) |
| 14 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Post-update read (matches `update.yaml`) |
| 15 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Post-update read (matches `update.yaml`) |
| 16 | `DELETE` | `PUT` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Teardown (`PUT`) |
| 17 | `DELETE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Pre-delete read |
| 18 | `DELETE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Pre-delete read |
| 19 | `DELETE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}`<br>`?view=JOB_VIEW_SUMMARY` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`POST`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_streamingdataflowflextemplatejob.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
