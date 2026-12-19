# HTTP Lifecycle Report: `cloudstoragejobtrigger`

- **Primary Resource:** `DLPJobTrigger` (`dlp.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `dlpjobtrigger-${uniqueId}`
- **Source Log:** `_http.log` (18 total HTTP entries, 13 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:4134cfa72c37f8f5`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A sample job trigger using cloud storage"`<br>**to:** `"An updated sample job trigger using cloud storage"` | Yes (#11 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"sample-trigger"`<br>**to:** `"new-sample-trigger"` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.actions` | **from:** `[{"saveFindings": {"outputConfig": {"storagePath": {"path": "...`<br>**to:** `[{"saveFindings": {"outputConfig": {"storagePath": {"path": "...` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.excludeInfoTypes` | **from:** `true`<br>**to:** `false` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.includeQuote` | **from:** `true`<br>**to:** `false` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.infoTypes` | **from:** `[{"name": "AGE"}]`<br>**to:** `[{"name": "DATE"}]` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.limits.maxFindingsPerInfoType` | **from:** `[{"infoType": {"name": "AGE", "version": "1"}, "maxFindings":...`<br>**to:** `[{"infoType": {"name": "DATE", "version": "2"}, "maxFindings"...` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.limits.maxFindingsPerItem` | **from:** `3`<br>**to:** `4` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.limits.maxFindingsPerRequest` | **from:** `3`<br>**to:** `4` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.minLikelihood` | **from:** `"UNLIKELY"`<br>**to:** `"VERY_UNLIKELY"` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.inspectConfig.`<br>`.ruleSet` | **from:** `[{"infoTypes": [{"name": "AGE", "version": "1"}], "rules": [{...`<br>**to:** `[{"infoTypes": [{"name": "DATE", "version": "2"}], "rules": [...` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.`<br>`.inspectTemplateRef` | **from:** `"fake"`<br>**to:** `"new-fake"` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.cloudStorageOptions.`<br>`.bytesLimitPerFile` | **from:** `1`<br>**to:** `2` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.cloudStorageOptions.fileSet.url` | **from:** `"gs://dlpjobtrigger-dep-${uniqueId}/scan-*"`<br>**to:** `"gs://dlpjobtrigger-dep-${uniqueId}/dictionary-*"` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.cloudStorageOptions.fileTypes` | **from:** `["BINARY_FILE", "TEXT_FILE"]`<br>**to:** `["BINARY_FILE", "PDF"]` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.cloudStorageOptions.`<br>`.filesLimitPercent` | **from:** `50`<br>**to:** `66` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.cloudStorageOptions.`<br>`.sampleMethod` | **from:** `"TOP"`<br>**to:** `"RANDOM_START"` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.timespanConfig.`<br>`.enableAutoPopulationOfTimespanConfig` | **from:** `true`<br>**to:** `false` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.timespanConfig.endTime` | **from:** `"2018-01-15T01:30:15.010Z"`<br>**to:** `"2019-01-15T01:30:15.010Z"` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.timespanConfig.startTime` | **from:** `"2017-01-15T01:30:15.010Z"`<br>**to:** `"2016-01-15T01:30:15.010Z"` | Yes (#11 `PATCH`) | Yes |
| `spec.inspectJob.storageConfig.`<br>`.timespanConfig.timestampField.`<br>`.name` | **from:** `"sample-field"`<br>**to:** `"new-sample-field"` | Yes (#11 `PATCH`) | Yes |
| `spec.triggers` | **from:** `[{"schedule": {"recurrencePeriodDuration": "86400s"}}]`<br>**to:** `[{"schedule": {"recurrencePeriodDuration": "172800s"}}]` | Yes (#11 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `DLPStoredInfoType` | 4 | `CREATE`, `DELETE` |
| `StorageBucket` | 9 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 9 | `CREATE` | `POST` `200` | `.../locations/us-west2/jobTriggers` | Created resource |
| 10 | `CREATE` | `GET` `200` | `.../locations/us-west2/jobTriggers/`<br>`2764379024832074066` | Post-create read (matches `create.yaml`) |
| 11 | `UPDATE` | `PATCH` `200` | `.../locations/us-west2/jobTriggers/`<br>`2764379024832074066` | updateMask: description, displayName, inspectJob, triggers |
| 12 | `UPDATE` | `GET` `200` | `.../locations/us-west2/jobTriggers/`<br>`2764379024832074066` | Post-update read (matches `update.yaml`) |
| 13 | `DELETE` | `DELETE` `200` | `.../locations/us-west2/jobTriggers/`<br>`2764379024832074066` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 22/22 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_cloudstoragejobtrigger.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
