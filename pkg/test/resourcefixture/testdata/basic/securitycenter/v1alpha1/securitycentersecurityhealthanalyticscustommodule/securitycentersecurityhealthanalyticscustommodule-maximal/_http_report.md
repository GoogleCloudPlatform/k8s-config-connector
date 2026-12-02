# HTTP Lifecycle Report: `securitycentersecurityhealthanalyticscustommodule-maximal`

- **Primary Resource:** `SecuritycenterSecurityHealthAnalyticsCustomModule` (`securitycenter.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `scsha-max-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:74fff3b0d115ef54`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.customConfig.customOutput.`<br>`.properties` | **from:** `[{"name": "bucket_name", "valueExpression": {"expression": "r...`<br>**to:** `[{"name": "bucket_name", "valueExpression": {"expression": "r...` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.description` | **from:** `"Maximal custom module description"`<br>**to:** `"Updated custom module description"` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.recommendation` | **from:** `"Review storage bucket class"`<br>**to:** `"Updated recommendation steps"` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.severity` | **from:** `"HIGH"`<br>**to:** `"CRITICAL"` | Yes (#3 `PATCH`) | Yes |
| `spec.enablementState` | **from:** `"ENABLED"`<br>**to:** `"DISABLED"` | Yes (#3 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../securityHealthAnalyticsSettings/`<br>`customModules` | Created resource |
| 2 | `UPDATE` | `GET` `200` | `.../securityHealthAnalyticsSettings/customModules/`<br>`1061236012845705522` | Pre-update read |
| 3 | `UPDATE` | `PATCH` `200` | `.../securityHealthAnalyticsSettings/customModules/`<br>`1061236012845705522` | updateMask: customConfig, enablementState |
| 4 | `DELETE` | `GET` `200` | `.../securityHealthAnalyticsSettings/customModules/`<br>`1061236012845705522` | Pre-delete read |
| 5 | `DELETE` | `DELETE` `200` | `.../securityHealthAnalyticsSettings/customModules/`<br>`1061236012845705522` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 5/5 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycentersecurityhealthanalyticscustommodule-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
