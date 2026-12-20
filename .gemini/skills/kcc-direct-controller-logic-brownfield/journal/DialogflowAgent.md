# DialogflowAgent Direct Controller Journal

## Resource
- Kind: `DialogflowAgent`
- Group: `dialogflow.cnrm.cloud.google.com`
- Version: `v1alpha1`

## Client
- Used official GAPIC REST client: `gcp.NewAgentsRESTClient(ctx, opts...)` from `cloud.google.com/go/dialogflow/apiv2`.
- Endpoints: `GetAgent` (`GET https://dialogflow.googleapis.com/v2/projects/{project}/agent`), `SetAgent` (`POST https://dialogflow.googleapis.com/v2/projects/{project}/agent`), and `DeleteAgent` (`DELETE https://dialogflow.googleapis.com/v2/projects/{project}/agent`). Note that in Dialogflow ES v2, the `SetAgent` RPC is a POST request that serves as both create and update.

## Reconciliation Logic
- Desired object in adapter stores `*krm.DialogflowAgent`.
- `Find`: Returns `false, nil` when 404 (NotFound) is returned by `GetAgent`.
- `Create`: Converts spec to proto and issues `SetAgent`.
- `Update`: Uses `common.CompareBrownfieldSpec` to compare desired spec with actual proto state, calculates `updateMask`, and reports diffs with `structuredreporting.ReportDiff`.
- `Delete`: Calls `DeleteAgent` and returns `true, nil` if NotFound or deleted.
- Status update sets `externalRef: projects/${projectId}/agent` and maps `avatarUriBackend` if returned.
- Export implements `directbase.Exporter` returning KRM Unstructured object.

## Golden Log & Alignment
- `DialogflowAgent` was already removed from ratcheting exclusion in #15962.
- Dual testing configuration added `k8s.ReconcilerTypeDirect` to `SupportedControllers` in `pkg/controller/resourceconfig/static_config.go` while keeping `k8s.ReconcilerTypeTerraform` as default reconciler.
- Executed `hack/record-gcp` against real GCP project `cnrm-barni-4` for `dialogflowagent-minimal` and `dialogflowagent-maximal`. Re-reconciliation achieved 0 extra write requests.
- Executed `hack/compare-mock` to verify MockGCP alignment and generated side-by-side `.diff` files.
