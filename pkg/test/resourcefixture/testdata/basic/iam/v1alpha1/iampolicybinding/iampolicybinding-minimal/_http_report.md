# HTTP Lifecycle Report: `iampolicybinding-minimal`

- **Primary Resource:** `IAMPolicyBinding` (`iam.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `iampolicybinding-mini-${uniqueId}`
- **Source Log:** `_http.log` (29 total HTTP entries, 15 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:161425100389f1bd`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** *(unset)*<br>**to:** `"Updated Display Name ${uniqueId}"` | Yes (#15 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPrincipalAccessBoundaryPolicy` | 9 | `CREATE`, `DELETE` |
| `IAMWorkloadIdentityPool` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 8 | `CREATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Pre-create existence check |
| 9 | `CREATE` | `POST` `200` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-mini-${uniqueId}` | LRO: create -> error (#10)<br>Created resource |
| 11 | `CREATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Post-create eventual-consistency poll |
| 12 | `CREATE` | `POST` `200` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-mini-${uniqueId}` | LRO: create -> done (#13)<br>Composite create follow-up (`POST`) |
| 14 | `UPDATE` | `GET` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Pre-update read |
| 15 | `UPDATE` | `PATCH` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | LRO: update -> done (#16)<br>updateMask: displayName |
| 17 | `DELETE` | `GET` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Pre-delete read |
| 18 | `DELETE` | `GET` `429` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Pre-delete read |
| 19 | `DELETE` | `GET` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Pre-delete read |
| 20 | `DELETE` | `DELETE` `200` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | LRO: delete -> done (#21)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iampolicybinding-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
