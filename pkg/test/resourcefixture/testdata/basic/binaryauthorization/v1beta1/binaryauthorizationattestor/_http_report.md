# HTTP Lifecycle Report: `binaryauthorizationattestor`

- **Primary Resource:** `BinaryAuthorizationAttestor` (`binaryauthorization.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `binaryauthorizationattestor-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 6 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:09a64114d2a276f2`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.description` | **from:** `"A basic binary authorization attestor."`<br>**to:** `"An updated binary authorization attestor."` | Yes (#7 `PUT`) | Yes |
| `spec.userOwnedDrydockNote.`<br>`.publicKeys` | **from:** *(unset)*<br>**to:** `[{"comment": "A sample key", "pkixPublicKey": {"publicKeyPem"...` | Yes (#7 `PUT`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ContainerAnalysisNote` | 6 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 4 | `CREATE` | `GET` `404` | `.../attestors/`<br>`binaryauthorizationattestor-${uniqueId}` | Pre-create existence check |
| 5 | `CREATE` | `POST` `200` | `.../attestors`<br>`?attestorId=binaryauthorizationattestor-${uniqueId}` | Created resource |
| 6 | `CREATE` | `GET` `200` | `.../attestors/`<br>`binaryauthorizationattestor-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 7 | `UPDATE` | `PUT` `200` | `.../attestors/`<br>`binaryauthorizationattestor-${uniqueId}` | Updated resource (`PUT`) |
| 8 | `UPDATE` | `GET` `200` | `.../attestors/`<br>`binaryauthorizationattestor-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 9 | `DELETE` | `DELETE` `200` | `.../attestors/`<br>`binaryauthorizationattestor-${uniqueId}` | Deleted resource |
| 10 | `DELETE` | `GET` `404` | `.../attestors/`<br>`binaryauthorizationattestor-${uniqueId}` | Post-delete 404 confirmation |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`PUT`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_binaryauthorizationattestor.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
