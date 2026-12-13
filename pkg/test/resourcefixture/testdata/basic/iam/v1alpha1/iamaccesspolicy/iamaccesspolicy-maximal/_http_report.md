# HTTP Lifecycle Report: `iamaccesspolicy-maximal`

- **Primary Resource:** `IAMAccessPolicy` (`iam.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `iamaccesspolicy-max-${uniqueId}`
- **Source Log:** `_http.log` (28 total HTTP entries, 19 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:2608aa383174c085`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.annotations.example.`<br>`.com/annotation` | **from:** `"initial-annotation"`<br>**to:** `"updated-annotation"` | Yes (#20 `PATCH`) | Yes |
| `spec.details.rules` | **from:** `[{"conditions": {"eventarc.googleapis.com": {"description": "...`<br>**to:** `[{"conditions": {"eventarc.googleapis.com": {"description": "...` | Yes (#20 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Maximal Access Policy ${uniqueId}"`<br>**to:** `"Updated Maximal Access Policy ${uniqueId}"` | Yes (#20 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMServiceAccount` | 19 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 16 | `CREATE` | `GET` `404` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-max-${uniqueId}` | Pre-create existence check |
| 17 | `CREATE` | `POST` `200` | `.../locations/global/accessPolicies`<br>`?accessPolicyId=iamaccesspolicy-max-${uniqueId}` | LRO: create -> done (#18)<br>Created resource |
| 19 | `UPDATE` | `GET` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-max-${uniqueId}` | Pre-update read |
| 20 | `UPDATE` | `PATCH` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-max-${uniqueId}` | LRO: update -> done (#21)<br>Updated resource (`PATCH`) |
| 22 | `DELETE` | `GET` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-max-${uniqueId}` | Pre-delete read |
| 23 | `DELETE` | `DELETE` `200` | `.../locations/global/accessPolicies/`<br>`iamaccesspolicy-max-${uniqueId}` | LRO: delete -> done (#24)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iamaccesspolicy-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
