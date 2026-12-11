# HTTP Lifecycle Report: `apihubversion-maximal`

- **Primary Resource:** `APIHubVersion` (`apihub.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ver-${uniqueId}`
- **Source Log:** `_http.log` (18 total HTTP entries, 12 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:529863f3ae212ede`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.deploymentRefs` | **from:** `[{"name": "depl1-${uniqueId}"}]`<br>**to:** `[{"name": "depl1-${uniqueId}"}, {"name": "depl2-${uniqueId}"}]` | Yes (#10 `PATCH`) | Yes |
| `spec.description` | **from:** `"A comprehensive APIHubVersion for E2E testing"`<br>**to:** `"A comprehensive APIHubVersion for E2E testing - Updated"` | Yes (#10 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Maximal APIHubVersion"`<br>**to:** `"Maximal APIHubVersion Updated"` | Yes (#10 `PATCH`) | Yes |
| `spec.documentation.externalURI` | **from:** `"https://example.com/docs/v1"`<br>**to:** `"https://example.com/docs/v2"` | Yes (#10 `PATCH`) | Yes |
| `spec.lifecycle.enumValues.values` | **from:** `[{"displayName": "Design", "id": "design"}]`<br>**to:** `[{"displayName": "Develop", "id": "develop"}]` | Yes (#10 `PATCH`) | Yes |
| `spec.selectedDeploymentRef` | **from:** `"depl1-${uniqueId}"`<br>**to:** `"depl2-${uniqueId}"` | Yes (#10 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `APIHubAPI` | 4 | `CREATE`, `DELETE` |
| `APIHubDeployment` | 8 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `.../locations/us-central1/apis/api-${uniqueId}/versions/`<br>`ver-${uniqueId}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `.../locations/us-central1/apis/api-${uniqueId}/`<br>`versions`<br>`?versionId=ver-${uniqueId}` | Created resource |
| 9 | `UPDATE` | `GET` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/`<br>`ver-${uniqueId}` | Pre-update read |
| 10 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/`<br>`ver-${uniqueId}` | updateMask: deployments, description, displayName, documentation, lifecycle, selectedDeployment |
| 11 | `DELETE` | `GET` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/`<br>`ver-${uniqueId}` | Pre-delete read |
| 12 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/apis/api-${uniqueId}/versions/`<br>`ver-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_apihubversion-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
