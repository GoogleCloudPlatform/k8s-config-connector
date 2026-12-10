# HTTP Lifecycle Report: `tagbinding_secretmanagersecret-direct`

- **Primary Resource:** `TagsTagBinding` (`tags.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `tagstagbinding-${uniqueId}`
- **Source Log:** `_http.log` (20 total HTTP entries, 17 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0654e4893019c1f8`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SecretManagerSecret` | 5 | `CREATE`, `DELETE` |
| `TagsTagKey` | 6 | `CREATE`, `DELETE` |
| `TagsTagValue` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `POST` `200` | `/v3/tagBindings` | LRO: create -> done (sync)<br>Created resource |
| 11 | `CREATE` | `GET` `200` | `/v3/tagBindings`<br>`?parent=//secretmanager.googleapis.com/projects/${projectNumber}/secrets/secretmanagersecret-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 12 | `DELETE` | `DELETE` `200` | `/v3/tagBindings/%252F%252Fsecretmanager.googleapis.com%252Fprojects%252F${projectNumber}%252Fsecrets%252Fsecretmanagersecret-${uniqueId}/tagValues/`<br>`${tagValueID}` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_tagbinding_secretmanagersecret-direct.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
