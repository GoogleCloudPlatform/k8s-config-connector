# HTTP Lifecycle Report: `iampolicybinding-minimal`

- **Primary Resource:** `IAMPolicyBinding` (`iam.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `iampolicybinding-mini-${uniqueId}`
- **Source Log:** `_http.log` (13 total HTTP entries, 4 dependency entries)
- **Validation Status:** FAIL (3/7 checks passed)
- **Integrity Hash:** `sha256:ee2045f698e07835`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.displayName` | **from:** *(unset)*<br>**to:** `"Updated Display Name ${uniqueId}"` | No (0 Update RPCs) | No (mismatch) |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMPrincipalAccessBoundaryPolicy` | 4 | `CREATE`, `UPDATE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Pre-create existence check |
| 4 | `CREATE` | `POST` `403` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-mini-${uniqueId}` | Created resource |
| 6 | `CREATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Post-create eventual-consistency poll |
| 7 | `CREATE` | `POST` `403` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-mini-${uniqueId}` | Composite create follow-up (`POST`) |
| 8 | `UPDATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Pre-update read |
| 9 | `UPDATE` | `POST` `403` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-mini-${uniqueId}` | Updated resource (`POST`) |
| 10 | `UPDATE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 12 | `UPDATE` | `POST` `403` | `.../locations/global/policyBindings`<br>`?policyBindingId=iampolicybinding-mini-${uniqueId}` | Updated resource (`POST`) |
| 13 | `DELETE` | `GET` `404` | `.../locations/global/policyBindings/`<br>`iampolicybinding-mini-${uniqueId}` | Post-delete 404 confirmation |

## 3. Automated Validation Checks

- [ ] **V1 (Create):** Creation RPC #4 (`POST`) returned non-2xx status `403 Forbidden`.
  - `<hint_for_agent>`: Inspect the failed CREATE request payload and GCP error response in _http.log.
- [ ] **V2 (Update):** 0 mutation RPCs occurred in `UPDATE` phase despite 1 modified field(s) in `update.yaml` (spec.displayName).
  - `<hint_for_agent>`: SILENT UPDATE NO-OP DETECTED: `update.yaml` modified spec.displayName, but the controller made zero mutation RPCs (`PATCH`/`PUT`/`POST`) during the UPDATE phase. Check the controller's Update() diff detection and updateMask construction.
- [ ] **V3 (End-State):** 0/1 updated fields verified in final GCP state; mismatch on: `spec.displayName`.
  - `<hint_for_agent>`: END-STATE MISMATCH: After the UPDATE phase, the final GCP resource state did not reflect the updated value for `spec.displayName`. Check if the GCP API ignored the field (e.g. missing from updateMask) or if MockGCP/RealGCP response normalization stripped it.
- [ ] **V4 (Delete):** No `DELETE` RPC recorded for primary resource in `DELETE` phase.
  - `<hint_for_agent>`: MISSING DELETE RPC: The primary resource was not deleted in _http.log. Ensure DeleteResources() ran and the DELETE stanza was not truncated or hand-deleted.
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
