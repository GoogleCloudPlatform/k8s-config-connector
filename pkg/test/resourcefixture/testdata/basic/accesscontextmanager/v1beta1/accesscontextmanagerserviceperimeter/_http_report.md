# HTTP Lifecycle Report: `accesscontextmanagerserviceperimeter`

- **Primary Resource:** `AccessContextManagerServicePerimeter` (`accesscontextmanager.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `kccsvcperimeter${uniqueId}`
- **Source Log:** `_http.log` (19 total HTTP entries, 12 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:1bccb2b12dcfa5d0`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.spec.accessLevels` | **from:** *(unset)*<br>**to:** `[{"name": "acl${uniqueId}"}]` | Yes (#13 `PATCH`) | Yes |
| `spec.spec.egressPolicies` | **from:** *(unset)*<br>**to:** `[{"egressFrom": {"identities": [{"serviceAccountRef": {"name"...` | Yes (#13 `PATCH`) | Yes |
| `spec.spec.ingressPolicies` | **from:** *(unset)*<br>**to:** `[{"ingressFrom": {"identities": [{"serviceAccountRef": {"name...` | Yes (#13 `PATCH`) | Yes |
| `spec.spec.resources` | **from:** *(unset)*<br>**to:** `[{"projectRef": {"name": "project-${uniqueId}"}}]` | Yes (#13 `PATCH`) | Yes |
| `spec.spec.restrictedServices` | **from:** *(unset)*<br>**to:** `["notebooks.googleapis.com"]` | Yes (#13 `PATCH`) | Yes |
| `spec.status.egressPolicies` | **from:** `[{"egressTo": {"resources": [{"external": "*"}]}}]`<br>**to:** `[{"egressFrom": {"identities": [{"group": "kcc-eng@google.com...` | Yes (#13 `PATCH`) | Yes |
| `spec.status.ingressPolicies` | **from:** `[{"ingressTo": {"resources": [{"external": "*"}]}}]`<br>**to:** `[{"ingressFrom": {"identities": [{"group": "kcc-eng@google.co...` | Yes (#13 `PATCH`) | Yes |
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
- [x] **V2 (Update):** 10/10 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_accesscontextmanagerserviceperimeter.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
