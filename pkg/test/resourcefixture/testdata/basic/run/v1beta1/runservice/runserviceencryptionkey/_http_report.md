# HTTP Lifecycle Report: `runserviceencryptionkey`

- **Primary Resource:** `RunService` (`run.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `runservice-${uniqueId}`
- **Source Log:** `_http.log` (40 total HTTP entries, 31 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:4b07a8c3cb6f0a2e`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.template.encryptionKeyRef` | **from:** `"kmscryptokey-1-${uniqueId}"`<br>**to:** `"kmscryptokey-2-${uniqueId}"` | Yes (#22 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPolicy` | 15 | `CREATE`, `DELETE` |
| `KMSCryptoKey` | 12 | `CREATE`, `DELETE` |
| `KMSKeyRing` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 18 | `CREATE` | `GET` `404` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | Pre-create existence check |
| 19 | `CREATE` | `POST` `200` | `.../locations/us-central1/services`<br>`?serviceId=runservice-${uniqueId}` | LRO: create -> done (#20)<br>Created resource |
| 21 | `CREATE` | `GET` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 22 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | LRO: update -> done (#23)<br>Updated resource (`PATCH`) |
| 24 | `UPDATE` | `GET` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 25 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/services/`<br>`runservice-${uniqueId}` | LRO: delete -> done (#26)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_runserviceencryptionkey.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
