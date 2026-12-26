# HTTP Lifecycle Report: `oidcworkforcepoolprovider`

- **Primary Resource:** `IAMWorkforcePoolProvider` (`iam.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `iamwfpp-${uniqueId}`
- **Source Log:** `_http.log` (16 total HTTP entries, 8 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:5588134a3c81aa66`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.attributeMapping.google.`<br>`.subject` | **from:** `"assertion.sub"`<br>**to:** `"false"` | Yes (#11 `PATCH`) | Yes |
| `spec.extraAttributesOauth2Client.`<br>`.attributesType` | **from:** `"AZURE_AD_GROUPS_MAIL"`<br>**to:** `"AZURE_AD_GROUPS_ID"` | Yes (#11 `PATCH`) | Yes |
| `spec.extraAttributesOauth2Client.`<br>`.clientSecret.value.plainText.`<br>`.value` | **from:** `"extra-client-secret"`<br>**to:** `"extra-client-secret-updated"` | Yes (#11 `PATCH`) | Yes |
| `spec.extraAttributesOauth2Client.`<br>`.queryParameters.filter` | **from:** `"startswith(displayName, 'test')"`<br>**to:** `"startswith(displayName, 'updated')"` | Yes (#11 `PATCH`) | Yes |
| `spec.oidc.clientId` | **from:** `"client-id"`<br>**to:** `"new-client-id"` | Yes (#11 `PATCH`) | Yes |
| `spec.oidc.clientSecret.value.`<br>`.plainText.value` | **from:** `"client-secret"`<br>**to:** `"new-client-secret"` | Yes (#11 `PATCH`) | Yes |
| `spec.oidc.jwksJson` | **from:** `"{\"keys\":[{\"kty\":\"RSA\",\"alg\":\"RS256\",\"use\":\"sig\...`<br>**to:** `"{\"keys\":[{\"kty\":\"RSA\",\"alg\":\"RS256\",\"use\":\"sig\...` | Yes (#11 `PATCH`) | Yes |
| `spec.oidc.webSsoConfig.`<br>`.additionalScopes` | **from:** `["groups", "photos"]`<br>**to:** `["roles"]` | Yes (#11 `PATCH`) | Yes |
| `spec.oidc.webSsoConfig.`<br>`.assertionClaimsBehavior` | **from:** `"MERGE_USER_INFO_OVER_ID_TOKEN_CLAIMS"`<br>**to:** `"ONLY_ID_TOKEN_CLAIMS"` | Yes (#11 `PATCH`) | Yes |
| `spec.oidc.webSsoConfig.`<br>`.responseType` | **from:** `"CODE"`<br>**to:** `"ID_TOKEN"` | Yes (#11 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `IAMWorkforcePool` | 8 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 7 | `CREATE` | `GET` `404` | `.../locations/global/workforcePools/iamworkforcepool-${uniqueId}/providers/`<br>`iamwfpp-${uniqueId}` | Pre-create existence check |
| 8 | `CREATE` | `POST` `200` | `.../locations/global/workforcePools/iamworkforcepool-${uniqueId}/`<br>`providers`<br>`?workforcePoolProviderId=iamwfpp-${uniqueId}` | LRO: create -> done (#9)<br>Created resource |
| 10 | `CREATE` | `GET` `200` | `.../locations/global/workforcePools/iamworkforcepool-${uniqueId}/providers/`<br>`iamwfpp-${uniqueId}` | Post-create read (matches `create.yaml`) |
| 11 | `UPDATE` | `PATCH` `200` | `.../locations/global/workforcePools/iamworkforcepool-${uniqueId}/providers/`<br>`iamwfpp-${uniqueId}` | LRO: update -> done (#12)<br>updateMask: attributeMapping, extraAttributesOauth2Client.attributesType, extraAttributesOauth2Client.queryParameters.filter, oidc.clientId, oidc.clientSecret.value.plainText, oidc.jwksJson, oidc.webSsoConfig.additionalScopes, oidc.webSsoConfig.assertionClaimsBehavior, oidc.webSsoConfig.responseType |
| 13 | `UPDATE` | `GET` `200` | `.../locations/global/workforcePools/iamworkforcepool-${uniqueId}/providers/`<br>`iamwfpp-${uniqueId}` | Post-update read (matches `update.yaml`) |
| 14 | `DELETE` | `DELETE` `200` | `.../locations/global/workforcePools/iamworkforcepool-${uniqueId}/providers/`<br>`iamwfpp-${uniqueId}` | LRO: delete -> pending (sync)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 10/10 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_oidcworkforcepoolprovider.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
