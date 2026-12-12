# HTTP Lifecycle Report: `apphubworkload-maximal`

- **Primary Resource:** `AppHubWorkload` (`apphub.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `apphubworkload-maximal-${uniqueId}`
- **Source Log:** `_http.log` (15 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9fa1570bbe89d1cd`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.attributes.businessOwners` | **from:** `[{"displayName": "Business Owner", "email": "business@example...`<br>**to:** `[{"displayName": "Updated Business Owner", "email": "updated-...` | Yes (#8 `PATCH`) | Yes |
| `spec.attributes.criticality.type` | **from:** `"MISSION_CRITICAL"`<br>**to:** `"HIGH"` | Yes (#8 `PATCH`) | Yes |
| `spec.attributes.developerOwners` | **from:** `[{"displayName": "Developer Owner", "email": "dev@example.com"}]`<br>**to:** `[{"displayName": "Updated Developer Owner", "email": "updated...` | Yes (#8 `PATCH`) | Yes |
| `spec.attributes.environment.type` | **from:** `"PRODUCTION"`<br>**to:** `"STAGING"` | Yes (#8 `PATCH`) | Yes |
| `spec.attributes.operatorOwners` | **from:** `[{"displayName": "Operator Owner", "email": "ops@example.com"}]`<br>**to:** `[{"displayName": "Updated Operator Owner", "email": "updated-...` | Yes (#8 `PATCH`) | Yes |
| `spec.description` | **from:** `"A test workload with maximal configuration"`<br>**to:** `"An updated test workload with maximal configuration"` | Yes (#8 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Maximal Workload"`<br>**to:** `"Updated Maximal Workload"` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `AppHubApplication` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/us-central1/applications/apphubapplication-${uniqueId}/workloads/`<br>`${workloadID}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../locations/us-central1/applications/apphubapplication-${uniqueId}/`<br>`workloads`<br>`?workloadId=${workloadID}` | LRO: create -> done (#6)<br>Created resource |
| 7 | `UPDATE` | `GET` `200` | `.../locations/us-central1/applications/apphubapplication-${uniqueId}/workloads/`<br>`${workloadID}` | Pre-update read |
| 8 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/applications/apphubapplication-${uniqueId}/workloads/`<br>`${workloadID}` | LRO: update -> done (#9)<br>updateMask: attributes, description, displayName |
| 10 | `DELETE` | `GET` `200` | `.../locations/us-central1/applications/apphubapplication-${uniqueId}/workloads/`<br>`${workloadID}` | Pre-delete read |
| 11 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/applications/apphubapplication-${uniqueId}/workloads/`<br>`${workloadID}` | LRO: delete -> done (#12)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 7/7 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_apphubworkload-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
