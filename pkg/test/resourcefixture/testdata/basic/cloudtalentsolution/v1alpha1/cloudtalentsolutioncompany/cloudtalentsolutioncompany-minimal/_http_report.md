# HTTP Lifecycle Report: `cloudtalentsolutioncompany-minimal`

- **Primary Resource:** `CloudTalentSolutionCompany` (`cloudtalentsolution.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ctsco-min-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 3 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2245792061998583`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `CloudTalentSolutionTenant` | 3 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `404` | `.../tenants/638c70f1-df4f-4661-8a82-fb2449ead25c/companies/`<br>`ctsco-min-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../tenants/638c70f1-df4f-4661-8a82-fb2449ead25c/`<br>`companies` | Created resource |
| 4 | `DELETE` | `GET` `200` | `.../tenants/638c70f1-df4f-4661-8a82-fb2449ead25c/companies/`<br>`f8251ea3-fb88-426f-a91c-f73b2946e766` | Pre-delete read |
| 5 | `DELETE` | `DELETE` `200` | `.../tenants/638c70f1-df4f-4661-8a82-fb2449ead25c/companies/`<br>`f8251ea3-fb88-426f-a91c-f73b2946e766` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_cloudtalentsolutioncompany-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
