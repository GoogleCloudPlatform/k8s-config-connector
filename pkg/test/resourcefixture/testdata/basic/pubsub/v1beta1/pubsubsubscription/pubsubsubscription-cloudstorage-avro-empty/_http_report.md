# HTTP Lifecycle Report: `pubsubsubscription-cloudstorage-avro-empty`

- **Primary Resource:** `PubSubSubscription` (`pubsub.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `pubsubsubscription-${uniqueId}`
- **Source Log:** `_http.log` (20 total HTTP entries, 13 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:24c4b02096d07a63`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.cloudStorageConfig.`<br>`.filenamePrefix` | **from:** `"test-prefix"`<br>**to:** `"test-prefix-updated"` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 2 | `CREATE` |
| `PubSubTopic` | 5 | `CREATE`, `DELETE` |
| `StorageBucket` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 9 | `CREATE` | `GET` `404` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Pre-create existence check |
| 10 | `CREATE` | `PUT` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Created resource |
| 11 | `CREATE` | `GET` `404` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Post-create eventual-consistency poll |
| 12 | `CREATE` | `GET` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 13 | `UPDATE` | `PATCH` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | updateMask: cloudStorageConfig |
| 14 | `DELETE` | `GET` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Pre-delete read |
| 15 | `DELETE` | `DELETE` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_pubsubsubscription-cloudstorage-avro-empty.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
