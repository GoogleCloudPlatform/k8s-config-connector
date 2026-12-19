# HTTP Lifecycle Report: `apihubstyleguide-minimal`

- **Primary Resource:** `APIHubStyleGuide` (`apihub.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `apihubstyleguide-minimal-${uniqueId}`
- **Source Log:** `_http.log` (10 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:478b8e380ddfaead`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.contents.contents` | **from:** `"ZXh0ZW5kczogW3NwZWN0cmFsOm9hc10K"`<br>**to:** `"ZXh0ZW5kczogW3NwZWN0cmFsOm9hc10KcnVsZXM6CiAgb3BlcmF0aW9uLWRl...` | Yes (#6 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide` | Pre-create read |
| 2 | `CREATE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide:contents` | Pre-create read |
| 3 | `CREATE` | `PATCH` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide` | Pre-update read |
| 5 | `UPDATE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide:contents` | Pre-update read |
| 6 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide` | updateMask: contents |
| 7 | `DELETE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide` | Pre-delete read |
| 8 | `DELETE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide:contents` | Pre-delete read |
| 9 | `DELETE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide` | Pre-delete read |
| 10 | `DELETE` | `GET` `200` | `.../locations/us-central1/plugins/standard-linter/`<br>`styleGuide:contents` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_apihubstyleguide-minimal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
