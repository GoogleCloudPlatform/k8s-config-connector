# HTTP Lifecycle Report: `appenginestandardappversionbasic`

- **Primary Resource:** `AppEngineStandardAppVersion` (`appengine.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `appenginestandardappversion-${uniqueId} (resourceID: v${uniqueId})`
- **Source Log:** `_http.log` (14 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:c7e4c136951c9914`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.automaticScaling.`<br>`.maxIdleInstances` | **from:** `3`<br>**to:** `4` | Yes (#9 `PATCH`) | Yes |
| `spec.automaticScaling.`<br>`.minIdleInstances` | **from:** `1`<br>**to:** `2` | Yes (#9 `PATCH`) | Yes |
| `spec.instanceClass` | **from:** `"F1"`<br>**to:** `"F2"` | Yes (#9 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `/v1/apps/${projectId}/services/default/versions/`<br>`vdep${uniqueId}`<br>`?view=FULL` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `/v1/apps/${projectId}/services/default/`<br>`versions` | LRO: create -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `/v1/apps/${projectId}/services/default/versions/`<br>`vdep${uniqueId}`<br>`?view=FULL` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `404` | `/v1/apps/${projectId}/services/default/versions/`<br>`v${uniqueId}`<br>`?view=FULL` | Post-create eventual-consistency poll |
| 6 | `CREATE` | `POST` `200` | `/v1/apps/${projectId}/services/default/`<br>`versions` | LRO: create -> done (#7)<br>Composite create follow-up (`POST`) |
| 8 | `CREATE` | `GET` `200` | `/v1/apps/${projectId}/services/default/versions/`<br>`v${uniqueId}`<br>`?view=FULL` | Post-create read (matches `create.yaml`) |
| 9 | `UPDATE` | `PATCH` `200` | `/v1/apps/${projectId}/services/default/versions/`<br>`v${uniqueId}` | LRO: update -> done (#10)<br>updateMask: automaticScaling.maxIdleInstances, automaticScaling.minIdleInstances, instanceClass |
| 11 | `UPDATE` | `GET` `200` | `/v1/apps/${projectId}/services/default/versions/`<br>`v${uniqueId}`<br>`?view=FULL` | Post-update read (matches `update.yaml`) |
| 12 | `DELETE` | `DELETE` `200` | `/v1/apps/${projectId}/services/default/versions/`<br>`v${uniqueId}` | LRO: delete -> done (#13)<br>Deleted resource |
| 14 | `DELETE` | `GET` `200` | `/v1/apps/${projectId}/services/default/versions/`<br>`vdep${uniqueId}`<br>`?view=FULL` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_appenginestandardappversionbasic.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
