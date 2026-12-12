# HTTP Lifecycle Report: `servicemanagementservice-maximal`

- **Primary Resource:** `ServiceManagementService` (`servicemanagement.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `servicemanagementservice-max-${uniqueId}-v1`
- **Source Log:** `_http.log` (10 total HTTP entries, 1 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:864e45dde9b72b5d`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ServiceManagementManagedService` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `403` | `/v1/services/`<br>`servicemanagementservice-max-${uniqueId}.endpoints.${projectId}.cloud.goog` | Pre-create read |
| 2 | `CREATE` | `POST` `200` | `/v1/services` | LRO: create -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `/v1/services/`<br>`servicemanagementservice-max-${uniqueId}.endpoints.${projectId}.cloud.goog` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `404` | `/v1/services/servicemanagementservice-max-${uniqueId}.endpoints.${projectId}.cloud.goog/configs/`<br>`servicemanagementservice-max-${uniqueId}-v1`<br>`?view=FULL` | Post-create eventual-consistency poll |
| 7 | `DELETE` | `GET` `200` | `/v1/services/servicemanagementservice-max-${uniqueId}.endpoints.${projectId}.cloud.goog/configs/`<br>`servicemanagementservice-max-${uniqueId}-v1`<br>`?view=FULL` | Pre-delete read |
| 8 | `DELETE` | `GET` `200` | `/v1/services/`<br>`servicemanagementservice-max-${uniqueId}.endpoints.${projectId}.cloud.goog` | Pre-delete read |
| 9 | `DELETE` | `DELETE` `200` | `/v1/services/`<br>`servicemanagementservice-max-${uniqueId}.endpoints.${projectId}.cloud.goog` | LRO: delete -> done (#10)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_servicemanagementservice-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
