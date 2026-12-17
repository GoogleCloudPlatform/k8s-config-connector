# HTTP Lifecycle Report: `spannerinstance-advanced-autoscaling-direct`

- **Primary Resource:** `SpannerInstance` (`spanner.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `spannerinstance-${uniqueId}`
- **Source Log:** `_http.log` (8 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:8870e44482cb44bd`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.autoscalingConfig.`<br>`.asymmetricAutoscalingOptions` | **from:** `[{"overrides": {"autoscalingLimits": {"maxNodes": 2, "minNode...`<br>**to:** `[{"overrides": {"autoscalingLimits": {"maxProcessingUnits": 4...` | Yes (#5 `PATCH`) | Yes |
| `spec.autoscalingConfig.`<br>`.autoscalingLimits.maxNodes` | **from:** `2`<br>**to:** *(unset)* | Yes (#5 `PATCH`) | Yes |
| `spec.autoscalingConfig.`<br>`.autoscalingLimits.`<br>`.maxProcessingUnits` | **from:** *(unset)*<br>**to:** `4000` | Yes (#5 `PATCH`) | Yes |
| `spec.autoscalingConfig.`<br>`.autoscalingLimits.minNodes` | **from:** `1`<br>**to:** *(unset)* | Yes (#5 `PATCH`) | Yes |
| `spec.autoscalingConfig.`<br>`.autoscalingLimits.`<br>`.minProcessingUnits` | **from:** *(unset)*<br>**to:** `2000` | Yes (#5 `PATCH`) | Yes |
| `spec.autoscalingConfig.`<br>`.autoscalingTargets.`<br>`.highPriorityCpuUtilizationPercent` | **from:** `65`<br>**to:** `70` | Yes (#5 `PATCH`) | Yes |
| `spec.autoscalingConfig.`<br>`.autoscalingTargets.`<br>`.storageUtilizationPercent` | **from:** `80`<br>**to:** `85` | Yes (#5 `PATCH`) | Yes |
| `spec.autoscalingConfig.`<br>`.autoscalingTargets.`<br>`.totalCPUUtilizationPercent` | **from:** `75`<br>**to:** `80` | Yes (#5 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Advanced Autoscaling Instance"`<br>**to:** `"Adv Autoscaling Instance Upd"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../instances/`<br>`spannerinstance-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../instances` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../instances/`<br>`spannerinstance-${uniqueId}` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../instances/`<br>`spannerinstance-${uniqueId}` | LRO: update -> done (#6)<br>Updated resource (`PATCH`) |
| 7 | `DELETE` | `GET` `200` | `.../instances/`<br>`spannerinstance-${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../instances/`<br>`spannerinstance-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 9/9 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_spannerinstance-advanced-autoscaling-direct.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
