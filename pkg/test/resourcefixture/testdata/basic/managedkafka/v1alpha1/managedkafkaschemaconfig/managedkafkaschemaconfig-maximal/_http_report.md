# HTTP Lifecycle Report: `managedkafkaschemaconfig-maximal`

- **Primary Resource:** `ManagedKafkaSchemaConfig` (`managedkafka.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `managedkafkaschemaconfig-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:234b130b4c11b725`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.compatibility` | **from:** `"BACKWARD"`<br>**to:** `"FULL"` | Yes (#6 `PUT`) | Yes |
| `spec.normalize` | **from:** *(unset)*<br>**to:** `true` | Yes (#6 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ManagedKafkaSchemaRegistry` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `GET` `404` | `.../locations/us-central1/schemaRegistries/managedkafkaschemaregistry${uniqueId}/config/`<br>`managedkafkaschemaconfig-${uniqueId}` | Pre-create existence check |
| 4 | `CREATE` | `PUT` `200` | `.../locations/us-central1/schemaRegistries/managedkafkaschemaregistry${uniqueId}/config/`<br>`managedkafkaschemaconfig-${uniqueId}` | Created resource |
| 5 | `UPDATE` | `GET` `200` | `.../locations/us-central1/schemaRegistries/managedkafkaschemaregistry${uniqueId}/config/`<br>`managedkafkaschemaconfig-${uniqueId}` | Pre-update read |
| 6 | `UPDATE` | `PUT` `200` | `.../locations/us-central1/schemaRegistries/managedkafkaschemaregistry${uniqueId}/config/`<br>`managedkafkaschemaconfig-${uniqueId}` | Updated resource (`PUT`) |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-central1/schemaRegistries/managedkafkaschemaregistry${uniqueId}/config/`<br>`managedkafkaschemaconfig-${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/schemaRegistries/managedkafkaschemaregistry${uniqueId}/config/`<br>`managedkafkaschemaconfig-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_managedkafkaschemaconfig-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
