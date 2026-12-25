# Billing Journal

## Resource
- Kind: `BillingProjectBillingInfo`
- Proto Message: `google.cloud.billing.v1.ProjectBillingInfo`
- Service: `cloudbilling` (`billing`)
- API Version: `billing.cnrm.cloud.google.com/v1alpha1`

## Notes & Findings
- **Initial Greenfield Prepopulation (Step 1a)**:
  - Updated `apis/billing/generate.sh` with `generate-types`, `generate-identity`, and updated `generate-mapper` with `--prepopulate-resource`.
  - Identity pattern: `projects/{project}/billingInfo`.
  - Generated types, identity, reference, mapper, and CRD.
  - Added `BillingProjectBillingInfo` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
  - Judgement queue entries created in `apis/billing/judgement_queue.yaml` with `status: open`.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt`.
  - All unit tests and apichecks pass cleanly.
- **Greenfield Types Judgement & Finalization (Step 1b)**:
  - Triaged all 5 `judgement_queue.yaml` entries for `BillingProjectBillingInfo`.
  - Resolved `identity-multi-pattern` as accepted: confirmed canonical pattern `projects/{project}/billingInfo`.
  - Resolved `identity-server-generated-id` as edited: `BillingProjectBillingInfo` is a singleton child under `projects/{project}/billingInfo`; removed inapplicable `ResourceID` from Spec and confirmed `BillingProjectBillingInfoIdentity` implements `identity.IdentityV2`.
  - Resolved `verify-resource-docs-link` as edited: updated link to `https://cloud.google.com/billing/docs/reference/rest/v1/ProjectBillingInfo`.
  - Resolved `possible-reference-by-description-loose` on `billingAccountName` as edited: replaced with `BillingAccountRef *BillingAccountRef` (`apis/billing/v1alpha1`).
  - Resolved `untriaged-bulk-generation` as edited.
  - Re-ran `apis/billing/generate.sh`, updated CRDs and deepcopy.
  - Updated `tests/apichecks/testdata/exceptions/alpha-missingfields.txt` via `WRITE_GOLDEN_OUTPUT=1 go test ./tests/apichecks -run TestCRDFieldPresenceInTestsForAlpha`.
  - All tests (`apis/billing/...`, `tests/apichecks/...`) pass cleanly.
