# DialogflowCXEntityType Direct Controller Observation

## Location Endpoint Formatting
For Dialogflow CX resources, regional endpoint formatting uses `{location}-dialogflow.googleapis.com` for all locations including `global` (i.e. `global-dialogflow.googleapis.com`), matching the behavior expected by MockGCP and real GCP endpoints.

## Server-Generated Resource ID and Status
`DialogflowCXEntityType` IDs are server-generated upon creation. The direct controller parses the resource ID from the created resource's `Name` (`projects/{project}/locations/{location}/agents/{agent}/entityTypes/{entityType}`) and sets `status.externalRef` to the full resource name and `status.name` to the short entity type ID.
