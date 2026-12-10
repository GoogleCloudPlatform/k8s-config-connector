# HTTP Lifecycle Report: `computewiregroup-maximal`

- **Primary Resource:** `ComputeWireGroup` (`compute.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `computewiregroup-maximal-${uniqueId}`
- **Source Log:** `_http.log` (16 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:f0a87d9e7be163f1`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.adminEnabled` | **from:** `true`<br>**to:** `false` | Yes (#9 `PATCH`) | Yes |
| `spec.description` | **from:** `"Initial description for maximal wire group"`<br>**to:** `"Updated description for maximal wire group"` | Yes (#9 `PATCH`) | Yes |
| `spec.wireProperties.`<br>`.bandwidthUnmetered` | **from:** `10`<br>**to:** `20` | Yes (#9 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeCrossSiteNetwork` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `.../global/crossSiteNetworks/${crossSiteNetworkID}/wireGroups/`<br>`${wireGroupID}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `.../global/crossSiteNetworks/${crossSiteNetworkID}/`<br>`wireGroups` | LRO: insert -> done (#7)<br>Created resource |
| 8 | `CREATE` | `GET` `200` | `.../global/crossSiteNetworks/${crossSiteNetworkID}/wireGroups/`<br>`${wireGroupID}` | Post-create read (matches `create.yaml`) |
| 9 | `UPDATE` | `PATCH` `200` | `.../global/crossSiteNetworks/${crossSiteNetworkID}/wireGroups/`<br>`${wireGroupID}` | LRO: patch -> done (#10)<br>updateMask: admin_enabled, description, wire_properties |
| 11 | `UPDATE` | `GET` `200` | `.../global/crossSiteNetworks/${crossSiteNetworkID}/wireGroups/`<br>`${wireGroupID}` | Post-update read (matches `update.yaml`) |
| 12 | `DELETE` | `DELETE` `200` | `.../global/crossSiteNetworks/${crossSiteNetworkID}/wireGroups/`<br>`${wireGroupID}` | LRO: delete -> done (#13)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_computewiregroup-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
