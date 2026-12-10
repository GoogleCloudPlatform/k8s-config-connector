# HTTP Lifecycle Report: `cloudbuildrepository-maximal`

- **Primary Resource:** `CloudBuildRepository` (`cloudbuild.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `cloudbuildrepository-max-${uniqueId}`
- **Source Log:** `_http.log` (34 total HTTP entries, 27 dependency entries)
- **Validation Status:** FAIL (6/7 checks passed)
- **Integrity Hash:** `sha256:449bd78a24432aa2`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `CloudBuildConnection` | 7 | `CREATE`, `DELETE` |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |
| `SecretManagerSecret` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 16 | `CREATE` | `GET` `404` | `.../locations/us-central1/connections/cloudbuildconnection-${uniqueId}/repositories/`<br>`cloudbuildrepository-max-${uniqueId}` | Pre-create existence check |
| 17 | `CREATE` | `POST` `400` | `.../locations/us-central1/connections/cloudbuildconnection-${uniqueId}/`<br>`repositories`<br>`?repositoryId=cloudbuildrepository-max-${uniqueId}` | Created resource |
| 18 | `CREATE` | `GET` `404` | `.../locations/us-central1/connections/cloudbuildconnection-${uniqueId}/repositories/`<br>`cloudbuildrepository-max-${uniqueId}` | Post-create eventual-consistency poll |
| 19 | `CREATE` | `POST` `400` | `.../locations/us-central1/connections/cloudbuildconnection-${uniqueId}/`<br>`repositories`<br>`?repositoryId=cloudbuildrepository-max-${uniqueId}` | Composite create follow-up (`POST`) |
| 20 | `CREATE` | `GET` `404` | `.../locations/us-central1/connections/cloudbuildconnection-${uniqueId}/repositories/`<br>`cloudbuildrepository-max-${uniqueId}` | Post-create eventual-consistency poll |
| 31 | `DELETE` | `GET` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1` | Pre-delete read |
| 32 | `DELETE` | `POST` `200` | `.../secrets/secretmanagersecret-${uniqueId}/versions/`<br>`1:destroy` | Deleted resource |

## 3. Automated Validation Checks

- [ ] **V1 (Create):** Creation RPC #17 (`POST`) returned non-2xx status `400 Bad Request`.
  - `<hint_for_agent>`: Inspect the failed CREATE request payload and GCP error response in _http.log.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_cloudbuildrepository-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
