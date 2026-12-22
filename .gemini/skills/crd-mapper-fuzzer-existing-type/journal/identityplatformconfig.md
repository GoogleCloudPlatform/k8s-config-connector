# IdentityPlatformConfig Direct KRM Types Implementation Journal

## Observations & Findings

1. **No Proto Definition in googleapis**:
   - Similar to `IdentityPlatformDefaultSupportedIDPConfig`, `IdentityPlatformConfig` corresponds to the Google Identity Toolkit REST API and has no proto message definition in `googleapis`.
   - As noted in `apis/identityplatform/generate.sh`, KRM types are hand-coded and `generate-types` is skipped.

2. **Strict Schema Compatibility & Custom References**:
   - `functionUriRef`: Defined `ConfigFunctionUriRef` without a `kind` field (`external`, `name`, `namespace`) to match the baseline CRD.
   - `defaultTenantLocationRef`: Custom reference with `external`, `kind`, `name`, `namespace` where `kind` is required in the name branch of `oneOf` (`refRuleWithKind`).
   - `scripts/add-validation-to-crds/parse-crds.go`:
     - Updated `addRefsToProps` to descend into `props.AdditionalProperties.Schema` for `kind == "IdentityPlatformConfig"` so that map types (like `triggers` in `blockingFunctions`) receive reference `oneOf` validations.
     - Preserved `refRuleWithKind` for `defaultTenantLocationRef` and `legacyRefRule` for `password` (`value,valueFrom`).

3. **OpenAPI Integer vs Int64**:
   - Integer fields with `format: int64` (`port`, `quota`, `memoryCost`, `rounds`) use Go `*int64`.
   - `observedGeneration` in the baseline CRD has plain `type: integer` without format, requiring Go `*int` to preserve the schema without `format: int64`.

4. **Project Reference**:
   - Used `refs.ProjectRef` from `apis/refs` to avoid adding an unwanted `kind` field.

5. **ExternalRef in Status**:
   - Added `ExternalRef *string` to `IdentityPlatformConfigStatus`, which is explicitly permitted and expected.
