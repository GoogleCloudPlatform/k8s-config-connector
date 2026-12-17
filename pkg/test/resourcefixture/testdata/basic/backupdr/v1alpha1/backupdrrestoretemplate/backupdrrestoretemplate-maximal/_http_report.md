# HTTP Lifecycle Report: `backupdrrestoretemplate-maximal`

- **Primary Resource:** `BackupDRRestoreTemplate` (`backupdr.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `backupdrrestoretemplate-maximal-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:a9cac1d77d84d927`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A maximal test restore template"`<br>**to:** `"Updated maximal test restore template"` | Yes (#5 `PATCH`) | Yes |
| `spec.labels.test-label` | **from:** `"label-${uniqueId}"`<br>**to:** `"updated-label-${uniqueId}"` | Yes (#5 `PATCH`) | Yes |
| `spec.restoreProperties.resource.`<br>`.description` | **from:** `"Compute instance restored from template"`<br>**to:** `"Updated compute instance restored from template"` | Yes (#5 `PATCH`) | Yes |
| `spec.restoreProperties.resource.`<br>`.name` | **from:** `"test-vm-{EXECUTION_ID}"`<br>**to:** `"test-vm-updated-{EXECUTION_ID}"` | Yes (#5 `PATCH`) | Yes |
| `spec.restoreProperties.zone` | **from:** `"us-central1-a"`<br>**to:** `"us-central1-b"` | Yes (#5 `PATCH`) | Yes |
| `metadata.labels.test-label` | **from:** `"label-${uniqueId}"`<br>**to:** `"updated-label-${uniqueId}"` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `404` | `.../locations/us-central1/restoreTemplates/`<br>`backupdrrestoretemplate-maximal-${uniqueId}` | Pre-create existence check |
| 2 | `CREATE` | `POST` `200` | `.../locations/us-central1/`<br>`restoreTemplates`<br>`?restoreTemplateId=backupdrrestoretemplate-maximal-${uniqueId}` | LRO: create -> done (#3)<br>Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/us-central1/restoreTemplates/`<br>`backupdrrestoretemplate-maximal-${uniqueId}` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/restoreTemplates/`<br>`backupdrrestoretemplate-maximal-${uniqueId}` | LRO: update -> done (#6)<br>updateMask: description, labels, restoreProperties |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-central1/restoreTemplates/`<br>`backupdrrestoretemplate-maximal-${uniqueId}` | Pre-delete read |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/restoreTemplates/`<br>`backupdrrestoretemplate-maximal-${uniqueId}` | LRO: delete -> done (#9)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_backupdrrestoretemplate-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
