# AccessContextManagerAccessPolicy Migration Journal

## Overview
Migrated `AccessContextManagerAccessPolicy` from the legacy Terraform-based reconciler to the `direct` reconciler architecture.

## Key Observations and Implementation Insights

### 1. Service-Generated Resource ID Semantics
- `AccessContextManagerAccessPolicy` uses service-generated identifiers assigned by GCP during resource creation (`accessPolicies/{policyID}`).
- In accordance with the `kcc-direct-service-generated-id` rules:
  - In `Find()`, if `a.id.AccessPolicy == ""`, the method immediately returns `(false, nil)` without issuing a premature GET call to GCP.
  - In `Create()`, `desiredpb.Name` is cleared (`desiredpb.Name = ""`) before sending the `CreateAccessPolicy` RPC so the GCP service generates the ID.
  - The parent organization is resolved from the `cnrm.cloud.google.com/organization-id` annotation via `refs.ResolveOrganizationFromAnnotation` and passed as `desiredpb.Parent = "organizations/" + a.organizationID`.
  - After creation, the policy ID is parsed from `created.GetName()` and populated into `spec.resourceID` via `createOp.SetSpecResourceID` when empty, and recorded in `status.name`.
  - In `Delete()`, if `a.id.AccessPolicy == ""`, it returns `(true, nil)` immediately.

### 2. Reconciliation and Update Semantics
- The Access Context Manager Access Policy API permits updates to `title` via `UpdateAccessPolicy` with `update_mask { paths: "title" }`.
- Diff detection uses `common.CompareBrownfieldSpec`, ensuring zero-write steady-state re-reconciliation.
- Status is populated using `status.Name = a.id.AccessPolicy` matching the KRM spec and CRD schema.

### 3. Client Implementation
- Utilized GAPIC REST client constructor `accesscontextmanager.NewRESTClient` initialized with `m.config.RESTClientOptions()`.
- API operations return long-running operations (`*accesscontextmanager.CreateAccessPolicyOperation`, `*accesscontextmanager.UpdateAccessPolicyOperation`, `*accesscontextmanager.DeleteAccessPolicyOperation`), which are cleanly waited on using `op.Wait(ctx)`.

### 4. Golden Fixture and Static Config Alignment
- `SupportedControllers` in `pkg/controller/resourceconfig/static_config.go` was updated to include `k8s.ReconcilerTypeDirect` while keeping `DefaultController: k8s.ReconcilerTypeTerraform`.
- Golden comparison files (`_final_object.diff`, `_final_object_old_controller.golden.yaml`, `_http_mock.diff`, `_http_old_controller_mock.log`) confirm behavioral parity between direct and legacy reconcilers.
- Noticeable diff in `_final_object.diff`: `cnrm.cloud.google.com/state-into-spec: absent` is omitted by direct controller which is the standard expected direct behavior (state-into-spec annotation is absent by default in direct).

### 5. Real GCP Recording Note
- Real GCP test run `hack/record-gcp` was attempted against project `cnrm-barni-4` with organization `128653134652`.
- Real GCP returned: `googleapi: Error 409: Policy already exists with parent organizations/128653134652` because an organization in GCP can only have one default access policy (and preexisting policies exist in the shared test organization). Real GCP baseline HTTP logs were previously recorded and verified in PR #19551.
