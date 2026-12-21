# HTTP Lifecycle Report: `apigeeenvironment`

- **Primary Resource:** `ApigeeEnvironment` (`apigee.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `apgenv-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:5d34ea9d61024862`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A sample environment"`<br>**to:** `"An updated sample environment"` | Yes (#5 `PUT`) | Yes |
| `spec.displayName` | **from:** `"sample-environment"`<br>**to:** `"updated-sample-environment"` | Yes (#5 `PUT`) | Yes |
| `spec.forwardProxyUri` | **from:** `"http://10.0.0.1:8080"`<br>**to:** `"http://10.0.0.2:8080"` | Yes (#5 `PUT`) | Yes |
| `spec.properties.key` | **from:** `"A sample value"`<br>**to:** *(unset)* | Yes (#5 `PUT`) | Yes |
| `spec.properties.new-key` | **from:** *(unset)*<br>**to:** `"A new sample value"` | Yes (#5 `PUT`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `/v1/organizations/${projectId}/environments/`<br>`apgenv-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `/v1/organizations/${projectId}/`<br>`environments` | LRO: create -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `/v1/organizations/${projectId}/environments/`<br>`apgenv-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `PUT` `200` | `/v1/organizations/${projectId}/environments/`<br>`apgenv-${uniqueId}` | Updated resource (`PUT`) |
| 6 | `UPDATE` | `GET` `200` | `/v1/organizations/${projectId}/environments/`<br>`apgenv-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 7 | `DELETE` | `DELETE` `200` | `/v1/organizations/${projectId}/environments/`<br>`apgenv-${uniqueId}` | LRO: delete -> done (#8)<br>Deleted resource |
| 9 | `DELETE` | `GET` `404` | `/v1/organizations/${projectId}/environments/`<br>`apgenv-${uniqueId}` | Post-delete 404 confirmation |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 5/5 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_apigeeenvironment.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
