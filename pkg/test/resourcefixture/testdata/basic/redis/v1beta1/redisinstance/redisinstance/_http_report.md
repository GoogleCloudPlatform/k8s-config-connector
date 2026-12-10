# HTTP Lifecycle Report: `redisinstance`

- **Primary Resource:** `RedisInstance` (`redis.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `redisinstances-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:810c9475ac2923ae`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"Sample Redis Instance"`<br>**to:** `"newDisplayName"` | Yes (#5 `PATCH`, #7 `PATCH`, #9 `PATCH`) | Yes |
| `spec.memorySizeGb` | **from:** `16`<br>**to:** `20` | Yes (#5 `PATCH`, #7 `PATCH`, #9 `PATCH`) | Yes |
| `metadata.labels.newkey` | **from:** *(unset)*<br>**to:** `"newval"` | Yes (#5 `PATCH`, #7 `PATCH`, #9 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-central1/instances/`<br>`redisinstances-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-central1/instances`<br>`?instanceId=redisinstances-${uniqueId}` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/us-central1/instances/`<br>`redisinstances-${uniqueId}` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/instances/`<br>`redisinstances-${uniqueId}` | LRO: update -> done (#6)<br>updateMask: displayName |
| 7 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/instances/`<br>`redisinstances-${uniqueId}` | LRO: update -> done (#8)<br>updateMask: labels |
| 9 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/instances/`<br>`redisinstances-${uniqueId}` | LRO: update -> done (#10)<br>updateMask: memorySizeGb |
| 11 | `UPDATE` | `GET` `200` | `.../locations/us-central1/instances/`<br>`redisinstances-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 12 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/instances/`<br>`redisinstances-${uniqueId}` | LRO: delete -> done (#13)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent across 3 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_redisinstance.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
