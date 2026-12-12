# HTTP Lifecycle Report: `servicenetworkingpeereddnsdomain-basic`

- **Primary Resource:** `ServiceNetworkingPeeredDNSDomain` (`servicenetworking.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `peerdomain-${uniqueId}`
- **Source Log:** `_http.log` (36 total HTTP entries, 30 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:923973bb1b4430bd`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeAddress` | 9 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `Project` | 7 | `CREATE`, `DELETE` |
| `ServiceNetworkingConnection` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 19 | `CREATE` | `GET` `200` | `.../global/networks/${networkID}/`<br>`peeredDnsDomains` | Pre-create read |
| 20 | `CREATE` | `POST` `200` | `.../global/networks/${networkID}/`<br>`peeredDnsDomains` | LRO: create -> done (#21)<br>Created resource |
| 23 | `CREATE` | `GET` `200` | `.../global/networks/${networkID}/`<br>`peeredDnsDomains` | Post-create read (matches `create.yaml`) |
| 24 | `DELETE` | `DELETE` `200` | `.../global/networks/${networkID}/peeredDnsDomains/`<br>`peerdomain-${uniqueId}` | LRO: delete -> done (#25)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_servicenetworkingpeereddnsdomain-basic.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
