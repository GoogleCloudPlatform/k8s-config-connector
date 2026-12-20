# HTTP Lifecycle Report: `computeinstancetemplate`

- **Primary Resource:** `ComputeInstanceTemplate` (`compute.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `computeinstancetemplate-${uniqueId}`
- **Source Log:** `_http.log` (34 total HTTP entries, 28 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:f232a064d929898e`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeDisk` | 7 | `CREATE`, `DELETE` |
| `ComputeImage` | 7 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 17 | `CREATE` | `GET` `404` | `.../global/instanceTemplates/`<br>`${instanceTemplateID}` | Pre-create existence check |
| 18 | `CREATE` | `POST` `200` | `.../global/instanceTemplates` | LRO: compute.instanceTemplates.insert -> done (#19)<br>Created resource |
| 20 | `CREATE` | `GET` `200` | `.../global/instanceTemplates/`<br>`${instanceTemplateID}` | Post-create read (matches `create.yaml`) |
| 21 | `DELETE` | `DELETE` `200` | `.../global/instanceTemplates/`<br>`${instanceTemplateID}` | LRO: delete -> done (#22)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computeinstancetemplate.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
