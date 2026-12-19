# HTTP Lifecycle Report: `bigtableinstancebasic`

- **Primary Resource:** `BigtableInstance` (`bigtable.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `btinstance-${uniqueId}`
- **Source Log:** `_http.log` (22 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:162f96813761df0a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.edition` | **from:** `"ENTERPRISE"`<br>**to:** `"ENTERPRISE_PLUS"` | Yes (#11 `GRPC`, #12 `GRPC`, #14 `GRPC`, #16 `GRPC`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListInstances` | Pre-create read |
| 2 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`CreateInstance` | LRO: create -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListInstances` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Post-create read (matches `create.yaml`) |
| 6 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListInstances` | Post-create read (matches `create.yaml`) |
| 7 | `CREATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Post-create read (matches `create.yaml`) |
| 8 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListInstances` | Pre-update read |
| 9 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Pre-update read |
| 10 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Pre-update read |
| 11 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`PartialUpdateInstance` | LRO: PartialUpdateInstance -> done (sync)<br>updateMask: displayName, type, edition |
| 12 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`PartialUpdateCluster` | LRO: PartialUpdateCluster -> done (#13)<br>updateMask: serveNodes, clusterConfig.clusterAutoscalingConfig |
| 14 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`PartialUpdateCluster` | LRO: PartialUpdateCluster -> done (#15)<br>updateMask: serveNodes, clusterConfig.clusterAutoscalingConfig |
| 16 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`PartialUpdateCluster` | LRO: PartialUpdateCluster -> done (#17)<br>updateMask: serveNodes, clusterConfig.clusterAutoscalingConfig |
| 18 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListInstances` | Post-update read (matches `update.yaml`) |
| 19 | `UPDATE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Post-update read (matches `update.yaml`) |
| 20 | `DELETE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListInstances` | Pre-delete read |
| 21 | `DELETE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`ListClusters` | Pre-delete read |
| 22 | `DELETE` | `GRPC` `200` | `/google.bigtable.admin.v2.BigtableInstanceAdmin/`<br>`DeleteInstance` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent across 4 `UPDATE` mutation RPCs.
- [x] **V3 (End-State):** Final GCP response and `_generated_object_bigtableinstancebasic.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
