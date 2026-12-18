# HTTP Lifecycle Report: `aiplatformreasoningengine-containerspec`

- **Primary Resource:** `AIPlatformReasoningEngine` (`aiplatform.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `aiplatformreasoningengine-cs-${uniqueId}`
- **Source Log:** `_http.log` (7 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:ab8794ffa005868c`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Reasoning Engine containerSpec test"`<br>**to:** `"Updated Reasoning Engine containerSpec test"` | Yes (#4 `GRPC`) | Yes |
| `spec.displayName` | **from:** `"reasoningengine-cs-${uniqueId}"`<br>**to:** `"reasoningengine-cs-updated-${uniqueId}"` | Yes (#4 `GRPC`) | Yes |
| `spec.spec.containerSpec.imageURI` | **from:** `"us-docker.pkg.dev/cloudrun/container/hello"`<br>**to:** `"us-docker.pkg.dev/cloudrun/container/hello:latest"` | Yes (#4 `GRPC`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ReasoningEngineService/`<br>`CreateReasoningEngine` | LRO: create -> done (#2)<br>Created resource |
| 3 | `CREATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ReasoningEngineService/`<br>`GetReasoningEngine` | Post-create read (matches `create.yaml`) |
| 4 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ReasoningEngineService/`<br>`UpdateReasoningEngine` | LRO: update -> done (#5)<br>updateMask: description, displayName, spec |
| 6 | `UPDATE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ReasoningEngineService/`<br>`GetReasoningEngine` | Post-update read (matches `update.yaml`) |
| 7 | `DELETE` | `GRPC` `200` | `/google.cloud.aiplatform.v1.ReasoningEngineService/`<br>`DeleteReasoningEngine` | LRO: delete -> done (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 3/3 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_aiplatformreasoningengine-containerspec.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
