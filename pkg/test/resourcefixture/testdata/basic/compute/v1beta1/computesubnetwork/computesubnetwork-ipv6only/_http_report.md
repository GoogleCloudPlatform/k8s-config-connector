# HTTP Lifecycle Report: `computesubnetwork-ipv6only`

- **Primary Resource:** `ComputeSubnetwork` (`compute.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `computesubnetwork-${uniqueId}`
- **Source Log:** `_http.log` (15 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:887c5de34beb7d7b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.logConfig.`<br>`.aggregationInterval` | **from:** *(unset)*<br>**to:** `"INTERVAL_10_MIN"` | Yes (#9 `PATCH`) | Yes |
| `spec.logConfig.flowSampling` | **from:** *(unset)*<br>**to:** `0.5` | Yes (#9 `PATCH`) | Yes |
| `spec.logConfig.metadata` | **from:** *(unset)*<br>**to:** `"INCLUDE_ALL_METADATA"` | Yes (#9 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../global/networks/${networkID}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../global/networks` | LRO: insert -> done (#3)<br>Created resource |
| 4 | `CREATE` | `GET` `200` | `.../global/networks/${networkID}` | Post-create read (matches `create.yaml`) |
| 5 | `CREATE` | `GET` `404` | `.../regions/us-central1/subnetworks/`<br>`${subnetworkID}` | Post-create eventual-consistency poll |
| 6 | `CREATE` | `POST` `200` | `.../regions/us-central1/subnetworks` | LRO: insert -> done (#7)<br>Composite create follow-up (`POST`) |
| 8 | `CREATE` | `GET` `200` | `.../regions/us-central1/subnetworks/`<br>`${subnetworkID}` | Post-create read (matches `create.yaml`) |
| 9 | `UPDATE` | `PATCH` `200` | `.../regions/us-central1/subnetworks/`<br>`${subnetworkID}` | LRO: compute.subnetworks.patch -> done (sync)<br>Updated resource (`PATCH`) |
| 10 | `UPDATE` | `GET` `200` | `.../regions/us-central1/subnetworks/`<br>`${subnetworkID}` | Post-update read (matches `update.yaml`) |
| 11 | `DELETE` | `DELETE` `200` | `.../regions/us-central1/subnetworks/`<br>`${subnetworkID}` | LRO: delete -> done (#12)<br>Deleted resource |
| 13 | `DELETE` | `GET` `200` | `.../global/networks/${networkID}` | Pre-delete read |
| 14 | `DELETE` | `DELETE` `200` | `.../global/networks/${networkID}` | LRO: delete -> done (#15)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computesubnetwork-ipv6only.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
