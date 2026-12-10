# HTTP Lifecycle Report: `dialogflowcxgenerativesetting-minimal`

- **Primary Resource:** `DialogflowCXGenerativeSetting` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowcxgenerativesetting-${uniqueId}`
- **Source Log:** `_http.log` (6 total HTTP entries, 3 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:8a1fcf4ad17660ba`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.knowledgeConnectorSettings.`<br>`.business` | **from:** *(unset)*<br>**to:** `"Config Connector"` | Yes (#3 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DialogflowCXAgent` | 3 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `200` | `.../locations/global/agents/0fde8833-fa15-4746-ac44-5a632248c90f/`<br>`generativeSettings`<br>`?languageCode=en` | Pre-create read |
| 3 | `UPDATE` | `PATCH` `200` | `.../locations/global/agents/0fde8833-fa15-4746-ac44-5a632248c90f/`<br>`generativeSettings` | updateMask: knowledgeConnectorSettings |
| 4 | `DELETE` | `GET` `200` | `.../locations/global/agents/0fde8833-fa15-4746-ac44-5a632248c90f/`<br>`generativeSettings`<br>`?languageCode=en` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource acquired via existing state (`GET 200 OK` in `CREATE` phase).
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowcxgenerativesetting-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
