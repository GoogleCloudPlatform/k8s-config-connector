# HTTP Lifecycle Report: `dialogflowcxgenerativesetting-maximal`

- **Primary Resource:** `DialogflowCXGenerativeSetting` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowcxgenerativesetting-${uniqueId}`
- **Source Log:** `_http.log` (8 total HTTP entries, 3 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:86a2765d90572eae`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.fallbackSettings.`<br>`.promptTemplates` | **from:** `[{"displayName": "custom-prompt", "frozen": false, "promptTex...`<br>**to:** `[{"displayName": "custom-prompt-updated", "frozen": false, "p...` | Yes (#5 `PATCH`) | Yes |
| `spec.fallbackSettings.`<br>`.selectedPrompt` | **from:** `"custom-prompt"`<br>**to:** `"custom-prompt-updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.generativeSafetySettings.`<br>`.bannedPhrases` | **from:** `[{"languageCode": "en", "text": "forbidden phrase"}]`<br>**to:** `[{"languageCode": "en", "text": "updated forbidden phrase"}]` | Yes (#5 `PATCH`) | Yes |
| `spec.knowledgeConnectorSettings.`<br>`.agent` | **from:** `"Assistant"`<br>**to:** `"Assistant Updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.knowledgeConnectorSettings.`<br>`.agentIdentity` | **from:** `"virtual assistant"`<br>**to:** `"automated assistant"` | Yes (#5 `PATCH`) | Yes |
| `spec.knowledgeConnectorSettings.`<br>`.agentScope` | **from:** `"Public documentation"`<br>**to:** `"Updated documentation"` | Yes (#5 `PATCH`) | Yes |
| `spec.knowledgeConnectorSettings.`<br>`.business` | **from:** `"Config Connector Inc"`<br>**to:** `"Config Connector Inc Updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.knowledgeConnectorSettings.`<br>`.businessDescription` | **from:** `"Infrastructure automation provider"`<br>**to:** `"Updated infrastructure automation provider"` | Yes (#5 `PATCH`) | Yes |
| `spec.knowledgeConnectorSettings.`<br>`.disableDataStoreFallback` | **from:** `true`<br>**to:** `false` | Yes (#5 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DialogflowCXAgent` | 3 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `200` | `.../locations/global/agents/eeacd85f-f501-4150-91bd-12edaf8920c7/`<br>`generativeSettings`<br>`?languageCode=en` | Pre-create read |
| 3 | `CREATE` | `PATCH` `200` | `.../locations/global/agents/eeacd85f-f501-4150-91bd-12edaf8920c7/`<br>`generativeSettings` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/global/agents/eeacd85f-f501-4150-91bd-12edaf8920c7/`<br>`generativeSettings`<br>`?languageCode=en` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/global/agents/eeacd85f-f501-4150-91bd-12edaf8920c7/`<br>`generativeSettings` | updateMask: fallbackSettings, generativeSafetySettings, knowledgeConnectorSettings |
| 6 | `DELETE` | `GET` `200` | `.../locations/global/agents/eeacd85f-f501-4150-91bd-12edaf8920c7/`<br>`generativeSettings`<br>`?languageCode=en` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 9/9 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowcxgenerativesetting-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
