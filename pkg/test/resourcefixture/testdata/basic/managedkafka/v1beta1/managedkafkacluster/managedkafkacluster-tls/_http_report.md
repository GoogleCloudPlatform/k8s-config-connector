# HTTP Lifecycle Report: `managedkafkacluster-tls`

- **Primary Resource:** `ManagedKafkaCluster` (`managedkafka.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `managedkafkacluster-${uniqueId}`
- **Source Log:** `_http.log` (33 total HTTP entries, 24 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:0bbb4e6b632d29ef`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.tlsConfig.`<br>`.sslPrincipalMappingRules` | **from:** `"RULE:^CN=(.*?),OU=ServiceUsers.*$/$1@example.com/,DEFAULT"`<br>**to:** `"RULE:^CN=(.*?),OU=Apps.*$/$1@example.com/,DEFAULT"` | Yes (#17 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 9 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 5 | `CREATE`, `DELETE` |
| `PrivateCACAPool` | 10 | `CREATE`, `UPDATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 13 | `CREATE` | `GET` `404` | `.../locations/us-central1/clusters/`<br>`managedkafkacluster-${uniqueId}` | Pre-create existence check |
| 14 | `CREATE` | `POST` `200` | `.../locations/us-central1/clusters`<br>`?clusterId=managedkafkacluster-${uniqueId}` | LRO: create -> done (#15)<br>Created resource |
| 16 | `UPDATE` | `GET` `200` | `.../locations/us-central1/clusters/`<br>`managedkafkacluster-${uniqueId}` | Pre-update read |
| 17 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/clusters/`<br>`managedkafkacluster-${uniqueId}` | LRO: update -> done (#19)<br>updateMask: tlsConfig.sslPrincipalMappingRules |
| 20 | `UPDATE` | `GET` `200` | `.../locations/us-central1/clusters/`<br>`managedkafkacluster-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 21 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/clusters/`<br>`managedkafkacluster-${uniqueId}` | LRO: delete -> done (#23)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_managedkafkacluster-tls.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
