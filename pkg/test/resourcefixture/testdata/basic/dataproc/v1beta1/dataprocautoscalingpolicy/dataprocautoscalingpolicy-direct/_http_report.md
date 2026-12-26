# HTTP Lifecycle Report: `dataprocautoscalingpolicy-direct`

- **Primary Resource:** `DataprocAutoscalingPolicy` (`dataproc.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `dataprocautoscalingpolicy-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ce346d368006588a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.basicAlgorithm.yarnConfig.`<br>`.gracefulDecommissionTimeout` | **from:** `"120s"`<br>**to:** `"60s"` | Yes (#4 `PUT`) | Yes |
| `spec.basicAlgorithm.yarnConfig.`<br>`.scaleDownFactor` | **from:** `0.5`<br>**to:** `0` | Yes (#4 `PUT`) | Yes |
| `spec.basicAlgorithm.yarnConfig.`<br>`.scaleUpFactor` | **from:** `0.4`<br>**to:** `0.5` | Yes (#4 `PUT`) | Yes |
| `spec.secondaryWorkerConfig.`<br>`.maxInstances` | **from:** `3`<br>**to:** `2` | Yes (#4 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../regions/us-central1/autoscalingPolicies/`<br>`dataprocautoscalingpolicy-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../regions/us-central1/`<br>`autoscalingPolicies` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../regions/us-central1/autoscalingPolicies/`<br>`dataprocautoscalingpolicy-${uniqueId}` | Pre-update read |
| 4 | `UPDATE` | `PUT` `200` | `.../regions/us-central1/autoscalingPolicies/`<br>`dataprocautoscalingpolicy-${uniqueId}` | Updated resource (`PUT`) |
| 5 | `DELETE` | `GET` `200` | `.../regions/us-central1/autoscalingPolicies/`<br>`dataprocautoscalingpolicy-${uniqueId}` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `.../regions/us-central1/autoscalingPolicies/`<br>`dataprocautoscalingpolicy-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataprocautoscalingpolicy-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
