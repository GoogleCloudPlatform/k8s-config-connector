# HTTP Lifecycle Report: `accesscontextmanagerserviceperimeter`

- **Primary Resource:** `AccessContextManagerServicePerimeter` (`accesscontextmanager.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `kccsvcperimeter${uniqueId}`
- **Source Log:** `_http.log` (19 total HTTP entries, 12 dependency entries)
- **Validation Status:** FAIL (4/7 checks passed)
- **Integrity Hash:** `sha256:1bccb2b12dcfa5d0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.spec.accessLevels` | **from:** *(unset)*<br>**to:** `[{"name": "acl${uniqueId}"}]` | Yes (#13 `PATCH`) | Yes |
| `spec.spec.egressPolicies` | **from:** *(unset)*<br>**to:** `[{"egressFrom": {"identities": [{"serviceAccountRef": {"name"...` | No | No (mismatch) |
| `spec.spec.ingressPolicies` | **from:** *(unset)*<br>**to:** `[{"ingressFrom": {"identities": [{"serviceAccountRef": {"name...` | No | No (mismatch) |
| `spec.spec.resources` | **from:** *(unset)*<br>**to:** `[{"projectRef": {"name": "project-${uniqueId}"}}]` | No | No (mismatch) |
| `spec.spec.restrictedServices` | **from:** *(unset)*<br>**to:** `["notebooks.googleapis.com"]` | Yes (#13 `PATCH`) | Yes |
| `spec.status.egressPolicies` | **from:** `[{"egressTo": {"resources": [{"external": "*"}]}}]`<br>**to:** `[{"egressFrom": {"identities": [{"group": "kcc-eng@google.com...` | No | No (mismatch) |
| `spec.status.ingressPolicies` | **from:** `[{"ingressTo": {"resources": [{"external": "*"}]}}]`<br>**to:** `[{"ingressFrom": {"identities": [{"group": "kcc-eng@google.co...` | No | No (mismatch) |
| `spec.status.restrictedServices` | **from:** *(unset)*<br>**to:** `["bigquery.googleapis.com"]` | Yes (#13 `PATCH`) | Yes |
| `spec.title` | **from:** `"default policy ${uniqueId}"`<br>**to:** `"default policy ${uniqueId} 2"` | Yes (#13 `PATCH`) | Yes |
| `spec.useExplicitDryRunSpec` | **from:** *(unset)*<br>**to:** `true` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `AccessContextManagerAccessLevel` | 5 | `CREATE`, `DELETE` |
| `IAMServiceAccount` | 6 | `CREATE`, `DELETE` |
| `Project` | 1 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `200` | `/v1/projects/cnrm-barni-2/billingInfo` | Pre-create read |
| 10 | `CREATE` | `GET` `404` | `/v1/accessPolicies/578359180191/servicePerimeters/`<br>`kccsvcperimeter${uniqueId}` | Pre-create existence check |
| 11 | `CREATE` | `POST` `200` | `/v1/accessPolicies/578359180191/`<br>`servicePerimeters` | LRO: create -> done (sync)<br>Created resource |
| 12 | `CREATE` | `GET` `200` | `/v1/accessPolicies/578359180191/servicePerimeters/`<br>`kccsvcperimeter${uniqueId}` | Post-create read (matches `create.yaml`) |
| 13 | `UPDATE` | `PATCH` `200` | `/v1/accessPolicies/578359180191/servicePerimeters/`<br>`kccsvcperimeter${uniqueId}` | LRO: update -> done (sync)<br>updateMask: title, status, spec, useExplicitDryRunSpec |
| 14 | `UPDATE` | `GET` `200` | `/v1/accessPolicies/578359180191/servicePerimeters/`<br>`kccsvcperimeter${uniqueId}` | Post-update read (matches `update.yaml`) |
| 15 | `DELETE` | `DELETE` `200` | `/v1/accessPolicies/578359180191/servicePerimeters/`<br>`kccsvcperimeter${uniqueId}` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [ ] **V2 (Update):** 5/10 mutated fields from `update.yaml` sent in `UPDATE` phase; missing: `spec.spec.egressPolicies`, `spec.spec.ingressPolicies`, `spec.spec.resources`, `spec.status.egressPolicies`, `spec.status.ingressPolicies`.
  - `<hint_for_agent>`: DROPPED UPDATE FIELD(S): `update.yaml` modified `spec.spec.egressPolicies`, `spec.spec.ingressPolicies`, `spec.spec.resources`, `spec.status.egressPolicies`, `spec.status.ingressPolicies`, but the value was not found in any UPDATE mutation request body or query parameter. Verify the mapper ToProto/KRM-to-GCP conversion and `updateMask`.
- [ ] **V3 (End-State):** 5/10 updated fields verified in final GCP state; mismatch on: `spec.spec.egressPolicies`, `spec.spec.ingressPolicies`, `spec.spec.resources`, `spec.status.egressPolicies`, `spec.status.ingressPolicies`.
  - `<hint_for_agent>`: END-STATE MISMATCH: After the UPDATE phase, the final GCP resource state did not reflect the updated value for `spec.spec.egressPolicies`, `spec.spec.ingressPolicies`, `spec.spec.resources`, `spec.status.egressPolicies`, `spec.status.ingressPolicies`. Check if the GCP API ignored the field (e.g. missing from updateMask) or if MockGCP/RealGCP response normalization stripped it.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [ ] **V7 (Authenticity & Hand-Edit Integrity):** Protobuf schema violation: stanza #11 (`POST`) response failed protobuf schema for `@type` "type.googleapis.com/google.identity.accesscontextmanager.v1.ServicePerimeter": proto: (line 1:2): unknown field "etag".
  - `<hint_for_agent>`: HAND-EDITED OR HALLUCINATED PROTO PAYLOAD DETECTED: One or more JSON payloads or @type URLs in _http.log violate the protobuf schema in .build/googleapis.pb. Do not hand-edit _http.log; re-record against RealGCP.
