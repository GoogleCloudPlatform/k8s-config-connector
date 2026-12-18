# HTTP Lifecycle Report: `alloydbinstanceclientconnectionconfig`

- **Primary Resource:** `AlloyDBInstance` (`alloydb.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `alloydbinstance-${uniqueId}`
- **Source Log:** `_http.log` (62 total HTTP entries, 35 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:c158c693da4b1b83`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.clientConnectionConfig.`<br>`.requireConnectors` | **from:** `true`<br>**to:** `false` | Yes (#44 `PATCH`) | Yes |
| `spec.clientConnectionConfig.`<br>`.sslConfig.sslMode` | **from:** `"ENCRYPTED_ONLY"`<br>**to:** `"ALLOW_UNENCRYPTED_AND_ENCRYPTED"` | Yes (#44 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `AlloyDBCluster` | 7 | `CREATE`, `DELETE` |
| `ComputeAddress` | 9 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `Project` | 5 | `CREATE`, `DELETE` |
| `ServiceNetworkingConnection` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 22 | `CREATE` | `GET` `404` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Pre-create existence check |
| 23 | `CREATE` | `POST` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/`<br>`instances`<br>`?instanceId=alloydbinstance-${uniqueId}` | LRO: create -> done (#24)<br>Created resource |
| 25 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Pre-update read |
| 26 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 27 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 28 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 29 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 30 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 31 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 32 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 33 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 34 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 35 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 36 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 37 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 38 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 39 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 40 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 41 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 42 | `UPDATE` | `PATCH` `409` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 43 | `UPDATE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 44 | `UPDATE` | `PATCH` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | LRO: update -> done (#45)<br>updateMask: clientConnectionConfig.requireConnectors, clientConnectionConfig.sslConfig.sslMode, clientConnectionConfig.sslConfig.caSource |
| 46 | `DELETE` | `GET` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | Pre-delete read |
| 47 | `DELETE` | `DELETE` `200` | `.../locations/europe-west1/clusters/alloydbcluster-${uniqueId}/instances/`<br>`alloydbinstance-${uniqueId}` | LRO: delete -> done (#48)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_alloydbinstanceclientconnectionconfig.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
