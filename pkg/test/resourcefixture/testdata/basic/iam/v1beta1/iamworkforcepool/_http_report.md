# HTTP Lifecycle Report: `iamworkforcepool`

- **Primary Resource:** `IAMWorkforcePool` (`iam.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `iamworkforcepool-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:d268eb46cafe9777`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A sample workforce pool."`<br>**to:** `"A sample workforce pool with updated description."` | Yes (#7 `PATCH`) | Yes |
| `spec.disabled` | **from:** `false`<br>**to:** `true` | Yes (#7 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Display name"`<br>**to:** `"New display name"` | Yes (#7 `PATCH`) | Yes |
| `spec.sessionDuration` | **from:** `"7200s"`<br>**to:** `"3600s"` | Yes (#7 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/global/workforcePools/`<br>`iamworkforcepool-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `GET` `404` | `.../locations/global/workforcePools/`<br>`iamworkforcepool-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `GET` `404` | `.../locations/global/workforcePools/`<br>`iamworkforcepool-${uniqueId}` | Pre-create existence check |
| 4 | `CREATE` | `POST` `200` | `.../locations/global/workforcePools`<br>`?workforcePoolId=iamworkforcepool-${uniqueId}` | LRO: create -> done (#5)<br>Created resource |
| 6 | `CREATE` | `GET` `200` | `.../locations/global/workforcePools/`<br>`iamworkforcepool-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 7 | `UPDATE` | `PATCH` `200` | `.../locations/global/workforcePools/`<br>`iamworkforcepool-${uniqueId}` | LRO: update -> done (#8)<br>updateMask: description, disabled, displayName, sessionDuration |
| 9 | `UPDATE` | `GET` `200` | `.../locations/global/workforcePools/`<br>`iamworkforcepool-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 10 | `DELETE` | `DELETE` `200` | `.../locations/global/workforcePools/`<br>`iamworkforcepool-${uniqueId}` | LRO: delete -> pending (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iamworkforcepool.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
