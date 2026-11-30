# HTTP Lifecycle Report: `securitycentereventthreatdetectioncustommodule-maximal`

- **Primary Resource:** `SecuritycenterEventThreatDetectionCustomModule` (`securitycenter.cnrm.cloud.google.com/v1alpha1`)
- **Resource Name:** `scetdcm-max-${uniqueId}`
- **Source Log:** `_http.log` (5 total HTTP entries, 0 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:f6ddd864f5d5adaa`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.config.ips` | **from:** `["1.2.3.4", "5.6.7.8"]`<br>**to:** `["1.2.3.4"]` | Yes (#3 `PATCH`) | Yes |
| `spec.config.metadata.description` | **from:** `"My custom configurable bad IP module"`<br>**to:** `"My updated custom configurable bad IP module"` | Yes (#3 `PATCH`) | Yes |
| `spec.config.metadata.severity` | **from:** `"MEDIUM"`<br>**to:** `"HIGH"` | Yes (#3 `PATCH`) | Yes |
| `spec.description` | **from:** `"A custom module for Event Threat Detection"`<br>**to:** `"An updated custom module for Event Threat Detection"` | Yes (#3 `PATCH`) | Yes |
| `spec.displayName` | **from:** `"Maximal Event Threat Detection Custom Module"`<br>**to:** `"Updated Maximal Event Threat Detection Custom Module"` | Yes (#3 `PATCH`) | Yes |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 1 | `CREATE` | `POST` `200` | `.../eventThreatDetectionSettings/`<br>`customModules` | Created resource |
| 2 | `UPDATE` | `GET` `200` | `.../eventThreatDetectionSettings/customModules/`<br>`4566789448691985895` | Pre-update read |
| 3 | `UPDATE` | `PATCH` `200` | `.../eventThreatDetectionSettings/customModules/`<br>`4566789448691985895` | updateMask: config, description, displayName |
| 4 | `DELETE` | `GET` `200` | `.../eventThreatDetectionSettings/customModules/`<br>`4566789448691985895` | Pre-delete read |
| 5 | `DELETE` | `DELETE` `200` | `.../eventThreatDetectionSettings/customModules/`<br>`4566789448691985895` | Deleted resource |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 5/5 mutated fields from `update.yaml` sent in `UPDATE` phase (`PATCH` with `updateMask`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_securitycentereventthreatdetectioncustommodule-maximal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
