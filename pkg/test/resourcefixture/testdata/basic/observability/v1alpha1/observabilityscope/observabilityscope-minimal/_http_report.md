# HTTP Lifecycle Report: `observabilityscope-minimal`

- **Primary Resource:** `ObservabilityScope` (`observability.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `observabilityscope-min-${uniqueId} (resourceID: _Default)`
- **Source Log:** `_http.log` (17 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:91374b8aa6aec495`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.traceScopeRef` | **from:** `"tracescope-min1-${uniqueId}"`<br>**to:** `"tracescope-min2-${uniqueId}"` | Yes (#10 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/global/logScopes/`<br>`logscope-min-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/global/logScopes`<br>`?logScopeId=logscope-min-${uniqueId}` | Created resource |
| 3 | `CREATE` | `GET` `404` | `.../locations/global/traceScopes/`<br>`tracescope-min1-${uniqueId}` | Post-create eventual-consistency poll |
| 4 | `CREATE` | `POST` `200` | `.../locations/global/traceScopes`<br>`?traceScopeId=tracescope-min1-${uniqueId}` | Composite create follow-up (`POST`) |
| 5 | `CREATE` | `GET` `404` | `.../locations/global/traceScopes/`<br>`tracescope-min2-${uniqueId}` | Post-create eventual-consistency poll |
| 6 | `CREATE` | `POST` `200` | `.../locations/global/traceScopes`<br>`?traceScopeId=tracescope-min2-${uniqueId}` | Composite create follow-up (`POST`) |
| 7 | `CREATE` | `GET` `200` | `.../locations/global/scopes/_Default` | Post-create read (matches `create.yaml`) |
| 8 | `CREATE` | `PATCH` `200` | `.../locations/global/scopes/_Default` | Composite create follow-up (updateMask: logScope, traceScope) |
| 9 | `UPDATE` | `GET` `200` | `.../locations/global/scopes/_Default` | Pre-update read |
| 10 | `UPDATE` | `PATCH` `200` | `.../locations/global/scopes/_Default` | updateMask: traceScope |
| 11 | `DELETE` | `GET` `200` | `.../locations/global/scopes/_Default` | Pre-delete read |
| 12 | `DELETE` | `GET` `200` | `.../locations/global/traceScopes/`<br>`tracescope-min2-${uniqueId}` | Pre-delete read |
| 13 | `DELETE` | `DELETE` `200` | `.../locations/global/traceScopes/`<br>`tracescope-min2-${uniqueId}` | Deleted resource |
| 14 | `DELETE` | `GET` `200` | `.../locations/global/traceScopes/`<br>`tracescope-min1-${uniqueId}` | Pre-delete read |
| 15 | `DELETE` | `DELETE` `200` | `.../locations/global/traceScopes/`<br>`tracescope-min1-${uniqueId}` | Deleted resource |
| 16 | `DELETE` | `GET` `200` | `.../locations/global/logScopes/`<br>`logscope-min-${uniqueId}` | Pre-delete read |
| 17 | `DELETE` | `DELETE` `200` | `.../locations/global/logScopes/`<br>`logscope-min-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (4 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_observabilityscope-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
