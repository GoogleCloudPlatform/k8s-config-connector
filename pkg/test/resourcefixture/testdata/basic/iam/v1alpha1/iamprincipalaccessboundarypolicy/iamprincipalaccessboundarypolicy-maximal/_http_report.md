# HTTP Lifecycle Report: `iamprincipalaccessboundarypolicy-maximal`

- **Primary Resource:** `IAMPrincipalAccessBoundaryPolicy` (`iam.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `iampabpolicy-max-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9b01a42f7a62a683`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.annotations.kcc-test` | **from:** `"true"`<br>**to:** `"updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.details.enforcementVersion` | **from:** `"1"`<br>**to:** `"2"` | Yes (#5 `PATCH`) | Yes |
| `spec.details.rules` | **from:** `[{"description": "First rule", "effect": "ALLOW", "resources"...`<br>**to:** `[{"description": "Updated first rule", "effect": "ALLOW", "re...` | Yes (#5 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Maximal PAB Policy ${uniqueId}"`<br>**to:** `"Updated Maximal PAB Policy ${uniqueId}"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/global/principalAccessBoundaryPolicies/`<br>`iampabpolicy-max-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/global/`<br>`principalAccessBoundaryPolicies`<br>`?principalAccessBoundaryPolicyId=iampabpolicy-max-${uniqueId}` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/principalAccessBoundaryPolicies/`<br>`iampabpolicy-max-${uniqueId}` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/global/principalAccessBoundaryPolicies/`<br>`iampabpolicy-max-${uniqueId}` | LRO: update -> done (#6)<br>updateMask: annotations, details, displayName |
| 7 | `DELETE` | `GET` `200` | `.../locations/global/principalAccessBoundaryPolicies/`<br>`iampabpolicy-max-${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/global/principalAccessBoundaryPolicies/`<br>`iampabpolicy-max-${uniqueId}` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iamprincipalaccessboundarypolicy-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
