# HTTP Lifecycle Report: `artifactregistryrule-maximal`

- **Primary Resource:** `ArtifactRegistryRule` (`artifactregistry.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `arrule-max-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:126f9ad2db8c1797`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.action` | **from:** `"ALLOW"`<br>**to:** `"DENY"` | Yes (#8 `PATCH`) | Yes |
| `spec.condition.description` | **from:** `"Allow downloads for staging tag"`<br>**to:** `"Deny downloads for prod tag"` | Yes (#8 `PATCH`) | Yes |
| `spec.condition.expression` | **from:** `"pkg.version.tag == 'staging'"`<br>**to:** `"pkg.version.tag == 'prod'"` | Yes (#8 `PATCH`) | Yes |
| `spec.condition.location` | **from:** `"rule-condition"`<br>**to:** `"rule-condition-updated"` | Yes (#8 `PATCH`) | Yes |
| `spec.condition.title` | **from:** `"Staging rule"`<br>**to:** `"Prod rule"` | Yes (#8 `PATCH`) | Yes |
| `spec.packageID` | **from:** `"my-package"`<br>**to:** `"my-package-2"` | Yes (#8 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ArtifactRegistryRepository` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `.../locations/us-central1/repositories/arrepository-${uniqueId}/rules/`<br>`arrule-max-${uniqueId}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `.../locations/us-central1/repositories/arrepository-${uniqueId}/`<br>`rules`<br>`?ruleId=arrule-max-${uniqueId}` | Created resource |
| 7 | `CREATE` | `GET` `200` | `.../locations/us-central1/repositories/arrepository-${uniqueId}/rules/`<br>`arrule-max-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 8 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/repositories/arrepository-${uniqueId}/rules/`<br>`arrule-max-${uniqueId}` | updateMask: action, condition, packageId |
| 9 | `UPDATE` | `GET` `200` | `.../locations/us-central1/repositories/arrepository-${uniqueId}/rules/`<br>`arrule-max-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 10 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/repositories/arrepository-${uniqueId}/rules/`<br>`arrule-max-${uniqueId}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 6/6 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_artifactregistryrule-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
