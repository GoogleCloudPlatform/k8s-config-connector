# ComputeVPNGateway Direct Migration Journal

## Overview

Validated direct promotion for `ComputeVPNGateway` by executing `TestMigrationToDirect` against live GCP (project `cnrm-barni-4`) and verifying hermetic behavior against MockGCP.

## Fixture Coverage

- `pkg/test/resourcefixture/testdata/basic/compute/v1beta1/computevpngateway`:
  - Primary resource: `ComputeVPNGateway` (`computevpngateway-${uniqueId}`).
  - Dependency: `ComputeNetwork` (`default`).
  - `create.yaml` does not contain `alpha.cnrm.cloud.google.com/reconciler: direct`.

## Execution & Verification

Ran `./hack/record-gcp TestMigrationToDirect/fixtures/computevpngateway$` against real GCP:
- **Phase 1 (Legacy Create):** Successfully created the VPN gateway via the Terraform controller.
- **Phase 2 (Legacy Re-reconcile):** Re-reconciled using Terraform with a single read `GET` request.
- **Phase 3 (Direct Takeover):** Applied `alpha.cnrm.cloud.google.com/reconciler: direct`. The Direct controller adopted the resource with a single read `GET` request (200 OK) and achieved clean 0-write no-op takeover.
- **Phase 4 (Direct Re-reconcile):** Applied `re-reconcile-direct-v1` annotation. The Direct controller re-reconciled with a single read `GET` request (200 OK), maintaining 0 writes.

The resulting `_migration_diffs.json` contains no `"isNewObject": false` blocks.
The test was also verified hermetically against MockGCP (`RUN_E2E=1 E2E_GCP_TARGET=mock E2E_KUBE_TARGET=envtest go test -v ./tests/e2e -run TestMigrationToDirect/fixtures/computevpngateway$`) and passed with 0 writes and zero diffs.
