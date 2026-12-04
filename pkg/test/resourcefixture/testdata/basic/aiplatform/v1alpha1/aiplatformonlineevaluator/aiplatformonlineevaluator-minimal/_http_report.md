# HTTP Lifecycle Report: `aiplatformonlineevaluator-minimal`

- **Primary Resource:** `AIPlatformOnlineEvaluator` (`aiplatform.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `aiplatformonlineevaluator-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9bde77ba98c8daa8`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** `"onlineevaluator-${uniqueId}"`<br>**to:** `"onlineevaluator-updated-${uniqueId}"` | Yes (#7 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `AIPlatformReasoningEngine` | 7 | `CREATE`, `UPDATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1beta1.OnlineEvaluatorService/`<br>`CreateOnlineEvaluator` | Created resource |
| 6 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1beta1.OnlineEvaluatorService/`<br>`GetOnlineEvaluator` | Post-create read (matches `create.yaml`) |
| 7 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1beta1.OnlineEvaluatorService/`<br>`UpdateOnlineEvaluator` | updateMask: displayName |
| 9 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1beta1.OnlineEvaluatorService/`<br>`GetOnlineEvaluator` | Post-update read (matches `update.yaml`) |
| 10 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1beta1.OnlineEvaluatorService/`<br>`DeleteOnlineEvaluator` | LRO: delete -> pending (#11)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_aiplatformonlineevaluator-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
