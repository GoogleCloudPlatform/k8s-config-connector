# HTTP Lifecycle Report: `ccinsightssetting-maximal`

- **Primary Resource:** `CCInsightsSetting` (`contactcenterinsights.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ccinsightssetting-maximal-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:90fa6915fd319791`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.analysisConfig.`<br>`.annotatorSelector.`<br>`.runEntityAnnotator` | **from:** `true`<br>**to:** `false` | Yes (#4 `PATCH`) | Yes |
| `spec.analysisConfig.`<br>`.annotatorSelector.`<br>`.runIntentAnnotator` | **from:** `true`<br>**to:** `false` | Yes (#4 `PATCH`) | Yes |
| `spec.analysisConfig.`<br>`.annotatorSelector.`<br>`.runInterruptionAnnotator` | **from:** `true`<br>**to:** `false` | Yes (#4 `PATCH`) | Yes |
| `spec.analysisConfig.`<br>`.annotatorSelector.`<br>`.runSentimentAnnotator` | **from:** `true`<br>**to:** `false` | Yes (#4 `PATCH`) | Yes |
| `spec.analysisConfig.`<br>`.annotatorSelector.`<br>`.runSilenceAnnotator` | **from:** `true`<br>**to:** `false` | Yes (#4 `PATCH`) | Yes |
| `spec.analysisConfig.`<br>`.annotatorSelector.`<br>`.summarizationConfig.`<br>`.summarizationModel` | **from:** `"BASELINE_MODEL"`<br>**to:** `"BASELINE_MODEL_V2_0"` | Yes (#4 `PATCH`) | Yes |
| `spec.analysisConfig.`<br>`.runtimeIntegrationAnalysisPercentage` | **from:** `10`<br>**to:** `20` | Yes (#4 `PATCH`) | Yes |
| `spec.analysisConfig.`<br>`.uploadConversationAnalysisPercentage` | **from:** `20`<br>**to:** `30` | Yes (#4 `PATCH`) | Yes |
| `spec.conversationTTL` | **from:** `"86400s"`<br>**to:** `"172800s"` | Yes (#4 `PATCH`) | Yes |
| `spec.languageCode` | **from:** `"en-US"`<br>**to:** `"en-GB"` | Yes (#4 `PATCH`) | Yes |
| `spec.pubsubNotificationSettings.`<br>`.create-conversation` | **from:** `"projects/${projectId}/topics/test-topic"`<br>**to:** `"projects/${projectId}/topics/test-topic-2"` | Yes (#4 `PATCH`) | Yes |
| `spec.redactionConfig.`<br>`.deidentifyTemplateRef` | **from:** `"projects/${projectId}/deidentifyTemplates/dummy"`<br>**to:** `"projects/${projectId}/deidentifyTemplates/dummy-2"` | Yes (#4 `PATCH`) | Yes |
| `spec.redactionConfig.`<br>`.inspectTemplateRef` | **from:** `"projects/${projectId}/locations/us-central1/inspectTemplates...`<br>**to:** `"projects/${projectId}/locations/us-central1/inspectTemplates...` | Yes (#4 `PATCH`) | Yes |
| `spec.speechConfig.`<br>`.speechRecognizerRef` | **from:** `"projects/${projectId}/locations/us-central1/recognizers/dummy"`<br>**to:** `"projects/${projectId}/locations/us-central1/recognizers/dumm...` | Yes (#4 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../locations/us-central1/settings` | Pre-create read |
| 2 | `CREATE` | `PATCH` `200` | `.../locations/us-central1/settings` | Created resource |
| 3 | `UPDATE` | `GET` `200` | `.../locations/us-central1/settings` | Pre-update read |
| 4 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/settings` | updateMask: analysisConfig, conversationTtl, languageCode, pubsubNotificationSettings, redactionConfig, speechConfig |
| 5 | `DELETE` | `GET` `200` | `.../locations/us-central1/settings` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 14/14 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_ccinsightssetting-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
