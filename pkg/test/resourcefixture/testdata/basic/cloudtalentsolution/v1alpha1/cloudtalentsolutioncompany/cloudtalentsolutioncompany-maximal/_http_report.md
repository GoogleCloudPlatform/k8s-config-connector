# HTTP Lifecycle Report: `cloudtalentsolutioncompany-maximal`

- **Primary Resource:** `CloudTalentSolutionCompany` (`cloudtalentsolution.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `ctsco-max-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 3 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:430417d3bb174e4b`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.careerSiteURI` | **from:** `"https://example.com/careers"`<br>**to:** `"https://example-updated.com/careers"` | Yes (#5 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Maximal Test Company"`<br>**to:** `"Maximal Test Company Updated"` | Yes (#5 `PATCH`) | Yes |
| `spec.eeoText` | **from:** `"Equal Opportunity Employer"`<br>**to:** `"Updated Equal Opportunity Employer"` | Yes (#5 `PATCH`) | Yes |
| `spec.headquartersAddress` | **from:** `"1600 Amphitheatre Parkway, Mountain View, CA 94043"`<br>**to:** `"111 8th Avenue, New York, NY 10011"` | Yes (#5 `PATCH`) | Yes |
| `spec.hiringAgency` | **from:** `true`<br>**to:** `false` | Yes (#5 `PATCH`) | Yes |
| `spec.imageURI` | **from:** `"https://example.com/logo.png"`<br>**to:** `"https://example-updated.com/logo.png"` | Yes (#5 `PATCH`) | Yes |
| `spec.`<br>`.keywordSearchableJobCustomAttributes` | **from:** `["attribute1", "attribute2"]`<br>**to:** `["attribute1", "attribute2", "attribute3"]` | Yes (#5 `PATCH`) | Yes |
| `spec.size` | **from:** `"SMALL"`<br>**to:** `"MEDIUM"` | Yes (#5 `PATCH`) | Yes |
| `spec.websiteURI` | **from:** `"https://example.com"`<br>**to:** `"https://example-updated.com"` | Yes (#5 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `CloudTalentSolutionTenant` | 3 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 2 | `CREATE` | `GET` `404` | `.../tenants/3a1b0ed4-dc2b-4f16-831b-e600bfdb4eb0/companies/`<br>`ctsco-max-${uniqueId}` | Pre-create existence check |
| 3 | `CREATE` | `POST` `200` | `.../tenants/3a1b0ed4-dc2b-4f16-831b-e600bfdb4eb0/`<br>`companies` | Created resource |
| 4 | `UPDATE` | `GET` `200` | `.../tenants/3a1b0ed4-dc2b-4f16-831b-e600bfdb4eb0/companies/`<br>`8b64177d-9baf-49fb-a2f4-b085bf078b78` | Pre-update read |
| 5 | `UPDATE` | `PATCH` `200` | `.../tenants/3a1b0ed4-dc2b-4f16-831b-e600bfdb4eb0/companies/`<br>`8b64177d-9baf-49fb-a2f4-b085bf078b78` | updateMask: careerSiteUri, displayName, eeoText, headquartersAddress, hiringAgency, imageUri, keywordSearchableJobCustomAttributes, size, websiteUri |
| 6 | `DELETE` | `GET` `200` | `.../tenants/3a1b0ed4-dc2b-4f16-831b-e600bfdb4eb0/companies/`<br>`8b64177d-9baf-49fb-a2f4-b085bf078b78` | Pre-delete read |
| 7 | `DELETE` | `DELETE` `200` | `.../tenants/3a1b0ed4-dc2b-4f16-831b-e600bfdb4eb0/companies/`<br>`8b64177d-9baf-49fb-a2f4-b085bf078b78` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 9/9 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_cloudtalentsolutioncompany-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
