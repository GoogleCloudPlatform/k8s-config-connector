# 6. Add Direct IAM Support

This document explains how to add direct IAM support to a Config Connector resource, enabling `IAMPolicy`, `IAMPartialPolicy`, and `IAMPolicyMember` to reconcile permissions directly via GCP SDK client calls without relying on Terraform or DCL.

---

## 6.1 When a Kind Should Register Direct IAM

A kind should register direct IAM support when:
1. It is managed by a **direct controller** (registered in `pkg/controller/direct/`).
2. Its underlying GCP API exposes IAM policy methods (`getIamPolicy` and `setIamPolicy`).

### Identifying IAM Gaps

Config Connector tracks API coverage and IAM gaps in `tests/apichecks/testdata/exceptions/iamsupport.txt`:
* **`[iam_gap_direct]`**: The kind has an active direct controller and its GCP REST API supports IAM, but it does not yet register direct IAM in KCC (`registry.WithIAM`). These are the primary candidates for adding direct IAM support.
* **`[iam_gap]`**: The kind's GCP API supports IAM, but the kind does not yet have a direct controller in KCC.

---

## 6.2 Source of Truth: `pkg/controller/iam/iamsupport`

`pkg/controller/iam/iamsupport` is the **single source of truth** across Config Connector for which resource kinds can be referenced by IAM resources (`IAMPolicy`, `IAMPartialPolicy`, `IAMPolicyMember`, and `IAMAuditConfig`) via `spec.resourceRef`, and what features each kind supports.

`iamsupport` computes capabilities across all four IAM reconciliation paths:
* **`Direct`**: Handled by direct adapters registered with `registry.WithIAM`. Direct takes precedence over other paths.
* **`Terraform`**: Declared via `iamConfig` in `config/servicemappings/<service>.yaml`.
* **`DCL`**: Discovered from DCL schemas declaring IAM support (`x-dcl-iam`).
* **`ExternalOnly`**: Target resources that have no KCC CustomResource definition and can only be referenced via `resourceRef.external` (e.g., `Organization`, `BillingAccount`), defined in `pkg/controller/iam/iamclient/externalonly.go`.

### Consumers of `iamsupport`

1. **Reference Documentation Generators** (`make resource-docs`): Automatically generates the IAM support tables in `IAMPolicy`, `IAMPartialPolicy`, `IAMPolicyMember`, and `IAMAuditConfig`, as well as the per-resource IAM support rows on individual reference pages.
2. **Admission Webhook Tests** (`TestIAMValidatorMatchesIAMSupport` in `pkg/webhook/iam_validator_test.go`): Validates that the IAM admission webhook accepts or rejects every combination of IAM kind and feature in exact alignment with `iamsupport`.
3. **API Checks** (`TestIAMSupport` in `tests/apichecks/crds_test.go`): Compares GCP REST API discovery against `iamsupport` to report newly discovered gaps or unexpected configurations.

---

## 6.3 Implementation Guide

Adding direct IAM support requires two changes to the kind's controller in `pkg/controller/direct/<service>/<kind>_controller.go`:

### 1. Implement `direct.IAMAdapter` on the Controller Adapter

The adapter struct must implement the `direct.IAMAdapter` interface defined in `pkg/controller/direct/iam.go`:

```go
type IAMAdapter interface {
    GetIAMPolicy(ctx context.Context) (*iampb.Policy, error)
    SetIAMPolicy(ctx context.Context, policy *iampb.Policy) (*iampb.Policy, error)
}
```

Add a compile-time check to ensure the adapter satisfies the interface:

```go
var _ direct.IAMAdapter = &<YourResourceAdapter>{}
```

#### Example: GCP Client Library with Proto Support

When using modern Google Cloud Go client libraries (which use `cloud.google.com/go/iam/apiv1/iampb` directly), the implementation delegates directly to the GCP client:

```go
import (
    "cloud.google.com/go/iam/apiv1/iampb"
    "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

var _ direct.IAMAdapter = &DataAgentAdapter{}

func (a *DataAgentAdapter) GetIAMPolicy(ctx context.Context) (*iampb.Policy, error) {
    if a.id == nil {
        return nil, fmt.Errorf("cannot get iam policy for missing resource")
    }

    req := &iampb.GetIamPolicyRequest{
        Resource: a.id.String(),
    }
    policy, err := a.gcpClient.GetIamPolicy(ctx, req)
    if err != nil {
        return nil, fmt.Errorf("getting iam policy for %q: %w", a.id.String(), err)
    }

    return policy, nil
}

func (a *DataAgentAdapter) SetIAMPolicy(ctx context.Context, policy *iampb.Policy) (*iampb.Policy, error) {
    if a.id == nil {
        return nil, fmt.Errorf("cannot set iam policy for missing resource")
    }

    req := &iampb.SetIamPolicyRequest{
        Resource: a.id.String(),
        Policy:   policy,
    }
    newPolicy, err := a.gcpClient.SetIamPolicy(ctx, req)
    if err != nil {
        return nil, fmt.Errorf("setting iam policy for %q: %w", a.id.String(), err)
    }

    return newPolicy, nil
}
```

