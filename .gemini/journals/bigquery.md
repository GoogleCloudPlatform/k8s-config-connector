# BigQuery

## Greenfield Notes

### BigQueryRowAccessPolicy
- Proto: `google.cloud.bigquery.v2.RowAccessPolicy` in `google/cloud/bigquery/v2/row_access_policy.proto`.
- Resource has two resource name patterns declared:
  - `projects/{project}/datasets/{data_set}/tables/{table}/rowAccessPolicies/{row_access_policy}`
  - `projects/{projectsid}/datasets/{datasetsid}/tables/{tablesid}/rowAccessPolicies/{rowaccesspoliciesid}`
- Defaulted to `projects/{project}/datasets/{data_set}/tables/{table}/rowAccessPolicies/{row_access_policy}`.
- Added to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- Greenfield Step 1b (types-judgement):
  - Parent hierarchy modeled as single required immutable `spec.parentRef` (`*bigqueryv1beta1.BigQueryTableRef`) with CEL immutability rule per `PARENT_AND_IDENTITY.md` Case B.
  - Removed `projectRef`, `location`, and self-referential `rowAccessPolicyReference` struct from `BigQueryRowAccessPolicySpec`.
  - Locked identity pattern via `--pattern BigQueryRowAccessPolicy=projects/{project}/datasets/{dataset}/tables/{table}/rowAccessPolicies/{rowAccessPolicy}` in `apis/bigquery/generate.sh` to match `BigQueryTable`'s `{dataset}` segment naming.
  - Updated resource docs link to `https://cloud.google.com/bigquery/docs/reference/rest/v2/rowAccessPolicies`.
- Greenfield Step 2 (controller):
  - Controller generated using BigQuery REST client (`google.golang.org/api/bigquery/v2`).
  - BigQuery `RowAccessPolicies.Get` does not return `grantees` in the response body; instead, the grantees are returned as IAM policy bindings for role `roles/bigquery.filteredDataViewer`. The controller calls `RowAccessPolicies.GetIamPolicy` in `Find` to populate `actual.Grantees` for drift detection.
  - Deletion requires `.Force(true)` if deleting the last row access policy on a table to avoid GCP 400 `Dropping the last row access policy would make the table accessible to all users... If this is intended, please set force to true.`
  - Fuzzer implemented using `fuzztesting.NewKRMTypedFuzzer_NoProto` with `FilterSpec` and `FilterStatus` clearing `RowAccessPolicyReference` (which is modeled as `parentRef` and `resourceID`).
  - E2E basic fixture verified and recorded against real GCP (`hack/record-gcp`), passing all 7 automated validation checks.

### BigQueryModel
- Proto: `google.cloud.bigquery.v2.Model` in `google/cloud/bigquery/v2/model.proto`.
- Resource name pattern: `projects/{project}/datasets/{dataset}/models/{model}` (configured via `--pattern BigQueryModel=projects/{project}/datasets/{dataset}/models/{model}`).
- Added to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- Greenfield Step 1a (prepopulate):
  - Configured `generate-types` and `generate-identity` in `apis/bigquery/generate.sh`. Note that BigQuery uses REST client `google.golang.org/api/bigquery/v2` with handwritten mappings rather than `generate-mapper`.
  - Resolved recursive proto schema cycle for `StandardSQLDataTypeObservedState` (`ArrayElementType`, `StructType`, `RangeElementType`), `StandardSQLFieldObservedState`, and `TransformColumnObservedState` by adding `+kubebuilder:validation:Schemaless`, `+kubebuilder:validation:XPreserveUnknownFields`, and `+kubebuilder:validation:Type=object` on the cycle-edge fields in `bigquerymodel_types.go`.
- Greenfield Step 1b (types-judgement):
  - Modeled parent hierarchy as single required immutable `spec.parentRef` (`*bigqueryv1beta1.DatasetRef`) with CEL immutability rule per `PARENT_AND_IDENTITY.md` Case B.
  - Removed `projectRef`, `location`, and self-referential `modelReference` struct from `BigQueryModelSpec`. Retained `labels` in `BigQueryModelSpec` per Greenfield direct resource guidelines.
  - Moved `EncryptionConfiguration` to handwritten struct in `bigquerymodel_types.go` and converted `kmsKeyName` (`*string`) to `kmsKeyRef` (`*kmsv1beta1.KMSCryptoKeyRef`).
  - Marked `trainingRuns[].vertexAiModelID` as non-reference: server-assigned short ID without parent scope output during ML training runs, kept as string rather than AIPlatformModelRef.
  - Triaged all `judgement_queue.yaml` entries for BigQueryModel: resolved all 171 `well-known-proto-type` entries as accepted noting standard generated types are used for `status.observedState`, and resolved all other entries (parentRef/identity, docs link, KMS cryptoKeyRef, vertexAiModelID string, and deferred unsupported map type labelClassWeights).
  - Updated resource docs link to `https://cloud.google.com/bigquery/docs/reference/rest/v2/models`.
  - Added unit tests in `bigquerymodel_identity_test.go` verifying external format parsing, URL handling, and spec identity extraction.


