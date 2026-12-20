# HTTP Lifecycle Report: `accessapprovalsetting-minimal`

- **Primary Resource:** `AccessApprovalSetting` (`accessapproval.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `accessapprovalsetting-minimal-${uniqueId}`
- **Source Log:** `_http.log` (8 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:b1dae2a3637bb5b2`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.notificationEmails` | **from:** `["test-minimal-${uniqueId}@example.com"]`<br>**to:** `["test-minimal-updated-${uniqueId}@example.com"]` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../accessApprovalSettings` | Pre-create read |
| 2 | `CREATE` | `PATCH` `200` | `.../accessApprovalSettings` | Created resource |
| 3 | `CREATE` | `GET` `200` | `.../accessApprovalSettings` | Post-create read (matches `create.yaml`) |
| 4 | `UPDATE` | `PATCH` `200` | `.../accessApprovalSettings` | updateMask: notificationEmails |
| 5 | `UPDATE` | `GET` `200` | `.../accessApprovalSettings` | Post-update read (matches `update.yaml`) |
| 6 | `UPDATE` | `GET` `200` | `.../accessApprovalSettings` | Post-update read (matches `update.yaml`) |
| 7 | `UPDATE` | `GET` `200` | `.../accessApprovalSettings` | Post-update read (matches `update.yaml`) |
| 8 | `DELETE` | `DELETE` `200` | `.../accessApprovalSettings` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_accessapprovalsetting-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
