# HTTP Lifecycle Report: `dnsrecordsetroutingprimarybackupexternal`

- **Primary Resource:** `DNSRecordSet` (`dns.cnrm.cloud.google.com/v1beta1`)
- **Resource Name:** `dnsrecordset-${uniqueId}`
- **Source Log:** `_http.log` (25 total HTTP entries, 11 dependency entries)
- **Validation Status:** PASS (7/7 checks passed)
- **Integrity Hash:** `sha256:dd7a72d43d8f8e88`

## 1. Spec Diff (`create.yaml` -> `update.yaml`)

| Field | Change (`create` -> `update`) | Sent in Update? | Final GCP State |
| :--- | :--- | :--- | :--- |
| `spec.routingPolicy.primaryBackup.`<br>`.backupGeo` | **from:** `[{"healthCheckedTargets": {"externalEndpoints": ["1.1.1.1", "...`<br>**to:** `[{"healthCheckedTargets": {"externalEndpoints": ["1.1.1.1", "...` | Yes (#14 `POST`) | Yes |
| `spec.routingPolicy.primaryBackup.`<br>`.primary.externalEndpoints` | **from:** `["8.8.8.8", "8.8.4.4"]`<br>**to:** `["8.8.8.8", "8.8.4.4", "8.8.8.9"]` | Yes (#14 `POST`) | Yes |

## Dependency Traffic Summary

| Dependency Kind | Total RPCs | Phases |
| :--- | :--- | :--- |
| `ComputeHealthCheck` | 7 | `CREATE`, `DELETE` |
| `DNSManagedZone` | 4 | `CREATE`, `DELETE` |

## 2. Primary Resource RPC Summary

| # | Phase | Method / Status | Endpoint | Details / LRO / Mask |
| :--- | :--- | :--- | :--- | :--- |
| 6 | `CREATE` | `POST` `200` | `.../managedZones` | Created resource |
| 8 | `CREATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/`<br>`rrsets`<br>`?name=cnrm-dns-example-${uniqueId}.com.&type=A` | Post-create read (matches `create.yaml`) |
| 9 | `CREATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/`<br>`rrsets` | Post-create read (matches `create.yaml`) |
| 10 | `CREATE` | `POST` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/`<br>`changes` | Composite create follow-up (`POST`) |
| 11 | `CREATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/changes/`<br>`${changeId}` | Post-create read (matches `create.yaml`) |
| 12 | `CREATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/changes/`<br>`${changeId}` | Post-create read (matches `create.yaml`) |
| 13 | `CREATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/`<br>`rrsets`<br>`?name=cnrm-dns-example-${uniqueId}.com.&type=A` | Post-create read (matches `create.yaml`) |
| 14 | `UPDATE` | `POST` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/`<br>`changes` | Updated resource (`POST`) |
| 15 | `UPDATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/changes/`<br>`${changeId}` | Post-update read (matches `update.yaml`) |
| 16 | `UPDATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/changes/`<br>`${changeId}` | Post-update read (matches `update.yaml`) |
| 17 | `UPDATE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/`<br>`rrsets`<br>`?name=cnrm-dns-example-${uniqueId}.com.&type=A` | Post-update read (matches `update.yaml`) |
| 18 | `DELETE` | `POST` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/`<br>`changes` | Deleted resource |
| 19 | `DELETE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/changes/`<br>`${changeId}` | Pre-delete read |
| 20 | `DELETE` | `GET` `200` | `.../managedZones/dnsmanagedzone-${uniqueId}/changes/`<br>`${changeId}` | Pre-delete read |

## 3. Automated Validation Checks

- [x] **V1 (Create):** Primary resource created via composite create (2 mutation RPCs) and post-create state matches `create.yaml`.
- [x] **V2 (Update):** 2/2 mutated fields from `update.yaml` sent in `UPDATE` phase (`POST`).
- [x] **V3 (End-State):** Final GCP response and `_generated_object_dnsrecordsetroutingprimarybackupexternal.golden.yaml` match `update.yaml`.
- [x] **V4 (Delete):** Primary resource deleted cleanly (`200 OK`).
- [x] **V5 (Idempotency):** No unexpected `4xx`/`5xx` errors or duplicate mutation loops.
- [x] **V6 (Normalization):** No unnormalized project IDs, numbers, or timestamps detected.
- [x] **V7 (Authenticity & Hand-Edit Integrity):** Canonical JSON formatting, LRO-to-GET state continuity, and `X-Goog-Request-Params` verified.
