# IdentityPlatformConfig MockGCP Alignment Journal

## Overview
IdentityPlatformConfig manages Identity Platform project-level configuration via the Identity Toolkit API (`identitytoolkit.googleapis.com`).

## Mock Implementation
- Created `mockgcp/mockidentitytoolkit` implementing the Identity Toolkit v2 API.
- Generated protobuf and grpc-gateway bindings using GAPIC OpenAPI converter (`tools/gapic`) from `identitytoolkit/v2/identitytoolkit-api.json`.
- Implemented `ProjectsServer` (`GetConfigProject`, `UpdateConfigProject`) and `ProjectsIdentityPlatformServer` (`InitializeAuthProjectsIdentityPlatform`).
- Handled path rewriting for `/admin/v2/` URL prefixes to `/v2/` in `NewHTTPMux`.
- Used `fields.UpdateByFieldMask` in `UpdateConfigProject` to properly support granular field mask updates from DCL/HTTP calls.
- Initialized test project `kcc-identity-platform` via `initializeAuth` in mock harness.

## Real GCP Recording Note
- Real GCP recording against `cnrm-barni-4` was attempted. However, the IdentityPlatformConfig test fixture dependencies include a `Folder` under `TEST_FOLDER_ID`, and folder creation fails on the test project org (`organizations/128653134652`) with `403 PERMISSION_DENIED: 'resourcemanager.folders.create' denied on resource '//cloudresourcemanager.googleapis.com/organizations/128653134652'`.
- Querying live GCP endpoints on `cnrm-barni-4` directly verified the API contracts:
  - `POST https://identitytoolkit.googleapis.com/v2/projects/{project}/identityPlatform:initializeAuth` initializes project config.
  - `GET https://identitytoolkit.googleapis.com/admin/v2/projects/{project}/config` returns default initialized config.
  - `PATCH https://identitytoolkit.googleapis.com/admin/v2/projects/{project}/config?updateMask=...` applies masked updates.
- Test fixture manifests (`create.yaml` and `update.yaml`) had invalid fields removed:
  - `subtype: "IDENTITY_PLATFORM"`: not a valid spec field.
  - `forwardInboundCredentials`: not a valid spec field on `blockingFunctions`.
- Fixed `_generated_object_identityplatformconfig.golden.yaml` and verified test cases pass hermetically with mock GCP.