#### Example: REST / Service-Specific API Clients

If the GCP service uses service-specific REST models (such as `google.golang.org/api/logging/v2`), convert between the API's policy representation and `*iampb.Policy` (see `pkg/controller/direct/logging/logginglogview_controller.go` for a full reference).

### 2. Register Direct IAM with `registry.WithIAM`

In the controller's `init()` function, add `registry.WithIAM` to `registry.RegisterModel`:

```go
func init() {
    registry.RegisterModel(krm.<Kind>GVK, New<Kind>Model,
        registry.WithIAM(
            "projects/{{project}}/locations/{{location}}/<collection>/{{id}}",
        ),
    )
}
```

`registry.WithIAM` accepts one or more **external reference format templates**:
* External reference format templates specify the valid URI formats accepted by `spec.resourceRef.external`.
* You can provide explicit format strings (e.g. `"projects/{{project}}/locations/{{location}}/caPools/{{caPoolId}}"`) or use the identity template helper's `CanonicalForm()` (e.g. `krm.ProjectLogViewIdentityFormat.CanonicalForm()`).
* **At least one format is required** when registering `registry.WithIAM`. `iamsupport` enforces this during startup.
* The registration order is preserved and displayed in the generated reference documentation.

---

## 6.4 Controller Routing and Webhook Enforcement

When a kind is registered with `registry.WithIAM`:

1. **Runtime Routing (`IAMClient`)**:
   `IAMClient` (`pkg/controller/iam/iamclient/iamclient.go`) checks `registry.IsIAMDirect(gk)`:
   * `IAMPolicy`: calls `direct.GetIAMPolicy`, `direct.SetIAMPolicy`, and `direct.DeleteIAMPolicy`.
   * `IAMPartialPolicy`: calls `direct.GetIAMPolicy` and `direct.SetIAMPolicy`.
   * `IAMPolicyMember`: resolves member identity (including `memberFrom`) and calls `direct.GetIAMPolicyMember`, `direct.SetIAMPolicyMember`, and `direct.DeleteIAMPolicyMember`.
   
   The direct reconciler constructs the resource's adapter via `registry.AdapterForReference` and casts it to `direct.IAMAdapter`.

2. **Admission Webhook Validation (`pkg/webhook/iam_validator.go`)**:
   The webhook intercepts all IAM resources. For kinds where `registry.IsIAMDirect(gk)` is true:
   * **IAM Conditions**: Direct IAM does not currently support conditional bindings. The webhook rejects `IAMPolicy`, `IAMPartialPolicy`, and `IAMPolicyMember` objects that specify conditions.
   * **IAM Audit Configs**: Direct IAM does not support audit configs. The webhook rejects `IAMPolicy.spec.auditConfigs` and `IAMAuditConfig` targeting direct IAM kinds.

---

## 6.5 Tests and Documentation

### 1. Add Test Fixtures

Every kind with direct IAM support must have end-to-end fixtures under `pkg/test/resourcefixture/testdata/iampolicies/`:
* `pkg/test/resourcefixture/testdata/iampolicies/iampartialpolicy/resources/<kind>/`
* `pkg/test/resourcefixture/testdata/iampolicies/iampolicymember/resources/<kind>/`
* (Recommended for Beta kinds) `pkg/test/resourcefixture/testdata/iampolicies/iampolicy/resources/<kind>/`

Each test fixture directory contains:
* `dependencies.yaml`: Prerequisites required for the test, such as an `IAMServiceAccount` and the parent resource instance.
* `create.yaml`: The IAM resource referencing the target resource.
* `update.yaml`: An update mutation (e.g. adding a second member binding).
* `_http.log`: Golden recording against real GCP APIs.
* `_http_mock.log`: Golden recording against MockGCP.

#### MockGCP Requirement
If the underlying service in `mockgcp` (`mockgcp/mock<service>/`) does not yet implement `GetIamPolicy` and `SetIamPolicy`, you must implement them in the mock service so the mock tests can run hermetically.

#### Running and Recording Tests

* **Record against real GCP**:
  ```bash
  hack/record-gcp TestIAMPolicies_AllInSeries/fixtures/iampartialpolicy/resources/<kind>
  hack/record-gcp TestIAMPolicies_AllInSeries/fixtures/iampolicymember/resources/<kind>
  ```
* **Verify against MockGCP**:
  ```bash
  hack/compare-mock TestIAMPolicies_AllInSeries/fixtures/iampartialpolicy/resources/<kind>
  hack/compare-mock TestIAMPolicies_AllInSeries/fixtures/iampolicymember/resources/<kind>
  ```

### 2. Update Exception List

