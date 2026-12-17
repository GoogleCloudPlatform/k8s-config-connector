# HTTP Lifecycle Report: `networksecurityinterceptendpointgroupassociation-maximal`

- **Primary Resource:** `NetworkSecurityInterceptEndpointGroupAssociation` (`networksecurity.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `interceptega-max-${uniqueId}`
- **Source Log:** `_http.log` (37 total HTTP entries, 28 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:a3e89de678cdf48b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.labels.env` | **from:** `"test"`<br>**to:** `"staging"` | Yes (#21 `PATCH`) | Yes |
| `spec.labels.tier` | **from:** `"standard"`<br>**to:** `"premium"` | Yes (#21 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeNetwork` | 14 | `CREATE`, `DELETE` |
| `NetworkSecurityInterceptDeploymentGroup` | 7 | `CREATE`, `DELETE` |
| `NetworkSecurityInterceptEndpointGroup` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 17 | `CREATE` | `GET` `404` | `.../locations/global/interceptEndpointGroupAssociations/`<br>`interceptega-max-${uniqueId}` | Pre-create existence check |
| 18 | `CREATE` | `POST` `200` | `.../locations/global/`<br>`interceptEndpointGroupAssociations`<br>`?interceptEndpointGroupAssociationId=interceptega-max-${uniqueId}` | LRO: create -> done (#19)<br>Created resource |
| 20 | `CREATE` | `GET` `200` | `.../locations/global/interceptEndpointGroupAssociations/`<br>`interceptega-max-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 21 | `UPDATE` | `PATCH` `200` | `.../locations/global/interceptEndpointGroupAssociations/`<br>`interceptega-max-${uniqueId}` | LRO: update -> done (#22)<br>updateMask: labels |
| 23 | `UPDATE` | `GET` `200` | `.../locations/global/interceptEndpointGroupAssociations/`<br>`interceptega-max-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 24 | `DELETE` | `DELETE` `200` | `.../locations/global/interceptEndpointGroupAssociations/`<br>`interceptega-max-${uniqueId}` | LRO: delete -> done (#25)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_networksecurityinterceptendpointgroupassociation-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
