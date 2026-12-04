# HTTP Lifecycle Report: `runservicesecret`

- **Primary Resource:** `RunService` (`run.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `runservice-${uniqueId}`
- **Source Log:** `_http.log` (39 total HTTP entries, 22 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:7ed46a133e0210c0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.template.containers` | **from:** `[{"image": "gcr.io/cloudrun/hello", "volumeMounts": [{"mountP...`<br>**to:** `[{"image": "gcr.io/cloudrun/hello", "volumeMounts": [{"mountP...` | Yes (#23 `PATCH`) | Yes |
| `spec.template.volumes` | **from:** `[{"name": "a-volume", "secret": {"defaultMode": 292, "items":...`<br>**to:** `[{"name": "a-volume", "secret": {"defaultMode": 256, "items":...` | Yes (#23 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |
| `Secret` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 14 | `CREATE` | `POST` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1:enable` | Created resource |
| 15 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1` | Post-create read (matches `create.yaml`) |
| 16 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1:access` | Post-create read (matches `create.yaml`) |
| 17 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1` | Post-create read (matches `create.yaml`) |
| 18 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1:access` | Post-create read (matches `create.yaml`) |
| 19 | `CREATE` | `GET` `404` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | Post-create eventual-consistency poll |
| 20 | `CREATE` | `POST` `200` | `.../locations/us-central1/services`<br>`?serviceId=runservice-${uniqueId}` | LRO: create -> done (#21)<br>Composite create follow-up (`POST`) |
| 22 | `CREATE` | `GET` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 23 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | LRO: update -> done (#24)<br>Updated resource (`PATCH`) |
| 25 | `UPDATE` | `GET` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 26 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | LRO: delete -> done (#27)<br>Deleted resource |
| 28 | `DELETE` | `GET` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1` | Pre-delete read |
| 29 | `DELETE` | `GET` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1:access` | Pre-delete read |
| 30 | `DELETE` | `POST` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1:destroy` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_runservicesecret.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
