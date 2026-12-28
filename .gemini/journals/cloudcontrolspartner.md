# Cloud Controls Partner (cloudcontrolspartner.cnrm.cloud.google.com)

## CloudcontrolspartnerCustomer

- **Proto service**: `google.cloud.cloudcontrolspartner.v1`
- **Resource pattern**: `organizations/{organization}/locations/{location}/customers/{customer}`
- **Parent**: `organizations/{organization}/locations/{location}`
  - No shared `OrganizationAndLocationRef` exists; following the established pattern across `advisorynotifications`, `securityposture`, `cloudsecuritycompliance`, and `securitycentermanagement`, `OrganizationRef` and `Location` are kept as top-level parent fields in `Spec`.
- **Identity**:
  - `CustomerIdentity` has format `organizations/{organization}/locations/{location}/customers/{customer}`.
  - Handled via `identity.IdentityV2`.
- **Fields & Mappings**:
  - `displayName`: Required string in `Spec`.
  - `customerOnboardingState`, `isOnboarded`, `organizationDomain`: Output-only fields in `ObservedState`.
