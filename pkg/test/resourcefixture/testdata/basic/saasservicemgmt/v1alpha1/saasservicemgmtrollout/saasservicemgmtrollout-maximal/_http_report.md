# HTTP Lifecycle Report: `saasservicemgmtrollout-maximal`

- **Primary Resource:** `SaaSServiceMgmtRollout` (`saasservicemgmt.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `saasservicemgmtrollout-${uniqueId}`
- **Source Log:** `_http.log` (11 total HTTP entries, 5 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:559449126f46b10c`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.control.runParams.`<br>`.retryFailedOperations` | **from:** `false`<br>**to:** `true` | Yes (#7 `PATCH`) | Yes |
| `spec.`<br>`.rolloutOrchestrationStrategy` | **from:** `"Google.Cloud.Simple.AllAtOnce"`<br>**to:** `"Google.Cloud.Simple.OneLocationAtATime"` | Yes (#7 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `SaasServiceMgmtRelease` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../locations/us-central1/rollouts/`<br>`saasservicemgmtrollout-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../locations/us-central1/rollouts`<br>`?rolloutId=saasservicemgmtrollout-${uniqueId}` | Created resource |
| 6 | `CREATE` | `GET` `200` | `.../locations/us-central1/rollouts/`<br>`saasservicemgmtrollout-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 7 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/rollouts/`<br>`saasservicemgmtrollout-${uniqueId}` | updateMask: control, rolloutOrchestrationStrategy |
| 8 | `UPDATE` | `GET` `200` | `.../locations/us-central1/rollouts/`<br>`saasservicemgmtrollout-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 9 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/rollouts/`<br>`saasservicemgmtrollout-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_saasservicemgmtrollout-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
