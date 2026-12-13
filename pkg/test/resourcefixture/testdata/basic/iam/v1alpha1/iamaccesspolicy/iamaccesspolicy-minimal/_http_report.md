# HTTP Lifecycle Report: `iamaccesspolicy-minimal`

- **Primary Resource:** `IAMAccessPolicy` (`iam.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `iamaccesspolicy-mini-${uniqueId}`
- **Source Log:** `_http.log` (14 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:3fc327f591121265`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.details.rules` | **from:** `[{"effect": "ALLOW", "operation": {"permissions": ["eventarc....`<br>**to:** `[{"description": "Updated rule description ${uniqueId}", "eff...` | Yes (#8 `PATCH`) | Yes |
| `spec.displayName` | **from:** *(unset)*<br>**to:** `"Updated Display Name ${uniqueId}"` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMServiceAccount` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-mini-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../locations/global/accessPolicies`<br>`?accessPolicyId=iamaccesspolicy-mini-${uniqueId}` | LRO: create -> done (#6)<br>Created resource |
| 7 | `UPDATE` | `GET` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-mini-${uniqueId}` | Pre-update read |
| 8 | `UPDATE` | `PATCH` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-mini-${uniqueId}` | LRO: update -> done (#9)<br>Updated resource (`PATCH`) |
| 10 | `DELETE` | `GET` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-mini-${uniqueId}` | Pre-delete read |
| 11 | `DELETE` | `DELETE` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-mini-${uniqueId}` | LRO: delete -> done (#12)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iamaccesspolicy-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
