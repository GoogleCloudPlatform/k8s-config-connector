# HTTP Lifecycle Report: `discoveryenginecmekconfig-maximal`

- **Primary Resource:** `DiscoveryEngineCMEKConfig` (`discoveryengine.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `discoveryenginecmekconfig-maximal-${uniqueId}`
- **Source Log:** `_http.log` (49 total HTTP entries, 42 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0da2197a35904d69`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 29 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 13 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 37 | `CREATE` | `GET` `404` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-maximal-${uniqueId}` | Pre-create existence check |
| 38 | `CREATE` | `PATCH` `200` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-maximal-${uniqueId}` | LRO: update -> done (#39)<br>Created resource |
| 40 | `CREATE` | `GET` `200` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-maximal-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 41 | `DELETE` | `DELETE` `200` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-maximal-${uniqueId}` | LRO: delete -> done (#42)<br>Deleted resource |
| 43 | `DELETE` | `GET` `404` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-maximal-${uniqueId}` | Post-delete 404 confirmation |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_discoveryenginecmekconfig-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
