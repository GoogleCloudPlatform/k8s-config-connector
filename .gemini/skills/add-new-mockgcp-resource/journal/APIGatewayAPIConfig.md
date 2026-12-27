# MockGCP Observations for APIGatewayAPIConfig

## Background
- Kind: `APIGatewayAPIConfig`
- GCP API Service: `apigateway.googleapis.com`
- Proto: `google.cloud.apigateway.v1.ApiConfig`

## Observations and Key Learnings
1. **API Version Compatibility**:
   - The Terraform provider interacts with the API Gateway API via `v1beta` endpoints (`/v1beta/projects/.../locations/global/apis/.../configs/...`).
   - The compiled protobuf service in MockGCP uses `google.cloud.apigateway.v1`.
   - In `service.go`, an HTTP handler wrapper rewrites `/v1beta/` requests to `/v1/` and routes them through the gRPC gateway mux. It also replaces package version qualifiers in JSON response `@type` fields (`google.cloud.apigateway.v1.` -> `google.cloud.apigateway.v1beta.`).

2. **Field Mismatch between JSON API and Protobuf**:
   - The GCP API Gateway REST API returns both `gatewayServiceAccount` and a legacy nested object `gatewayConfig: { backendConfig: { googleServiceAccount: "..." } }`.
   - The `google.cloud.apigateway.v1.ApiConfig` protobuf definition does not include `gatewayConfig`.
   - To match real GCP responses accurately for consumers expecting `gatewayConfig` (like Terraform), `NewHTTPMux` transparently re-injects `gatewayConfig` when `gatewayServiceAccount` is present in the response JSON.

3. **Canonical Resource Name Format**:
   - On `GetApiConfig` (when called with `view=FULL`), the returned `name` field in real GCP uses the project number instead of project ID (`projects/{projectNumber}/locations/global/apis/{api}/configs/{config}`).
   - Handled via `canonicalString()` in `mockapigateway/apiconfig.go`.

4. **Dynamic IDs**:
   - Real GCP generates a dynamic `serviceConfigId` (e.g. `apigatewayapiconfig-minimal-xxxx-yyyy`).
   - A `Previsit` rule in `mockapigateway/normalize.go` replaces any non-empty `serviceConfigId` value with `${uniqueId}-service-config`.