Remove the resolved kind from `tests/apichecks/testdata/exceptions/iamsupport.txt`:
```diff
- [iam_gap_direct] crd=<kind>.<service>.cnrm.cloud.google.com: supports IAM in REST and has a direct controller, but does not register direct IAM (registry.WithIAM)
```

Run `go test ./tests/apichecks` to ensure `TestIAMSupport` passes.

### 3. Regenerate Reference Documentation

Run:
```bash
make resource-docs
```
This updates the generated markdown tables in `scripts/generate-google3-docs/resource-reference/generated/` and ensures the kind appears in the supported resource lists for `IAMPolicy`, `IAMPartialPolicy`, and `IAMPolicyMember`.

---

## 6.6 Moving a Kind from Legacy (TF/DCL/External-Only) to Direct IAM

When migrating an existing kind from Terraform, DCL, or external-only IAM to direct IAM, take special care to preserve backward compatibility:

### 1. Capability Parity Check (`TestDirectIAMDoesNotDropCapabilities`)

Config Connector includes an automated guardrail in `pkg/controller/iam/iamsupport/iamsupport_test.go`:
```bash
go test -v ./pkg/controller/iam/iamsupport -run TestDirectIAMDoesNotDropCapabilities
```

This test ensures direct IAM supports everything the legacy path supported. Because direct IAM does not currently support IAM conditions or audit configs, **`TestDirectIAMDoesNotDropCapabilities` will fail if you register `registry.WithIAM` on a kind whose legacy path supported IAM conditions or audit configs**.
* If the legacy path supported conditions or audit configs, direct IAM must gain support for those capabilities before the kind can be switched to `registry.WithIAM`.

### 2. Upgrade Verification

To verify that existing user resources will not experience disruptions or spurious updates upon upgrading:
1. **Pre-upgrade baseline**: Deploy instances of `IAMPolicyMember`, `IAMPartialPolicy`, and `IAMPolicy` referencing the resource using the version of Config Connector *before* `registry.WithIAM` was added.
2. **Upgrade**: Restart the controller manager with the new build containing `registry.WithIAM`.
3. **Verify**:
   * Assert that all IAM objects remain in `Ready` condition (`status: "True"`, `reason: "UpToDate"`).
   * Verify against GCP API audit logs or golden HTTP traffic that **zero `setIamPolicy` calls** are made during re-reconciliation when no spec changes occurred.

---

## 6.7 Deciding Whether a Kind Supports IAM Conditions and Audit Configs

When evaluating IAM support (for direct, Terraform, or DCL resources), contributors must understand how IAM capabilities are configured and verified:

### Configuration Mechanism (KCC Settings, Not GCP Introspection)

Config Connector does **not** dynamically query GCP to check if a resource supports conditional bindings or audit configs. These capabilities are determined by static KCC configurations:
* **Terraform**: `iamConfig.supportsConditions` (boolean) and `iamConfig.auditConfigName` in `config/servicemappings/<service>.yaml`.
* **DCL**: Handled in `pkg/controller/iam/iamsupport/iamsupport.go`. Conditions are allowed on `IAMPolicy` and `IAMPartialPolicy` by default unless explicitly excluded in `dclKindsWithoutConditions` (via `DCLSupportsConditions()`). Conditions are never allowed on `IAMPolicyMember`. Audit configs are never supported for DCL resources.
* **External-Only**: Statically configured in `pkg/controller/iam/iamclient/externalonly.go`.
* **Direct**: Currently neither conditions nor audit configs are supported.

Once set, `iamsupport` aggregates these settings into its central model, and `TestIAMValidatorMatchesIAMSupport` ensures the admission webhook enforces them. However, **neither `iamsupport` nor unit tests can tell whether a configured capability is actually supported by the GCP API**.

### How to Verify IAM Conditions Support

1. **Check Official GCP Documentation**: Consult GCP's list of [Resource types that accept conditional role bindings](https://cloud.google.com/iam/docs/conditions-overview#resources-accept-conditional-role-bindings).
2. **DO NOT Infer from the Terraform Provider**: The Terraform Google Provider defines a `condition` block on virtually all `google_*_iam_member` resources in its schema, even when the underlying GCP service API rejects conditional bindings with a 400 error. Never assume condition support based on Terraform provider schemas.
3. **Confirm with Empirical Evidence**: Add a test fixture with conditions (e.g. `.../resources/<kind>-conditions/`) and record it against real GCP (`hack/record-gcp`). A successful real-GCP recording (`_http.log`) is the only acceptable proof that the GCP service accepts conditional bindings.

### How to Verify IAM Audit Configs Support

* GCP IAM only supports audit configurations on **Resource Manager hierarchy levels**: `Organization`, `Folder`, and `Project`.
* **No other GCP resource kind supports audit configs**.
* Do not configure `auditConfigName` or enable `IAMAuditConfig` for any kind other than Organization, Folder, or Project.
