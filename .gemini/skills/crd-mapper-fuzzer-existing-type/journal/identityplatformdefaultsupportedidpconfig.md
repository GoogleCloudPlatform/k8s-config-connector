# IdentityPlatformDefaultSupportedIDPConfig KRM Types Implementation Journal

## Observations & Learnings

1. **No Proto in googleapis**: `IdentityPlatformDefaultSupportedIDPConfig` uses the Identity Toolkit REST API v2 (`defaultSupportedIdpConfigs` resource). Because there is no proto message under `.build/third_party/googleapis/`, `generate-types` is not applicable.
2. **Hand-Coded Direct KRM Types**: Defined `IdentityPlatformDefaultSupportedIDPConfig` KRM types manually under `apis/identityplatform/v1alpha1/identityplatformdefaultsupportedidpconfig_types.go`, matching the exact schema of the baseline CRD.
3. **IdentityV2 and Ref**: Created canonical `IdentityPlatformDefaultSupportedIDPConfigIdentity` and `IdentityPlatformDefaultSupportedIDPConfigRef` using `gcpurls.Template` with resource format `projects/{project}/defaultSupportedIdpConfigs/{idpId}`.
4. **generate.sh Pattern**: Created `apis/identityplatform/generate.sh` following the standard service script structure without `generate-types`.
