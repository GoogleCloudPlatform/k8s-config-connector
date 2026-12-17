# HTTP Lifecycle Report: `certificatemanagercertificatemapentry`

- **Primary Resource:** `CertificateManagerCertificateMapEntry` (`certificatemanager.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `certificatemanagercertificatemapentry-${uniqueId} (resourceID: certificatemanagercertificatemapentry${uniqueId})`
- **Source Log:** `_http.log` (23 total HTTP entries, 14 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:832fe2f10b25a8fb`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"sample certificate map entry"`<br>**to:** `"updated certificate map entry"` | Yes (#13 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `CertificateManagerCertificate` | 7 | `CREATE`, `DELETE` |
| `CertificateManagerCertificateMap` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 9 | `CREATE` | `GET` `404` | `.../locations/global/certificateMaps/certificatemanagercertificatemap${uniqueId}/certificateMapEntries/`<br>`certificatemanagercertificatemapentry${uniqueId}` | Pre-create existence check |
| 10 | `CREATE` | `POST` `200` | `.../locations/global/certificateMaps/certificatemanagercertificatemap${uniqueId}/`<br>`certificateMapEntries`<br>`?certificateMapEntryId=certificatemanagercertificatemapentry${uniqueId}` | LRO: create -> done (#11)<br>Created resource |
| 12 | `UPDATE` | `GET` `200` | `.../locations/global/certificateMaps/certificatemanagercertificatemap${uniqueId}/certificateMapEntries/`<br>`certificatemanagercertificatemapentry${uniqueId}` | Pre-update read |
| 13 | `UPDATE` | `PATCH` `200` | `.../locations/global/certificateMaps/certificatemanagercertificatemap${uniqueId}/certificateMapEntries/`<br>`certificatemanagercertificatemapentry${uniqueId}` | LRO: update -> done (#14)<br>updateMask: description |
| 15 | `UPDATE` | `GET` `200` | `.../locations/global/certificateMaps/certificatemanagercertificatemap${uniqueId}/certificateMapEntries/`<br>`certificatemanagercertificatemapentry${uniqueId}` | Post-update read (matches `update.yaml`) |
| 16 | `DELETE` | `DELETE` `200` | `.../locations/global/certificateMaps/certificatemanagercertificatemap${uniqueId}/certificateMapEntries/`<br>`certificatemanagercertificatemapentry${uniqueId}` | LRO: delete -> done (#17)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 1/1 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_certificatemanagercertificatemapentry.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
