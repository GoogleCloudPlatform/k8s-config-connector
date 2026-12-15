# HTTP Lifecycle Report: `managedkafkaconsumergroup-minimal`

- **Primary Resource:** `ManagedKafkaConsumerGroup` (`managedkafka.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `managedkafkaconsumergroup-minimal-${uniqueId} (resourceID: kcc-e2e-cg-minimal)`
- **Source Log:** `_http.log` (2 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:f58d123c3753402e`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../locations/us-central1/clusters/kcc-e2e-kafka-cluster/consumerGroups/`<br>`kcc-e2e-cg-minimal` | Pre-create read |
| 2 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/clusters/kcc-e2e-kafka-cluster/consumerGroups/`<br>`kcc-e2e-cg-minimal` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_managedkafkaconsumergroup-minimal.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
