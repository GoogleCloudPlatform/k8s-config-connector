# HTTP Lifecycle Report: `runjob-secretmanagersecret`

- **Primary Resource:** `RunJob` (`run.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `runjob-${uniqueId}`
- **Source Log:** `_http.log` (52 total HTTP entries, 27 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ec0cbc3eb35121ec`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.template.template.`<br>`.containers` | **from:** `[{"env": [{"name": "FOO", "value": "bar"}, {"name": "SECRET_E...`<br>**to:** `[{"env": [{"name": "Foo", "value": "buzz"}, {"name": "SECRET_...` | Yes (#31 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |
| `Secret` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 16 | `CREATE` | `POST` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1:enable` | Created resource |
| 17 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1` | Post-create read (matches `create.yaml`) |
| 18 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1:access` | Post-create read (matches `create.yaml`) |
| 19 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1` | Post-create read (matches `create.yaml`) |
| 20 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1:access` | Post-create read (matches `create.yaml`) |
| 22 | `CREATE` | `POST` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1:enable` | Composite create follow-up (`POST`) |
| 23 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1` | Post-create read (matches `create.yaml`) |
| 24 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1:access` | Post-create read (matches `create.yaml`) |
| 25 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1` | Post-create read (matches `create.yaml`) |
| 26 | `CREATE` | `GET` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1:access` | Post-create read (matches `create.yaml`) |
| 27 | `CREATE` | `GET` `404` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Post-create eventual-consistency poll |
| 28 | `CREATE` | `POST` `200` | `.../locations/us-central1/jobs`<br>`?jobId=${jobID}` | LRO: create -> done (#29)<br>Composite create follow-up (`POST`) |
| 30 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Pre-update read |
| 31 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | LRO: update -> done (#32)<br>Updated resource (`PATCH`) |
| 33 | `UPDATE` | `GET` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | Post-update read (matches `update.yaml`) |
| 34 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/jobs/`<br>`${jobID}` | LRO: delete -> done (#35)<br>Deleted resource |
| 36 | `DELETE` | `GET` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1` | Pre-delete read |
| 37 | `DELETE` | `GET` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1:access` | Pre-delete read |
| 38 | `DELETE` | `POST` `200` | `.../secrets/secretmanagersecret-2-${uniqueId}/versions/`<br>`1:destroy` | Deleted resource |
| 39 | `DELETE` | `GET` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1` | Pre-delete read |
| 40 | `DELETE` | `GET` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1:access` | Pre-delete read |
| 41 | `DELETE` | `POST` `200` | `.../secrets/secretmanagersecret-1-${uniqueId}/versions/`<br>`1:destroy` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (3 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_runjob-secretmanagersecret.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
