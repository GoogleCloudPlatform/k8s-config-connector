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
