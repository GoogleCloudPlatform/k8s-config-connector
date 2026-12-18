# HTTP Lifecycle Report: `dialogflowcxenvironment-maximal`

- **Primary Resource:** `DialogflowCXEnvironment` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `dialogflowcxenvironment-maximal-${uniqueId}`
- **Source Log:** `_http.log` (8 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:25b3924c6be76766`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"Initial maximal environment description"`<br>**to:** `"Updated maximal environment description"` | Yes (#5 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"max-env-${uniqueId}"`<br>**to:** `"max-env-upd-${uniqueId}"` | Yes (#5 `PATCH`) | Yes |
| `spec.testCasesConfig.`<br>`.enableContinuousRun` | **from:** `true`<br>**to:** `false` | Yes (#5 `PATCH`) | Yes |
| `spec.testCasesConfig.`<br>`.enablePredeploymentRun` | **from:** `true`<br>**to:** `false` | Yes (#5 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/`<br>`environments` | LRO: create -> done (#2)<br>Created resource |
| 3 | `CREATE` | `GET` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/`<br>`environments` | Post-create read (matches `create.yaml`) |
| 4 | `CREATE` | `GET` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/environments/`<br>`40196518-2120-4309-93b3-ade6f666be44` | Post-create read (matches `create.yaml`) |
| 5 | `UPDATE` | `PATCH` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/environments/`<br>`40196518-2120-4309-93b3-ade6f666be44` | LRO: update -> done (#6)<br>updateMask: description, displayName, testCasesConfig |
| 7 | `UPDATE` | `GET` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/environments/`<br>`40196518-2120-4309-93b3-ade6f666be44` | Post-update read (matches `update.yaml`) |
| 8 | `DELETE` | `DELETE` `200` | `.../locations/global/agents/4888fac5-5f1c-401e-a5e2-fe19d1f0bebf/environments/`<br>`40196518-2120-4309-93b3-ade6f666be44` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dialogflowcxenvironment-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
