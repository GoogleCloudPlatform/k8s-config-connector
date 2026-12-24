# DialogflowCXIntent MockGCP Journal

## Overview
Added MockGCP support for `DialogflowCXIntent` (`dialogflowcx.cnrm.cloud.google.com/v1alpha1`).

## Details & Learnings
- **Service Package**: Implemented under `mockgcp/mockdialogflow/cxintent.go`.
- **GRPC & HTTP Gateway**: `cxpb.RegisterIntentsServer` and `RegisterCXIntentsHandler` registered in `mockgcp/mockdialogflow/service.go`.
- **Endpoints Mapped**:
  - `POST /v3/projects/{project}/locations/{location}/agents/{agent}/intents`
  - `GET /v3/projects/{project}/locations/{location}/agents/{agent}/intents/{intent}`
  - `PATCH /v3/projects/{project}/locations/{location}/agents/{agent}/intents/{intent}`
  - `DELETE /v3/projects/{project}/locations/{location}/agents/{agent}/intents/{intent}`
  - `GET /v3/projects/{project}/locations/{location}/agents/{agent}/intents`
- **Defaults**: Default priority `500000` set if unset or 0.
- **Ratcheting**: Removed `DialogflowCXIntent` from `tests/e2e/ratcheting.go` exclusion list.
- **Mock Service Harness**: Added `DialogflowCXIntent` to supported mock cases in `config/tests/samples/create/harness.go`.
- **Real GCP Baseline**: Recorded against real GCP project `cnrm-barni-4` via `hack/record-gcp`.
