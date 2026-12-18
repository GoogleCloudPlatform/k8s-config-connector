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
- Greenfield Step 2 (controller):
  - Direct controller implemented in `pkg/controller/direct/bigquery/bigquerymodel_controller.go` using BigQuery REST client (`google.golang.org/api/bigquery/v2`).
  - Creation: BigQuery REST API does not support `models.insert`/`models.create`. BigQuery models must be created beforehand (e.g. via SQL DDL `CREATE MODEL` using `BigQueryJob` or external ML training). `Create` returns an informative error if the model does not already exist in BigQuery.
  - Reconciliation & Update: `Find` retrieves the model using `models.Get`. `Update` computes diffs on mutable fields (`description`, `friendlyName`, `labels`, `expirationTime`, `encryptionConfiguration`) and issues `models.Patch`. `Delete` issues `models.Delete`.
  - Mappers: Hand-written in `bigquerymodel_mapper.go` converting between KRM v1alpha1 and `google.golang.org/api/bigquery/v2.Model`, mapping `encryptionConfiguration.kmsKeyRef` to/from `KmsKeyName`.
  - Fuzzer: Implemented in `bigquerymodel_fuzzer.go` with `fuzztesting.RegisterKRMFuzzer_NoProto`, passing `TestFocusedMappers`.
  - E2E Fixtures & Test Harness:
    - Minimal and maximal test fixtures created under `pkg/test/resourcefixture/testdata/basic/bigquery/v1alpha1/bigquerymodel/` using `dependencies.yaml` containing a `BigQueryDataset` and a `BigQueryJob` running `CREATE OR REPLACE MODEL ... OPTIONS(model_type='linear_reg') AS SELECT 1.0 AS label, 2.0 AS f1 UNION ALL SELECT 2.0 AS label, 3.0 AS f1` with `createDisposition: ""` and `writeDisposition: ""` required for ML DDL queries.
    - Added `bigquerymodel` to `CreateInOrder` and `DeleteInOrder` in `tests/e2e/unified_test.go` and added `waitForBigQueryJobDone` probe in `config/tests/samples/create/samples.go` to ensure the asynchronous ML training job finishes before primary resource acquisition.
    - Updated `pkg/test/httplogreport/classifier/infer.go` to prevent mutations targeting a dependency collection (such as `POST .../jobs`) from being misclassified as primary resource when the query body references the primary model ID.
    - Added `google.cloud.bigquery.v2.Model` to the proto validator's `discardUnknown` list in `pkg/test/httplogreport/validator/protovalidate.go` because BigQuery REST responses contain fields like `trainingStartTime` not yet defined in the vendored protobuf schema.
    - Both minimal and maximal fixtures verified and recorded against real GCP (`hack/record-gcp`), passing all 7/7 automated validation checks.

## Dual-Controller Notes

### BigQueryTable `externalDataConfiguration.bigtableOptions`
- BigQueryTable is a dual-controller TF-default resource: `DefaultController: k8s.ReconcilerTypeTerraform`, supported: `[Direct, Terraform]`.
- Direct Controller:
  - Mappers implemented in `pkg/controller/direct/bigquery/bigquerytable_mapper.go` for `BigtableOptions`, `BigtableColumnFamily`, `BigtableColumn`, and `BigtableProtoConfig`.
  - Field comparison in `table_compare.go` (`bigtableOptionsEq`).
  - `Update` guard in `bigquerytable_controller.go`: added `&& a.actual.Schema != nil` to avoid nil pointer panic on external tables that have no explicit schema.
  - Fuzzer registered in `bigquerytable_fuzzer.go`.
- Vendored Terraform Provider:
  - Added `bigtable_options` to `external_data_configuration` in `resource_bigquery_table.go`.
  - Added expanders (`expandBigtableOptions`, `expandBigtableColumnFamily`, `expandBigtableColumn`, `expandBigtableProtoConfig`) and flatteners (`flattenBigtableOptions`, etc.).
  - TF Schema empty string handling: In Terraform schema, string fields default to `""`. Expanders must check `v.(string) != ""` before setting `qualifier_encoded` or `qualifier_string` so empty strings are not serialized into BigQuery API requests.
- Casing Override (`krmtotf`):
  - In `pkg/krmtotf/overrides.go`, added `FixBigQueryTableBigtableOptions` in `withCustomExpanders` to map `familyId` -> `familyID` and `schemaBundleId` -> `schemaBundleID` when converting live state from TF to KRM (satisfying CRD OpenAPI schema constraints).
- Exceptions:
  - `tests/apichecks/testdata/exceptions/refs_deferred.txt`: added entries for `schemaBundleID` because BigQuery API expects a short SchemaBundle ID rather than a full resource path, and BigQueryTable is v1beta1 while BigtableSchemaBundle is v1alpha1.
- E2E Fixtures:
  - `bigquerytable-externaldata-bigtable`: uses Bigtable dependencies (`BigtableInstance`, `BigtableTable`, `BigtableSchemaBundle`).
  - Recorded against real GCP with `RECORD_AUDIT_PROBE=1 hack/record-gcp`, passing all 7/7 automated checks.
  - Mock aligned with `hack/compare-mock`.



