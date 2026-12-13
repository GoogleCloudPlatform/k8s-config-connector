# HTTP Lifecycle Report: `servicemanagementrollout-minimal`

- **Primary Resource:** `ServiceManagementRollout` (`servicemanagement.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `servicemanagementrollout-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 10 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:54d1475aa5607279`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ServiceManagementManagedService` | 8 | `CREATE`, `DELETE` |
| `ServiceManagementService` | 2 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `/v1/services/test-rollout-${uniqueId}.endpoints.${projectId}.cloud.goog/rollouts/`<br>`servicemanagementrollout-${uniqueId}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `/v1/services/test-rollout-${uniqueId}.endpoints.${projectId}.cloud.goog/`<br>`rollouts` | LRO: create -> done (#9)<br>Created resource |
| 10 | `CREATE` | `GET` `200` | `/v1/services/test-rollout-${uniqueId}.endpoints.${projectId}.cloud.goog/rollouts/`<br>`servicemanagementrollout-${uniqueId}` | Post-create read (matches `create.yaml`) |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_servicemanagementrollout-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
