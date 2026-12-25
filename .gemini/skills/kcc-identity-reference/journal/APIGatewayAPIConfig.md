### [2026-12-25] APIGatewayAPIConfig Identity & Refs
- **Context**: Moving APIGatewayAPIConfig to `identity.IdentityV2` and `refs.Ref` patterns.
- **Problem**: 
    1. APIGatewayAPIConfig lacked `_identity.go` and `_reference.go` implementations.
    2. API Gateway API Config URLs have a fixed global location (`projects/{project}/locations/global/apis/{api}/configs/{config}`), while proto contains two resource name patterns including a regional one and CAI metadata contains `locations/{{LOCATION}}`.
- **Solution**:
    1. Configured `${CONTROLLERBUILDER} generate-identity` in `apis/apigateway/generate.sh` with `--pattern "APIGatewayAPIConfig=projects/{project}/locations/global/apis/{api}/configs/{config}"`.
    2. Resolved judgement queue entries for `identity-not-in-cai` (accepted: global location used by API Gateway) and `identity-server-generated-id` (accepted: client-specified via `api_config_id` in `CreateApiConfigRequest`).
    3. Added the URL template exception in `pkg/gcpurls/registry_test.go`.
    4. Generated deepcopy and conformance tests, and added comprehensive unit tests in `apigatewayapiconfig_identity_test.go`.
- **Impact**: APIGatewayAPIConfig now fully implements the canonical identity and reference patterns with zero CRD schema regressions.
