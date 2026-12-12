# HTTP Lifecycle Report: `computepreviewfeature-minimal`

- **Primary Resource:** `ComputePreviewFeature` (`compute.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `computepreviewfeature-minimal-${uniqueId} (resourceID: ai-zones-visibility)`
- **Source Log:** `_http.log` (3 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:e63034766e558f4f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.activationStatus` | **from:** *(unset)*<br>**to:** `"ENABLED"` | Yes (#2 `PATCH`) | Yes |
| `spec.rolloutOperation.`<br>`.rolloutInput.`<br>`.predefinedRolloutPlan` | **from:** *(unset)*<br>**to:** `"ROLLOUT_PLAN_FAST_ROLLOUT"` | Yes (#2 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../global/previewFeatures/`<br>`ai-zones-visibility` | Pre-create read |
| 2 | `UPDATE` | `PATCH` `200` | `.../global/previewFeatures/`<br>`ai-zones-visibility` | LRO: update -> done (sync)<br>Updated resource (`PATCH`) |
| 3 | `UPDATE` | `GET` `200` | `.../global/previewFeatures/`<br>`ai-zones-visibility` | Post-update read (matches `update.yaml`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computepreviewfeature-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
