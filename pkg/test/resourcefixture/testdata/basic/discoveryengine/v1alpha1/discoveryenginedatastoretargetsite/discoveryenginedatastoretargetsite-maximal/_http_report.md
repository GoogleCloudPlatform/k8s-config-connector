# HTTP Lifecycle Report: `discoveryenginedatastoretargetsite-maximal`

- **Primary Resource:** `DiscoveryEngineDataStoreTargetSite` (`discoveryengine.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `targetsite-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:1b7ceb5fae88790f`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DiscoveryEngineDataStore` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `POST` `200` | `.../locations/global/collections/default_collection/dataStores/datastore-${uniqueId}/siteSearchEngine/`<br>`targetSites` | LRO: create -> done (sync)<br>Created resource |
| 4 | `DELETE` | `GET` `200` | `.../locations/global/collections/default_collection/dataStores/datastore-${uniqueId}/siteSearchEngine/targetSites/`<br>`0006628331c45793Y2xvdWQuZ29vZ2xlLmNvbS9kb2NzLyo` | Pre-delete read |
| 5 | `DELETE` | `DELETE` `200` | `.../locations/global/collections/default_collection/dataStores/datastore-${uniqueId}/siteSearchEngine/targetSites/`<br>`0006628331c45793Y2xvdWQuZ29vZ2xlLmNvbS9kb2NzLyo` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_discoveryenginedatastoretargetsite-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
