# HTTP Lifecycle Report: `discoveryenginecmekconfig-minimal`

- **Primary Resource:** `DiscoveryEngineCMEKConfig` (`discoveryengine.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `discoveryenginecmekconfig-${uniqueId}`
- **Source Log:** `_http.log` (22 total HTTP entries, 15 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:288c897f8933982b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `KMSCryptoKey` | 11 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `GET` `404` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-${uniqueId}` | Pre-create existence check |
| 11 | `CREATE` | `PATCH` `200` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-${uniqueId}` | LRO: update -> done (#12)<br>Created resource |
| 13 | `CREATE` | `GET` `200` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 14 | `DELETE` | `DELETE` `200` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-${uniqueId}` | LRO: delete -> done (#15)<br>Deleted resource |
| 16 | `DELETE` | `GET` `404` | `.../locations/us/cmekConfigs/`<br>`discoveryenginecmekconfig-${uniqueId}` | Post-delete 404 confirmation |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_discoveryenginecmekconfig-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
