# HTTP Lifecycle Report: `pubsubsubscription-push`

- **Primary Resource:** `PubSubSubscription` (`pubsub.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `pubsubsubscription-${uniqueId}`
- **Source Log:** `_http.log` (24 total HTTP entries, 17 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2140514352d731c4`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.ackDeadlineSeconds` | **from:** `600`<br>**to:** `300` | Yes (#16 `PATCH`) | Yes |
| `spec.deadLetterPolicy.`<br>`.maxDeliveryAttempts` | **from:** `100`<br>**to:** `50` | Yes (#16 `PATCH`) | Yes |
| `spec.expirationPolicy.ttl` | **from:** `"2592000s"`<br>**to:** `"1296000s"` | Yes (#16 `PATCH`) | Yes |
| `spec.messageRetentionDuration` | **from:** `"604800s"`<br>**to:** `"302400s"` | Yes (#16 `PATCH`) | Yes |
| `spec.pushConfig.attributes.`<br>`.new-attr` | **from:** *(unset)*<br>**to:** `"new-val"` | Yes (#16 `PATCH`) | Yes |
| `spec.pushConfig.attributes.`<br>`.x-goog-version` | **from:** `"v1"`<br>**to:** `"v1beta2"` | Yes (#16 `PATCH`) | Yes |
| `spec.pushConfig.noWrapper.`<br>`.writeMetadata` | **from:** `true`<br>**to:** `false` | Yes (#16 `PATCH`) | Yes |
| `spec.pushConfig.oidcToken.`<br>`.audience` | **from:** `"https://example.com/push"`<br>**to:** `"https://updated.example.com/push-audience"` | Yes (#16 `PATCH`) | Yes |
| `spec.pushConfig.oidcToken.`<br>`.serviceAccountEmail` | **from:** `"gsa-1-${uniqueId}@${projectId}.iam.gserviceaccount.com"`<br>**to:** `"gsa-2-${uniqueId}@${projectId}.iam.gserviceaccount.com"` | Yes (#16 `PATCH`) | Yes |
| `spec.pushConfig.pushEndpoint` | **from:** `"https://example.com/push"`<br>**to:** `"https://updated.example.com/push"` | Yes (#16 `PATCH`) | Yes |
| `spec.retainAckedMessages` | **from:** `true`<br>**to:** `false` | Yes (#16 `PATCH`) | Yes |
| `spec.retryPolicy.maximumBackoff` | **from:** `"600s"`<br>**to:** `"300s"` | Yes (#16 `PATCH`) | Yes |
| `spec.retryPolicy.minimumBackoff` | **from:** `"10s"`<br>**to:** `"5s"` | Yes (#16 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMServiceAccount` | 12 | `CREATE`, `DELETE` |
| `PubSubTopic` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 12 | `CREATE` | `GET` `404` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Pre-create existence check |
| 13 | `CREATE` | `PUT` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Created resource |
| 14 | `CREATE` | `GET` `404` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Post-create eventual-consistency poll |
| 15 | `CREATE` | `GET` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 16 | `UPDATE` | `PATCH` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | updateMask: ackDeadlineSeconds, deadLetterPolicy, expirationPolicy, messageRetentionDuration, pushConfig, retainAckedMessages, retryPolicy |
| 17 | `DELETE` | `GET` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `DELETE` `200` | `.../subscriptions/`<br>`pubsubsubscription-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 13/13 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_pubsubsubscription-push.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
