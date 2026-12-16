# HTTP Lifecycle Report: `cloudsecuritycompliancecloudcontrol-basic`

- **Primary Resource:** `CloudSecurityComplianceCloudControl` (`cloudsecuritycompliance.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `cloudsecuritycompliancecloudcontrol-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:88b0249e77a5760a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Test description"`<br>**to:** `"Test description updated"` | Yes (#4 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Test Control ${uniqueId}"`<br>**to:** `"Test Control ${uniqueId} Updated"` | Yes (#4 `PATCH`) | Yes |
| `spec.rules` | **from:** `[{"celExpression": {"expression": "resource.canIpForward == f...`<br>**to:** `[{"celExpression": {"expression": "resource.canIpForward == f...` | Yes (#4 `PATCH`) | Yes |
| `spec.severity` | **from:** `"MEDIUM"`<br>**to:** `"HIGH"` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/global/cloudControls/`<br>`cloudsecuritycompliancecloudcontrol-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/global/cloudControls`<br>`?cloudControlId=cloudsecuritycompliancecloudcontrol-${uniqueId}` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/global/cloudControls/`<br>`cloudsecuritycompliancecloudcontrol-${uniqueId}` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/global/cloudControls/`<br>`cloudsecuritycompliancecloudcontrol-${uniqueId}` | updateMask: description, displayName, rules, severity |
| 5 | `DELETE` | `GET` `200` | `.../locations/global/cloudControls/`<br>`cloudsecuritycompliancecloudcontrol-${uniqueId}` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `.../locations/global/cloudControls/`<br>`cloudsecuritycompliancecloudcontrol-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_cloudsecuritycompliancecloudcontrol-basic.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
