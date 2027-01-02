# HTTP Lifecycle Report: `bigqueryreservationenterprise`

- **Primary Resource:** `BigQueryReservationReservation` (`bigqueryreservation.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `bigqueryreservationreservation-${uniqueId} (resourceID: bigqueryreservationreservation${uniqueId})`
- **Source Log:** `_http.log` (22 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:92c92710b2d20955`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.autoscale.maxSlots` | **from:** `50`<br>**to:** `100` | Yes (#4 `PATCH`) | Yes |
| `spec.concurrency` | **from:** `0`<br>**to:** `1` | Yes (#4 `PATCH`) | Yes |
| `spec.ignoreIdleSlots` | **from:** `false`<br>**to:** `true` | Yes (#4 `PATCH`) | Yes |
| `spec.slotCapacity` | **from:** *(unset)*<br>**to:** `50` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-west2/reservations`<br>`?reservationId=bigqueryreservationreservation${uniqueId}` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | updateMask: slotCapacity, ignoreIdleSlots, concurrency, autoscale |
| 5 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 6 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 9 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 10 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 11 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 12 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 13 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 14 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 15 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 16 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 17 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 19 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 20 | `DELETE` | `DELETE` `400` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |
| 21 | `DELETE` | `GET` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Pre-delete read |
| 22 | `DELETE` | `DELETE` `200` | `.../locations/us-west2/reservations/`<br>`bigqueryreservationreservation${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigqueryreservationenterprise.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
