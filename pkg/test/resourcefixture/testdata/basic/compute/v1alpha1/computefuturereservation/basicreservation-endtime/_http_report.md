# HTTP Lifecycle Report: `basicreservation-endtime`

- **Primary Resource:** `ComputeFutureReservation` (`compute.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `computefuturereservation-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:530a308c35e69465`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.`<br>`.autoDeleteAutoCreatedReservations` | **from:** `false`<br>**to:** `true` | Yes (#5 `PATCH`) | Yes |
| `spec.specificSkuProperties.`<br>`.instanceProperties.machineType` | **from:** `"n1-standard-1"`<br>**to:** `"n2-standard-4"` | Yes (#5 `PATCH`) | Yes |
| `spec.specificSkuProperties.`<br>`.totalCount` | **from:** `1`<br>**to:** `2` | Yes (#5 `PATCH`) | Yes |
| `spec.timeWindow.endTime` | **from:** `"2036-11-11T00:00:00Z"`<br>**to:** `"2036-10-11T00:00:00Z"` | Yes (#5 `PATCH`) | Yes |
| `spec.timeWindow.startTime` | **from:** `"2036-11-10T00:00:00Z"`<br>**to:** `"2036-10-10T00:00:00Z"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../zones/us-central1-a/futureReservations/`<br>`${futureReservationID}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../zones/us-central1-a/`<br>`futureReservations` | LRO: insert -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../zones/us-central1-a/futureReservations/`<br>`${futureReservationID}` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `PATCH` `200` | `.../zones/us-central1-a/futureReservations/`<br>`${futureReservationID}` | LRO: update -> done (#6)<br>updateMask: auto_delete_auto_created_reservations, specific_sku_properties.instance_properties.machine_type, specific_sku_properties.total_count, time_window.end_time, time_window.start_time |
| 7 | `UPDATE` | `GET` `200` | `.../zones/us-central1-a/futureReservations/`<br>`${futureReservationID}` | Post-update read (matches `update.yaml`) |
| 8 | `DELETE` | `DELETE` `200` | `.../zones/us-central1-a/futureReservations/`<br>`${futureReservationID}` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 5/5 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_basicreservation-endtime.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
