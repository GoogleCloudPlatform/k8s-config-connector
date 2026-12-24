# HTTP Lifecycle Report: `privilegedaccessmanagerentitlementbasicproject`

- **Primary Resource:** `PrivilegedAccessManagerEntitlement` (`privilegedaccessmanager.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `privilegedaccessmanagerentitlement-${uniqueId}`
- **Source Log:** `_http.log` (21 total HTTP entries, 12 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:8a4eb7ab894563f9`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.eligibleUsers` | **from:** `[{"principals": ["serviceAccount:gsa-1-${uniqueId}@${projectI...`<br>**to:** `[{"principals": ["serviceAccount:gsa-2-${uniqueId}@${projectI...` | Yes (#13 `PATCH`) | Yes |
| `spec.forceDelete` | **from:** `false`<br>**to:** `true` | N/A (KCC client-side policy) | Yes |
| `spec.maxRequestDuration` | **from:** `"1800s"`<br>**to:** `"1h0m0s"` | Yes (#13 `PATCH`) | Yes |
| `spec.privilegedAccess.`<br>`.gcpIAMAccess.roleBindings` | **from:** `[{"role": "roles/pubsub.admin"}]`<br>**to:** `[{"role": "roles/storage.admin"}]` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMServiceAccount` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 9 | `CREATE` | `GET` `404` | `.../locations/global/entitlements/`<br>`privilegedaccessmanagerentitlement-${uniqueId}` | Pre-create existence check |
| 10 | `CREATE` | `POST` `200` | `.../locations/global/entitlements`<br>`?entitlementId=privilegedaccessmanagerentitlement-${uniqueId}` | LRO: create -> done (#11)<br>Created resource |
| 12 | `UPDATE` | `GET` `200` | `.../locations/global/entitlements/`<br>`privilegedaccessmanagerentitlement-${uniqueId}` | Pre-update read |
| 13 | `UPDATE` | `PATCH` `200` | `.../locations/global/entitlements/`<br>`privilegedaccessmanagerentitlement-${uniqueId}` | LRO: update -> done (#14)<br>updateMask: eligibleUsers, maxRequestDuration, privilegedAccess |
| 15 | `DELETE` | `GET` `200` | `.../locations/global/entitlements/`<br>`privilegedaccessmanagerentitlement-${uniqueId}` | Pre-delete read |
| 16 | `DELETE` | `DELETE` `200` | `.../locations/global/entitlements/`<br>`privilegedaccessmanagerentitlement-${uniqueId}`<br>`?force=true` | LRO: delete -> done (#17)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_privilegedaccessmanagerentitlementbasicproject.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
