# HTTP Lifecycle Report: `ccinsightsqaquestion-maximal`

- **Primary Resource:** `CCInsightsQaQuestion` (`contactcenterinsights.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `qaquestion-max-${uniqueId}`
- **Source Log:** `_http.log` (19 total HTTP entries, 10 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9bb17532f22e705c`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.abbreviation` | **from:** `"greeting-qa"`<br>**to:** `"greeting-qa-updated"` | Yes (#13 `PATCH`) | Yes |
| `spec.answerChoices` | **from:** `[{"key": "excellent", "score": 1, "strValue": "excellent"}, {...`<br>**to:** `[{"key": "excellent", "score": 1, "strValue": "excellent"}, {...` | Yes (#13 `PATCH`) | Yes |
| `spec.answerInstructions` | **from:** `"Listen to the first 30 seconds of the call for a standard gr...`<br>**to:** `"Listen carefully to the first 60 seconds of the call."` | Yes (#13 `PATCH`) | Yes |
| `spec.order` | **from:** `1`<br>**to:** `2` | Yes (#13 `PATCH`) | Yes |
| `spec.questionBody` | **from:** `"Did the agent greet the customer and offer assistance?"`<br>**to:** `"Did the agent warmly greet the customer and offer prompt ass...` | Yes (#13 `PATCH`) | Yes |
| `spec.tags` | **from:** `["BUSINESS"]`<br>**to:** `["BUSINESS", "COMPLIANCE"]` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `CCInsightsQAScorecard` | 5 | `CREATE`, `DELETE` |
| `CCInsightsQAScorecardRevision` | 5 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/`<br>`revisions` | Pre-create read |
| 6 | `CREATE` | `POST` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/revisions/`<br>`${scorecardRevisionId}:tuneQaScorecardRevision` | LRO: create -> done (#7)<br>Created resource |
| 9 | `CREATE` | `GET` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/`<br>`revisions` | Post-create read (matches `create.yaml`) |
| 11 | `CREATE` | `POST` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/revisions/rev-max-${uniqueId}/`<br>`qaQuestions` | Composite create follow-up (`POST`) |
| 12 | `UPDATE` | `GET` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/revisions/rev-max-${uniqueId}/qaQuestions/`<br>`${qaQuestionId}` | Pre-update read |
| 13 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/revisions/rev-max-${uniqueId}/qaQuestions/`<br>`${qaQuestionId}` | updateMask: abbreviation, answerChoices, answerInstructions, order, questionBody, tags |
| 14 | `DELETE` | `GET` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/revisions/rev-max-${uniqueId}/qaQuestions/`<br>`${qaQuestionId}` | Pre-delete read |
| 15 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/qaScorecards/scorecard-max-${uniqueId}/revisions/rev-max-${uniqueId}/qaQuestions/`<br>`${qaQuestionId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_ccinsightsqaquestion-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
