# HTTP Lifecycle Report: `basicpubsubsubscription`

- **Primary Resource:** `PubSubSubscription` (`pubsub.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `pubsubsubscription-sample-${uniqueId}`
- **Source Log:** `_http.log` (12 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:abafa8a0842842bc`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.ackDeadlineSeconds` | **from:** `15`<br>**to:** `20` | Yes (#8 `PATCH`) | Yes |
| `spec.enableExactlyOnceDelivery` | **from:** *(unset)*<br>**to:** `true` | Yes (#8 `PATCH`) | Yes |
| `metadata.labels.newkey` | **from:** *(unset)*<br>**to:** `"newval"` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `PubSubTopic` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../subscriptions/`<br>`pubsubsubscription-sample-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `PUT` `200` | `.../subscriptions/`<br>`pubsubsubscription-sample-${uniqueId}` | Created resource |
| 6 | `CREATE` | `GET` `404` | `.../subscriptions/`<br>`pubsubsubscription-sample-${uniqueId}` | Post-create eventual-consistency poll |
| 7 | `CREATE` | `GET` `200` | `.../subscriptions/`<br>`pubsubsubscription-sample-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 8 | `UPDATE` | `PATCH` `200` | `.../subscriptions/`<br>`pubsubsubscription-sample-${uniqueId}` | updateMask: ackDeadlineSeconds, enableExactlyOnceDelivery, labels |
| 9 | `DELETE` | `GET` `200` | `.../subscriptions/`<br>`pubsubsubscription-sample-${uniqueId}` | Pre-delete read |
| 10 | `DELETE` | `DELETE` `200` | `.../subscriptions/`<br>`pubsubsubscription-sample-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_basicpubsubsubscription.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
