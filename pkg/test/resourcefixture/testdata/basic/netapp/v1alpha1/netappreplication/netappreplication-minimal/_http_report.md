# HTTP Lifecycle Report: `netappreplication-minimal`

- **Primary Resource:** `NetappReplication` (`netapp.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `netappreplication-${uniqueId}`
- **Source Log:** `_http.log` (38 total HTTP entries, 23 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:35e88483ca33da76`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.replicationSchedule` | **from:** `"EVERY_10_MINUTES"`<br>**to:** `"HOURLY"` | Yes (#20 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `NetAppStoragePool` | 14 | `CREATE`, `DELETE` |
| `NetAppVolume` | 9 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 10 | `CREATE` | `GET` `404` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | Pre-create existence check |
| 11 | `CREATE` | `POST` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/`<br>`replications`<br>`?replicationId=netappreplication-${uniqueId}` | LRO: create -> done (#12)<br>Created resource |
| 13 | `CREATE` | `GET` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 15 | `CREATE` | `GET` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 17 | `CREATE` | `GET` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 18 | `CREATE` | `GET` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 19 | `CREATE` | `GET` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 20 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | LRO: update -> done (#21)<br>updateMask: replicationSchedule |
| 22 | `DELETE` | `GET` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | Pre-delete read |
| 23 | `DELETE` | `POST` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}:stop` | LRO: stop-replication -> done (#25)<br>Teardown (`POST`) |
| 26 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/volumes/netappreplication-src-vol-${uniqueId}/replications/`<br>`netappreplication-${uniqueId}` | LRO: delete -> done (#27)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_netappreplication-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
