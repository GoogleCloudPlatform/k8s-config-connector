# HTTP Lifecycle Report: `privatecacertificateauthority`

- **Primary Resource:** `PrivateCACertificateAuthority` (`privateca.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `privatecacertificateauthority-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:9fe7bf074d106f1a`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.resourceID` | **from:** *(unset)*<br>**to:** `"privatecacertificateauthority-${uniqueId}"` | N/A (KCC client-side policy) | Yes |
| `metadata.labels.label-one` | **from:** *(unset)*<br>**to:** `"value-one"` | Yes (#9 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `PrivateCACAPool` | 4 | `CREATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 5 | `CREATE` | `GET` `404` | `.../locations/us-central1/caPools/privatecacapool-${uniqueId}/certificateAuthorities/`<br>`privatecacertificateauthority-${uniqueId}` | Pre-create existence check |
| 6 | `CREATE` | `POST` `200` | `.../locations/us-central1/caPools/privatecacapool-${uniqueId}/`<br>`certificateAuthorities`<br>`?certificateAuthorityId=privatecacertificateauthority-${uniqueId}` | LRO: create -> done (#7)<br>Created resource |
| 8 | `CREATE` | `GET` `200` | `.../locations/us-central1/caPools/privatecacapool-${uniqueId}/certificateAuthorities/`<br>`privatecacertificateauthority-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 9 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/caPools/privatecacapool-${uniqueId}/certificateAuthorities/`<br>`privatecacertificateauthority-${uniqueId}` | LRO: update -> done (#10)<br>updateMask: labels |
| 11 | `UPDATE` | `GET` `200` | `.../locations/us-central1/caPools/privatecacapool-${uniqueId}/certificateAuthorities/`<br>`privatecacertificateauthority-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 12 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/caPools/privatecacapool-${uniqueId}/certificateAuthorities/`<br>`privatecacertificateauthority-${uniqueId}`<br>`?ignoreActiveCertificates=true` | LRO: delete -> done (#13)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_privatecacertificateauthority.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
