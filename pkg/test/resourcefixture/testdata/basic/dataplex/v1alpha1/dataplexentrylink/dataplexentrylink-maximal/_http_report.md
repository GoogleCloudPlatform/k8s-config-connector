# HTTP Lifecycle Report: `dataplexentrylink-maximal`

- **Primary Resource:** `DataplexEntryLink` (`dataplex.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dataplexentrylink-maximal-${uniqueId} (resourceID: dataplexentrylink-max-${uniqueId})`
- **Source Log:** `_http.log` (24 total HTTP entries, 20 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:72734a810e6c3fc5`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DataplexEntry` | 8 | `CREATE`, `DELETE` |
| `DataplexEntryGroup` | 6 | `CREATE`, `DELETE` |
| `DataplexEntryType` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 11 | `CREATE` | `GET` `404` | `.../locations/us-central1/entryGroups/entrygroup-max-${uniqueId}/entryLinks/`<br>`dataplexentrylink-max-${uniqueId}` | Pre-create existence check |
| 12 | `CREATE` | `POST` `200` | `.../locations/us-central1/entryGroups/entrygroup-max-${uniqueId}/`<br>`entryLinks`<br>`?entryLinkId=dataplexentrylink-max-${uniqueId}` | Created resource |
| 13 | `DELETE` | `GET` `200` | `.../locations/us-central1/entryGroups/entrygroup-max-${uniqueId}/entryLinks/`<br>`dataplexentrylink-max-${uniqueId}` | Pre-delete read |
| 14 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/entryGroups/entrygroup-max-${uniqueId}/entryLinks/`<br>`dataplexentrylink-max-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dataplexentrylink-maximal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
