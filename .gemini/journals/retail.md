# Retail Service Journal

## RetailCatalog
- Greenfield Step 1a prepopulated via `generate-types` and `generate-identity` for `google.cloud.retail.v2.Catalog`.
- Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}`.
- Added `RetailCatalog` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- Direct controller, fuzzer, and E2E fixtures implemented in Greenfield Step 2.
- The Retail API requires terms of service acceptance via `POST https://retail.googleapis.com/v2alpha/projects/{project}/retailProject:acceptTerms` before catalogs can be accessed or modified.
- Retail Catalog is a pre-existing singleton (`default_catalog`). The API does not have CreateCatalog or DeleteCatalog RPCs; `UpdateCatalog` is used for updating configuration, and delete removes the finalizer without deleting the GCP resource.
- In GCP responses, project numbers may be returned instead of project IDs; `Find()` matches by parsed identity (`Catalog` and `Location`).
- `RetailCatalog` is registered in `IsNonDeletable()` in `pkg/test/httplogreport/fixture/loader.go`.

## RetailCompletionConfig
- Greenfield Step 1a prepopulated via `generate-types`, `generate-identity`, and `generate-mapper` for `google.cloud.retail.v2.CompletionConfig`.
- Resource URL pattern: `projects/{project}/locations/{location}/catalogs/{catalog}/completionConfig`.
- Added `RetailCompletionConfig` to `BLOCKED_KINDS` in `dev/tasks/build-release-bundle`.
- `google.type` added to `generate-mapper` `--service` in `apis/retail/generate.sh` for external proto types (`google.type.Date` in `BigQuerySource`).
- Prepopulated `RetailCompletionConfig` in `apis/retail/judgement_queue.yaml` with open `untriaged-bulk-generation` entry for Step 1b triage.

