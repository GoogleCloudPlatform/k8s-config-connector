# DLPStoredInfoType Direct Type Implementation Journal

## Observations & Implementation Steps

1. **Initial Setup and Versioning**:
   - `DLPStoredInfoType` is an existing DCL-based resource at `v1beta1` under group `dlp.cnrm.cloud.google.com`.
   - `apis/dlp` previously only had `v1alpha1` directory (with greenfield resources). Created `apis/dlp/v1beta1` with `doc.go` and `groupversion_info.go`.
   - Updated `apis/dlp/generate.sh` to include `generate-types` for `v1beta1` with `--resource DLPStoredInfoType:StoredInfoType`.

2. **Spec-Level OneOf Validation**:
   - The baseline CRD requires exactly one of `organizationRef` or `projectRef` under `.spec`.
   - Added validation rule for `DLPStoredInfoType` in `scripts/add-validation-to-crds/parse-crds.go`.

3. **Strict Schema Compatibility & Description Preservation**:
   - The baseline CRD did not contain `required: [spec]` under `openAPIV3Schema`. Omitting `// +required` on `Spec` avoided introducing `_required.spec=true` diff.
   - The baseline CRD had no top-level description for `spec` and `status`. Omitted doc comments on `DLPStoredInfoTypeSpec` and `DLPStoredInfoTypeStatus` to avoid `_no_description` diffs.
   - Under `largeCustomDictionary.bigQueryField.table`, the fields `datasetRef`, `projectRef`, and `tableRef` lacked field-level `description:` in the baseline CRD. Defined local reference structs (`BigQueryTableDatasetRef`, `BigQueryTableProjectRef`, `BigQueryTableTableRef`) without type doc comments so `controller-gen` would not emit descriptions on these fields.

4. **Multi-Version Mapper Isolation**:
   - Several helper structs (`BigQueryTable`, `CloudStoragePath`, `CustomInfoType_Dictionary`, etc.) share proto names with types already present in `v1alpha1`.
   - Omitting `// +kcc:proto=` on these internal sub-structs in `v1beta1` prevented `generate-mapper` from generating duplicate functions in `pkg/controller/direct/dlp/mapper.generated.go`, keeping the existing `v1alpha1` controllers working cleanly without breaking changes.

5. **Validation**:
   - `dev/tasks/diff-crds --base master --allow-status-external-ref-addition` produced completely empty output.
   - `make lint-custom`, `make manifests`, `make ensure`, `make fmt`, and package tests passed cleanly.
