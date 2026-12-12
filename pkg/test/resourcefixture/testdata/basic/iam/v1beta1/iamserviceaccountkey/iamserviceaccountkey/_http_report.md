# HTTP Lifecycle Report: `iamserviceaccountkey`

- **Primary Resource:** `IAMServiceAccountKey` (`iam.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `gsakey-${uniqueId}`
- **Source Log:** `_http.log` (11 total HTTP entries, 7 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:712e4d0d551e6793`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

_No `update.yaml` in this fixture._

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMServiceAccount` | 7 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 6 | `CREATE` | `POST` `200` | `/v1/projects/-/serviceAccounts/gsa-${uniqueId}@${projectId}.iam.gserviceaccount.com/`<br>`keys` | Created resource |
| 7 | `CREATE` | `GET` `404` | `.../serviceAccounts/gsa-${uniqueId}@${projectId}.iam.gserviceaccount.com/keys/`<br>`${serviceAccountKeyID}`<br>`?publicKeyType=TYPE_X509_PEM_FILE` | Post-create eventual-consistency poll |
| 8 | `CREATE` | `GET` `200` | `.../serviceAccounts/gsa-${uniqueId}@${projectId}.iam.gserviceaccount.com/keys/`<br>`${serviceAccountKeyID}`<br>`?publicKeyType=TYPE_X509_PEM_FILE` | Post-create read (matches `create.yaml`) |
| 9 | `DELETE` | `DELETE` `200` | `.../serviceAccounts/gsa-${uniqueId}@${projectId}.iam.gserviceaccount.com/keys/`<br>`${serviceAccountKeyID}` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** N/A (no `update.yaml` in fixture).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_iamserviceaccountkey.golden.yaml` match `create.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
