# Follow `SAMPLE_XXX` format to write the content.

# Delete `SAMPLE_` and its content before publishing the release note.

# Delete the entire header if no updates.

# Run [mdformat](go/mdformat) before publishing this release notes.  

# Drafting Guidelines (CRITICAL):
# 1. Do NOT include MockGCP changes, MockGCP alignment, or mock test logs.
# 2. Do NOT include sample config updates or sample changes.
# 3. Do NOT include internal implementation details or refactoring details.
# 4. Do NOT include integration test or test runner modifications.
# 5. Do NOT include GitHub Action or CI workflow changes.
# 6. Do NOT include smoke test changes or SMOKETEST phase additions.
# 7. If a resource is listed in "Reconciliation Improvements" (e.g. opt-in direct reconciler), it MUST NOT be mentioned in "New Alpha Resources".
# 8. Only release note resources whose controllers have been merged.
# 9. Do NOT include resources whose Kind is in BLOCKED_KINDS in dev/tasks/build-release-bundle; their CRDs are excluded from the release bundle. Verify with `./dev/tasks/gather-release-notes <previous_tag> <current_tag> --check-notes <this file>`.
# 10. Do NOT include reference doc links for v1alpha1 resources (https://cloud.google.com/config-connector/docs/reference/resource-docs/... returns 404 because reference docs only exist for Beta/GA resources). Format alpha resources as plain backticks without links (e.g. `DialogflowCXAgent`).
# 11. PRs adding new fields to an existing resource must be categorized under "New Fields" under the resource, NOT under "Bug Fixes".
# 12. Verify that any external Google Cloud documentation links included in release notes resolve to valid, active pages (no 404s).
# 13. Only Beta (v1beta1) and GA (v1) resources have /config-connector/docs/reference/resource-docs/<service>/<kind> pages (matching scripts/generate-google3-docs/resource-reference/generated/resource-docs/). Do NOT link v1alpha1-only resources to /config-connector/docs/reference/resource-docs/...; render them as plain code spans (e.g. `DiscoveryEngineDataStore`) instead.
# 14. Verify that every external product/API documentation URL returns HTTP 200 (not 404 or soft-404 "Page Not Found") and that field names match exact CRD camelCase under config/crds/resources/. Validate with `./dev/tasks/gather-release-notes <previous_tag> <current_tag> --check-notes <this file>` until all checks pass.

** This version is not yet released; this document is gathering release notes
for the future release **

*   Special shout-outs to ... for their contributions to this release. TODO:
    list contributors with `git log v1.128.0... | grep Merge | grep from | awk
    '{print $6}' | cut -d '/' -f 1 | sort | uniq`.

## Announcement

### SAMPLE_Simplified and More Reliable Resource Development

*   We launched a major improvement to the Config Connector resource
    development! Our new approach significantly enhances reliability and
    provides a more native Kubernetes experience. Learn more in our
    [guide](https://github.com/GoogleCloudPlatform/k8s-config-connector/tree/master/docs/develop-resources)

## New Beta Resources (Direct Reconciler):

*   [`SAMPLE_BigQueryConnectionConnection`](https://cloud.google.com/config-connector/docs/reference/resource-docs/bigqueryconnection/bigqueryconnectionconnection)
    (This is a sample, your actual release note should not contain `SAMPLE_`,
    otherwise it will be deleted)

    *   Manage
        [connections](https://cloud.google.com/bigquery/docs/working-with-connections)
        to connect to Google services and external data sources

## New Alpha Resources (Direct Reconciler):

*   `SAMPLE_KMSAutokeyConfig` (This is a sample, your actual release note should
    not contain `SAMPLE_`, otherwise it will be deleted)

    *   Manage the
        [KMS auto key](https://cloud.google.com/kms/docs/autokey-overview) which
        simplifies the CMEKs provisioning and assignment.

## New Fields:

*   [`SAMPLE_AlloyDBInstance`](https://cloud.google.com/config-connector/docs/reference/resource-docs/alloydb/alloydbinstance)
    (This is a sample, your actual release note should not contain `SAMPLE_`,
    otherwise it will be deleted)

    *   Added `spec.networkConfig.enableOutboundPublicIp` field.
    *   Added `status.outboundPublicIpAddresses` field.

## Reconciliation Improvements

We have added support for direct reconciliation to more resources, with opt-in
behaviour. The API is unchanged. To use the direct reconciler, add the
`alpha.cnrm.cloud.google.com/reconciler: direct` annotation to the corresponding
Config Connector object. The following resources now have direct reconciliation
support (and we list some of the issues that this fixes):

*   [`SAMPLE_SQLInstance`](https://github.com/GoogleCloudPlatform/k8s-config-connector/tree/master/pkg/test/resourcefixture/testdata/basic/sql/v1beta1/sqlinstance)
    (This is a sample, your actual release note should not contain `SAMPLE_`,
    otherwise it will be deleted)

    *   Fix the upgrade and downgrade issue between ENTERPRISE and
        ENTERPRISE_PLUS.
    *   Supports "creating from clone" via `spec.cloneSource`

## New features:

*   SAMPLE_Add cluster mode ... (This is a sample, your actual release note
    should not contain `SAMPLE_`, otherwise it will be deleted)

    *   User can configure the ControllerReconciler object (Alpha) to set the
        rate-limit for all their cnrm manager controllers in the cluster. This
        example shows how to set up the configuration.

## Bug Fixes:

*   [SAMPLE_Issue 3007](https://github.com/GoogleCloudPlatform/k8s-config-connector/pull/3007)
    ComputeBackendService cannot refer clientTLSPolicy due to invalid format
    (This is a sample, your actual release note should not contain `SAMPLE_`,
    otherwise it will be deleted)
