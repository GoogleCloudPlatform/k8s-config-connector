# HTTP Lifecycle Report: `securitycentermanagementsecurityhealthanalyticscustommodule-maximal`

- **Primary Resource:** `SecurityCenterManagementSecurityHealthAnalyticsCustomModule` (`securitycentermanagement.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `sccshacm-max-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:151de118f34b415d`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.customConfig.customOutput.`<br>`.properties` | **from:** `[{"name": "rotation_period", "valueExpression": {"description...`<br>**to:** `[{"name": "rotation_period", "valueExpression": {"description...` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.description` | **from:** `"Maximal Security Health Analytics custom module description."`<br>**to:** `"Updated maximal Security Health Analytics custom module desc...` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.predicate.`<br>`.description` | **from:** `"Checks whether key rotation period exceeds 30 days"`<br>**to:** `"Checks whether key rotation period exceeds 60 days"` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.predicate.`<br>`.expression` | **from:** `"resource.rotationPeriod \u003e duration('2592000s')"`<br>**to:** `"resource.rotationPeriod \u003e duration('5184000s')"` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.predicate.`<br>`.location` | **from:** `"predicate.cel"`<br>**to:** `"predicate_updated.cel"` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.predicate.`<br>`.title` | **from:** `"Rotation Period Predicate"`<br>**to:** `"Updated Rotation Period Predicate"` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.recommendation` | **from:** `"Maximal Security Health Analytics custom module recommendati...`<br>**to:** `"Updated maximal Security Health Analytics custom module reco...` | Yes (#3 `PATCH`) | Yes |
| `spec.customConfig.severity` | **from:** `"HIGH"`<br>**to:** `"MEDIUM"` | Yes (#3 `PATCH`) | Yes |
| `spec.enablementState` | **from:** `"ENABLED"`<br>**to:** `"DISABLED"` | Yes (#3 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../locations/global/`<br>`securityHealthAnalyticsCustomModules` | Created resource |
| 2 | `UPDATE` | `GET` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`9820030160647834836` | Pre-update read |
| 3 | `UPDATE` | `PATCH` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`9820030160647834836` | updateMask: customConfig, enablementState |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`9820030160647834836` | Post-update read (matches `update.yaml`) |
| 5 | `DELETE` | `DELETE` `200` | `.../locations/global/securityHealthAnalyticsCustomModules/`<br>`9820030160647834836` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 9/9 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycentermanagementsecurityhealthanalyticscustommodule-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
