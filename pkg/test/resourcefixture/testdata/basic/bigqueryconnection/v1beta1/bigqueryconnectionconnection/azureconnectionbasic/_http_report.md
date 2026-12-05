# HTTP Lifecycle Report: `azureconnectionbasic`

- **Primary Resource:** `BigQueryConnectionConnection` (`bigqueryconnection.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigqueryconnectionconnection-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:6ab7b0372f222f50`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.azure.customerTenantID` | **from:** `"customer-tenant-id-1111111"`<br>**to:** `"customer-tenant-id-2222222"` | Yes (#3 `PATCH`) | Yes |
| `spec.azure.`<br>`.federatedApplicationClientID` | **from:** `"b43eeeee-eeee-eeee-eeee-a480155501ce"`<br>**to:** `"b43eeeee-eeee-eeee-eeee-a480155501ce-001"` | Yes (#3 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../locations/azure-eastus2/`<br>`connections` | Created resource |
| 2 | `UPDATE` | `GET` `200` | `.../locations/azure-eastus2/connections/`<br>`${connectionID}` | Pre-update read |
| 3 | `UPDATE` | `PATCH` `200` | `.../locations/azure-eastus2/connections/`<br>`${connectionID}` | updateMask: azure.customerTenantId, azure.federatedApplicationClientId |
| 4 | `DELETE` | `GET` `200` | `.../locations/azure-eastus2/connections/`<br>`${connectionID}` | Pre-delete read |
| 5 | `DELETE` | `DELETE` `200` | `.../locations/azure-eastus2/connections/`<br>`${connectionID}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_azureconnectionbasic.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
