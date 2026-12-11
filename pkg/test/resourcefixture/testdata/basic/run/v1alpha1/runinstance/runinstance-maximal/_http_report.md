# HTTP Lifecycle Report: `runinstance-maximal`

- **Primary Resource:** `RunInstance` (`run.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `runinstance-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9196fdde9d1948b0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.annotations.`<br>`.custom-annotation` | **from:** `"val"`<br>**to:** `"val-updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.containers` | **from:** `[{"env": [{"name": "TEST_ENV", "value": "hello-world"}], "ima...`<br>**to:** `[{"env": [{"name": "TEST_ENV", "value": "hello-world-updated"...` | Yes (#5 `PATCH`) | Yes |
| `spec.description` | **from:** `"Maximal RunInstance description"`<br>**to:** `"Updated Maximal RunInstance description"` | Yes (#5 `PATCH`) | Yes |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"test-updated"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-east4/instances/`<br>`runinstance-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-east4/instances`<br>`?instanceId=runinstance-${uniqueId}` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/us-east4/instances/`<br>`runinstance-${uniqueId}` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/us-east4/instances/`<br>`runinstance-${uniqueId}` | LRO: update -> done (#6..#7)<br>updateMask: annotations, containers, description, labels |
| 8 | `DELETE` | `GET` `200` | `.../locations/us-east4/instances/`<br>`runinstance-${uniqueId}` | Pre-delete read |
| 9 | `DELETE` | `DELETE` `200` | `.../locations/us-east4/instances/`<br>`runinstance-${uniqueId}` | LRO: delete -> done (#10)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_runinstance-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
