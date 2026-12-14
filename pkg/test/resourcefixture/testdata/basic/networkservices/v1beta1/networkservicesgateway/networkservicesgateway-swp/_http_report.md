# HTTP Lifecycle Report: `networkservicesgateway-swp`

- **Primary Resource:** `NetworkServicesGateway` (`networkservices.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `networkservicesgateway-swp-${uniqueId}`
- **Source Log:** `_http.log` (191 total HTTP entries, 149 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:30476768cf8a8b60`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.certificateRefs` | **from:** `[{"name": "cert-1-${uniqueId}"}]`<br>**to:** `[{"name": "cert-2-${uniqueId}"}]` | Yes (#110 `PATCH`) | Yes |
| `spec.description` | **from:** `"Secure Web Proxy Gateway"`<br>**to:** `"Updated Secure Web Proxy Gateway"` | Yes (#110 `PATCH`) | Yes |
| `spec.gatewaySecurityPolicyRef` | **from:** `"policy-1-${uniqueId}"`<br>**to:** `"policy-2-${uniqueId}"` | Yes (#110 `PATCH`) | Yes |
| `metadata.labels.updated` | **from:** *(unset)*<br>**to:** `"true"` | Yes (#110 `PATCH`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `CertificateManagerCertificate` | 14 | `CREATE`, `DELETE` |
| `ComputeNetwork` | 92 | `CREATE`, `DELETE` |
| `ComputeSubnetwork` | 31 | `CREATE`, `DELETE` |
| `NetworkSecurityGatewaySecurityPolicy` | 12 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 49 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Pre-create existence check |
| 50 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#51)<br>Created resource |
| 52 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 53 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#54)<br>Composite create follow-up (`POST`) |
| 55 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 56 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#57)<br>Composite create follow-up (`POST`) |
| 58 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 59 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#60)<br>Composite create follow-up (`POST`) |
| 61 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 62 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#63)<br>Composite create follow-up (`POST`) |
| 64 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 65 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#66)<br>Composite create follow-up (`POST`) |
| 71 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 72 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#73)<br>Composite create follow-up (`POST`) |
| 74 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 75 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#76)<br>Composite create follow-up (`POST`) |
| 77 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 78 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#79)<br>Composite create follow-up (`POST`) |
| 84 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 85 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#86)<br>Composite create follow-up (`POST`) |
| 93 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 94 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> error (#95)<br>Composite create follow-up (`POST`) |
| 106 | `CREATE` | `GET` `404` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Post-create eventual-consistency poll |
| 107 | `CREATE` | `POST` `200` | `.../locations/us-central1/gateways`<br>`?gatewayId=networkservicesgateway-swp-${uniqueId}` | LRO: create -> done (#108)<br>Composite create follow-up (`POST`) |
| 109 | `UPDATE` | `GET` `200` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Pre-update read |
| 110 | `UPDATE` | `PATCH` `200` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | LRO: update -> done (#111)<br>updateMask: addresses, certificateUrls, description, gatewaySecurityPolicy, labels |
| 112 | `DELETE` | `GET` `200` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | Pre-delete read |
| 113 | `DELETE` | `DELETE` `200` | `.../locations/us-central1/gateways/`<br>`networkservicesgateway-swp-${uniqueId}` | LRO: delete -> done (#114)<br>Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (12 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 4/4 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_networkservicesgateway-swp.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`, LRO `done: true`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
