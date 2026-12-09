# HTTP Lifecycle Report: `replicationmemorystoreinstance`

- **Primary Resource:** `MemorystoreInstance` (`memorystore.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `instance-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:393c9797c4b88653`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.`<br>`.crossInstanceReplicationConfig.`<br>`.instanceRole` | **from:** `"SECONDARY"`<br>**to:** `"PRIMARY"` | Yes (#9 `PATCH`) | Yes |
| `spec.`<br>`.crossInstanceReplicationConfig.`<br>`.primaryInstance.instanceRef` | **from:** `"dependency-instance-${uniqueId}"`<br>**to:** *(unset)* | Yes (#9 `PATCH`) | Yes |
| `spec.`<br>`.crossInstanceReplicationConfig.`<br>`.secondaryInstances` | **from:** *(unset)*<br>**to:** `[{"instanceRef": {"name": "dependency-instance-${uniqueId}"}}]` | Yes (#9 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-central1/instances/`<br>`dependency-instance-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-central1/instances`<br>`?instanceId=dependency-instance-${uniqueId}` | LRO: create -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `404` | `.../locations/us-east1/instances/`<br>`instance-${uniqueId}` | Post-create eventual-consistency poll |
| 5 | `CREATE` | `POST` `200` | `.../locations/us-east1/instances`<br>`?instanceId=instance-${uniqueId}` | LRO: create -> done (#7)<br>Composite create follow-up (`POST`) |
| 6 | `CREATE` | `GET` `200` | `.../locations/us-central1/instances/`<br>`dependency-instance-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 8 | `UPDATE` | `GET` `200` | `.../locations/us-east1/instances/`<br>`instance-${uniqueId}` | Pre-update read |
| 9 | `UPDATE` | `PATCH` `200` | `.../locations/us-east1/instances/`<br>`instance-${uniqueId}` | LRO: update -> done (#10)<br>updateMask: crossInstanceReplicationConfig |
| 11 | `DELETE` | `GET` `200` | `.../locations/us-east1/instances/`<br>`instance-${uniqueId}` | Pre-delete read |
| 12 | `DELETE` | `GET` `200` | `.../locations/us-central1/instances/`<br>`dependency-instance-${uniqueId}` | Pre-delete read |
| 13 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/instances/`<br>`dependency-instance-${uniqueId}` | LRO: delete -> done (#14)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_replicationmemorystoreinstance.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
