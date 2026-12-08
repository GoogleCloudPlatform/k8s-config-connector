# HTTP Lifecycle Report: `iampolicybinding-maximal`

- **Primary Resource:** `IAMPolicyBinding` (`iam.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `iampolicybinding-max-${uniqueId}`
- **Source Log:** `_http.log` (27 total HTTP entries, 15 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:454da4d4df9aef6b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.annotations.foo` | **from:** `"bar"`<br>**to:** `"baz"` | Yes (#15 `PATCH`) | Yes |
| `spec.condition.description` | **from:** `"Restrict to service accounts"`<br>**to:** `"Updated description for condition"` | Yes (#15 `PATCH`) | Yes |
| `spec.condition.title` | **from:** `"Service Account Only"`<br>**to:** `"Updated Title"` | Yes (#15 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Maximal IAM Policy Binding ${uniqueId}"`<br>**to:** `"Updated Maximal IAM Policy Binding ${uniqueId}"` | Yes (#15 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPrincipalAccessBoundaryPolicy` | 9 | `CREATE`, `DELETE` |
| `IAMWorkloadIdentityPool` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 8 | `CREATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-max-${uniqueId}` | Pre-create existence check |
| 9 | `CREATE` | `POST` `200` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-max-${uniqueId}` | LRO: create -> error (#10)<br>Created resource |
| 11 | `CREATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-max-${uniqueId}` | Post-create eventual-consistency poll |
| 12 | `CREATE` | `POST` `200` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-max-${uniqueId}` | LRO: create -> done (#13)<br>Composite create follow-up (`POST`) |
| 14 | `UPDATE` | `GET` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-max-${uniqueId}` | Pre-update read |
| 15 | `UPDATE` | `PATCH` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-max-${uniqueId}` | LRO: update -> done (#16)<br>updateMask: annotations, condition, displayName |
| 17 | `DELETE` | `GET` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-max-${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `DELETE` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-max-${uniqueId}` | LRO: delete -> done (#19)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iampolicybinding-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
