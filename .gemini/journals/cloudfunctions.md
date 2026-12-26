# Cloud Functions Learnings & Notes

## Controller & Architecture
- `CloudFunctionsFunction` is managed by the DCL controller (`k8s.ReconcilerTypeDCL` in `pkg/controller/resourceconfig/static_config.go`).
- Vendored DCL schemas and implementation exist across `ga`, `beta`, and `alpha` in:
  - `third_party/github.com/GoogleCloudPlatform/declarative-resource-client-library/services/google/cloudfunctions/`
  - `third_party/github.com/GoogleCloudPlatform/declarative-resource-client-library/unstructured/google/cloudfunctions/`
- Embedded YAML byte definitions (`function_yaml_embed.go`, `beta/function_beta_yaml_embed.go`, `alpha/function_alpha_yaml_embed.go`) must be updated alongside `.yaml` files.
- CRDs are generated via `make generate-including-dcl` and `make manifests`.
- Resource reference documentation is generated via `make resource-docs`.

## E2E Testing & SSA Ratcheting
- Removing `CloudFunctionsFunction` from `ShouldTestRereconiliation` exclusions in `tests/e2e/ratcheting.go` activates Server-Side Apply (SSA) for the resource.
- Under SSA, removed metadata labels and spec environment variables in `update.yaml` are correctly pruned rather than merged.
