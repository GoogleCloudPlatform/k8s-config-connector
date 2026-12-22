# Journal: DLPStoredInfoType MockGCP Implementation

This journal captures the details and findings of implementing the `DLPStoredInfoType` mock in MockGCP and matching real GCP behavior.

## Observations

1. **Service and Resource**:
   - GCP Service: `dlp.googleapis.com` (`cloud.google.com/go/dlp/apiv2/dlppb`)
   - Resource: `StoredInfoType` (`dlp.cnrm.cloud.google.com/v1beta1`)
   - Endpoints implemented:
     - `CreateStoredInfoType`: `POST /v2/{parent=projects/*/locations/*}/storedInfoTypes`
     - `GetStoredInfoType`: `GET /v2/{name=projects/*/locations/*/storedInfoTypes/*}`
     - `UpdateStoredInfoType`: `PATCH /v2/{name=projects/*/locations/*/storedInfoTypes/*}`
     - `DeleteStoredInfoType`: `DELETE /v2/{name=projects/*/locations/*/storedInfoTypes/*}`
     - `ListStoredInfoTypes`: `GET /v2/{parent=projects/*/locations/*}/storedInfoTypes`

2. **Server-Generated Numeric ID**:
   - In GCP, `storedInfoTypes` created without an explicit `stored_info_type_id` receive a server-assigned 18-19 digit numeric ID (e.g. `934571195333669699`).
   - MockGCP generates a deterministic 18-digit numeric ID based on sha256 of the parent and config.
   - In `mockgcp/mockdlp/normalize.go`, `previsitStoredInfoType` replaces numeric stored info type IDs with `${storedInfoTypeId}` in URLs and request/response values.
   - Also added `.currentVersion.createTime` to `ConfigureVisitor` so version creation timestamps normalize to `1970-01-01T00:00:00Z`.

3. **CAIS Dynamic ID Normalization**:
   - In `pkg/cais/caistesting/testing.go`, `NormalizeDynamicIDs` was updated to recognize `/storedInfoTypes/<id>` and normalize `caisURL` to `unknown`, ensuring consistent verification across static unit tests and mock/real environments.

4. **Ratcheting & Support Enablement**:
   - `DLPStoredInfoType` was removed from ratcheting exclusions in `tests/e2e/ratcheting.go` (`ShouldTestRereconiliation`).
   - `DLPStoredInfoType` was added to `config/tests/samples/create/harness.go` under MockGCP supported GroupKinds, while skipping unrecorded legacy fixtures (`bigqueryfieldstoredinfotype` and `cloudstoragefilesetstoredinfotype`) that lack golden logs recorded against real GCP.
