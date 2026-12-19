# DialogflowCXIntent Controller Learnings

## Service-Generated Resource ID
`DialogflowCXIntent` uses server-assigned UUIDs.
Reconciler logic adheres to the 4 service-generated ID rules:
- `Find()` pre-checks `!a.id.HasIdentitySpecified()` and returns `false, nil` without calling API when empty.
- `Create()` does not pass `resource.Name` in request body, letting GCP assign the UUID.
- On create success, `parsedID.FromExternal(created.GetName())` sets the server-assigned UUID in `a.id.Intent`.
- Populates both `status.name` and `status.externalRef` on status updates.

## Labels Reconciliation
Brownfield resource maps GCP labels from `metadata.labels` via `label.GCPLabels(u)`.
Uses `common.CompareBrownfieldSpecAndLabels` with `"labels"` to reconcile both spec fields and metadata labels, avoiding spurious diffs and correctly populating `UpdateMask`.

## Server-Default Fields (Priority)
Server defaults `priority` to `500000` if not specified in spec.
`common.CompareBrownfieldSpecAndLabels` adopts the actual server default into desired state before diffing, preventing spurious updates and ensuring 0-write re-reconciliation.

## Endpoint & Client
GAPIC REST client (`cx.NewIntentsRESTClient`) with `{location}-dialogflow.googleapis.com` endpoint cleanly aligns with MockGCP and real GCP recording.
