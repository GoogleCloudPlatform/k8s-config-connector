# Migration Journal: APIGatewayAPIConfig

## Observations
- **Takeover Diff Result**: Ran `TestMigrationToDirect` against real GCP (`cnrm-barni-4`) for the `APIGatewayAPIConfig` test fixture:
  - `pkg/test/resourcefixture/testdata/basic/apigateway/v1alpha1/apigatewayapiconfig/apigatewayapiconfig-minimal`
- The fixture successfully completed all four migration phases:
  - Phase 1 (Legacy Create): Provisioned the initial `APIGatewayAPIConfig` resource (and its dependency `APIGatewayAPI`) using the legacy Terraform controller (`_http_migration_phase1_legacy_create.log`).
  - Phase 2 (Legacy Re-reconcile): Verified re-reconciliation behavior with the Terraform controller (read-only `GET` request, no mutations in `_http_migration_phase2_legacy_re-reconciliation.log`).
  - Phase 3 (Direct Takeover): Successfully adopted the resource using the Direct controller with a clean **0-write no-op reconciliation** (single read-only `GET` request with `view=FULL`, no mutations in `_http_migration_phase3_direct_takeover.log`).
  - Phase 4 (Direct Re-reconcile): Confirmed clean **0-write no-op re-reconciliation** using the Direct controller (single read-only `GET` request with `view=FULL`, no mutations in `_http_migration_phase4_direct_re-reconciliation.log`).
- No takeover diffs were detected (`"isNewObject": false` diff blocks count is 0 in `_migration_diffs.json`), confirming full state compatibility between the legacy Terraform controller and the Direct controller.
- **Mock Alignment**: Verified that both `TestMigrationToDirect` and `./dev/ci/presubmits/tests-e2e-fixtures-suite apigateway` pass cleanly against MockGCP.
- **Ratcheting Exclusion**: Verified `APIGatewayAPIConfig` is not present in the ratcheting exclusions in `tests/e2e/ratcheting.go`.
