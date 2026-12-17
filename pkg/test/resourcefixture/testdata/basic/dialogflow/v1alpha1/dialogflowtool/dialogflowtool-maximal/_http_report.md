# HTTP Lifecycle Report: `dialogflowtool-maximal`

- **Primary Resource:** `DialogflowTool` (`dialogflow.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowtool-maximal-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:73214687633df875`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Maximal dialogflow tool test"`<br>**to:** `"Maximal dialogflow tool test updated"` | Yes (#4 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"tool-max-${uniqueId}"`<br>**to:** `"tool-max-updated-${uniqueId}"` | Yes (#4 `PATCH`) | Yes |
| `spec.openAPISpec.textSchema` | **from:** `"openapi: 3.0.0\ninfo:\n  title: tool_max_${uniqueId}\n  vers...`<br>**to:** `"openapi: 3.0.0\ninfo:\n  title: tool_max_${uniqueId}\n  vers...` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/global/tools/`<br>`dialogflowtool-maximal-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/global/tools`<br>`?toolId=dialogflowtool-maximal-${uniqueId}` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/global/tools/`<br>`dialogflowtool-maximal-${uniqueId}` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/global/tools/`<br>`dialogflowtool-maximal-${uniqueId}` | updateMask: description, displayName, openApiSpec |
| 5 | `DELETE` | `GET` `200` | `.../locations/global/tools/`<br>`dialogflowtool-maximal-${uniqueId}` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `200` | `.../locations/global/tools/`<br>`dialogflowtool-maximal-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowtool-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
