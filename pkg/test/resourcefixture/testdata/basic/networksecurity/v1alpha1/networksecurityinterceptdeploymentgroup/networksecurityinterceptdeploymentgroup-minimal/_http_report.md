# HTTP Lifecycle Report: `networksecurityinterceptdeploymentgroup-minimal`

- **Primary Resource:** `NetworkSecurityInterceptDeploymentGroup` (`networksecurity.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `interceptdg-${uniqueId}`
- **Source Log:** `_http.log` (16 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:a2677a2c086ffb7d`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** *(unset)*<br>**to:** `"Updated description for minimal intercept deployment group"` | Yes (#9 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 7 | `CREATE`, `UPDATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `.../locations/global/interceptDeploymentGroups/`<br>`interceptdg-${uniqueId}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `.../locations/global/`<br>`interceptDeploymentGroups`<br>`?interceptDeploymentGroupId=interceptdg-${uniqueId}` | LRO: create -> done (#7)<br>Created resource |
| 8 | `CREATE` | `GET` `200` | `.../locations/global/interceptDeploymentGroups/`<br>`interceptdg-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 9 | `UPDATE` | `PATCH` `200` | `.../locations/global/interceptDeploymentGroups/`<br>`interceptdg-${uniqueId}` | LRO: update -> done (#10)<br>updateMask: description |
| 11 | `UPDATE` | `GET` `200` | `.../locations/global/interceptDeploymentGroups/`<br>`interceptdg-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 13 | `DELETE` | `DELETE` `200` | `.../locations/global/interceptDeploymentGroups/`<br>`interceptdg-${uniqueId}` | LRO: delete -> done (#15)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_networksecurityinterceptdeploymentgroup-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
