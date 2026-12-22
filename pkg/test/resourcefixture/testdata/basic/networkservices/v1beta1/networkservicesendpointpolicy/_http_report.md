# HTTP Lifecycle Report: `networkservicesendpointpolicy`

- **Primary Resource:** `NetworkServicesEndpointPolicy` (`networkservices.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `networkservicesendpointpolicy-${uniqueId}`
- **Source Log:** `_http.log` (34 total HTTP entries, 24 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2deb1eef65af7e11`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.endpointMatcher.`<br>`.metadataLabelMatcher.`<br>`.metadataLabels` | **from:** `[{"labelName": "filter-test", "labelValue": "true"}]`<br>**to:** `[{"labelName": "filter-update", "labelValue": "false"}]` | Yes (#17 `PATCH`) | Yes |
| `spec.trafficPortSelector.ports` | **from:** `["6767"]`<br>**to:** `["6767", "5050"]` | Yes (#17 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `NetworkSecurityAuthorizationPolicy` | 8 | `CREATE`, `DELETE` |
| `NetworkSecurityClientTLSPolicy` | 8 | `CREATE`, `DELETE` |
| `NetworkSecurityServerTLSPolicy` | 8 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 13 | `CREATE` | `GET` `404` | `.../locations/global/endpointPolicies/`<br>`networkservicesendpointpolicy-${uniqueId}` | Pre-create existence check |
| 14 | `CREATE` | `POST` `200` | `.../locations/global/endpointPolicies`<br>`?endpointPolicyId=networkservicesendpointpolicy-${uniqueId}` | LRO: create -> done (#15)<br>Created resource |
| 16 | `CREATE` | `GET` `200` | `.../locations/global/endpointPolicies/`<br>`networkservicesendpointpolicy-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 17 | `UPDATE` | `PATCH` `200` | `.../locations/global/endpointPolicies/`<br>`networkservicesendpointpolicy-${uniqueId}` | LRO: update -> done (#18)<br>Updated resource (`PATCH`) |
| 19 | `UPDATE` | `GET` `200` | `.../locations/global/endpointPolicies/`<br>`networkservicesendpointpolicy-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 20 | `DELETE` | `DELETE` `200` | `.../locations/global/endpointPolicies/`<br>`networkservicesendpointpolicy-${uniqueId}` | LRO: delete -> done (#21)<br>Deleted resource |
| 22 | `DELETE` | `GET` `404` | `.../locations/global/endpointPolicies/`<br>`networkservicesendpointpolicy-${uniqueId}` | Post-delete 404 confirmation |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_networkservicesendpointpolicy.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
