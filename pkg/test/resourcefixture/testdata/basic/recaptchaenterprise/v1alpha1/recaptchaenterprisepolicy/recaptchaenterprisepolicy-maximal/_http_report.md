# HTTP Lifecycle Report: `recaptchaenterprisepolicy-maximal`

- **Primary Resource:** `ReCAPTCHAEnterprisePolicy` (`recaptchaenterprise.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `recaptchaenterprisepolicy-${uniqueId}`
- **Source Log:** `_http.log` (9 total HTTP entries, 4 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:6ad87718a05399b1`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.challengeRuleGroups` | **from:** `[{"actions": ["login"], "challengeRules": [{"challenge": {"di...`<br>**to:** `[{"actions": ["*"], "challengeRules": [{"challenge": {"diffic...` | Yes (#6 `GRPC`) | Yes |
| `spec.clientSettings.`<br>`.allowAllDomains` | **from:** `true`<br>**to:** `false` | Yes (#6 `GRPC`) | Yes |
| `spec.clientSettings.`<br>`.allowedDomains` | **from:** `["example.com"]`<br>**to:** `["example.org", "test.example.org"]` | Yes (#6 `GRPC`) | Yes |
| `spec.clientSettings.`<br>`.protectedEndpointGroup.`<br>`.protectedEndpoints` | **from:** `[{"action": "login", "path": "/login"}]`<br>**to:** `[{"action": "checkout", "path": "/api/checkout"}]` | Yes (#6 `GRPC`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `RecaptchaEnterpriseKey` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 3 | `CREATE` | `GRPC` `200` | `/google.cloud.recaptchaenterprise.v1.RecaptchaEnterpriseService/`<br>`GetPolicy` | Pre-create read |
| 4 | `CREATE` | `GRPC` `200` | `/google.cloud.recaptchaenterprise.v1.RecaptchaEnterpriseService/`<br>`UpdatePolicy` | Created resource |
| 5 | `UPDATE` | `GRPC` `200` | `/google.cloud.recaptchaenterprise.v1.RecaptchaEnterpriseService/`<br>`GetPolicy` | Pre-update read |
| 6 | `UPDATE` | `GRPC` `200` | `/google.cloud.recaptchaenterprise.v1.RecaptchaEnterpriseService/`<br>`UpdatePolicy` | updateMask: challengeRuleGroups, clientSettings |
| 7 | `DELETE` | `GRPC` `200` | `/google.cloud.recaptchaenterprise.v1.RecaptchaEnterpriseService/`<br>`GetPolicy` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`GRPC` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_recaptchaenterprisepolicy-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** No `DELETE` RPC required (resource is non-deletable or configured with abandon deletion policy).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
