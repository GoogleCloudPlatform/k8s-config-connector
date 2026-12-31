# DataplexEntryGroup Spec Field Coverage

| Spec Field | Verified in Create | Verified in Update | Notes |
|---|---|---|---|
| `projectRef` | Yes | N/A (immutable) | Derived from parentRef / projectRef |
| `location` | Yes | N/A (immutable) | Resource URL location (`us-central1`) |
| `resourceID` | Yes | N/A (immutable) | Resource URL entryGroupId |
| `description` | Yes | Yes | Verified against GCP REST and gcloud |
| `displayName` | Yes | Yes | Verified against GCP REST and gcloud |
