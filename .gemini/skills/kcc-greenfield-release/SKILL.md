---
name: kcc-greenfield-release
description: Release a KCC greenfield resource kind at the end of the kcc-greenfield workflow by verifying fixture evidence and parent fields, then removing the kind from BLOCKED_KINDS.
---

# Release a greenfield kind

Use this skill for the final `release` step of `.agents/graphs/kcc-greenfield.yaml`, after types, controller, MockGCP, and MockGCP alignment have already completed for `<Kind>`.

For finished legacy kinds on `BLOCKED_KINDS` outside a greenfield workflow (which still need real-GCP recording and MockGCP alignment), use `.gemini/skills/release-blocked-kind/SKILL.md` instead.

## Steps

### 1. Check fixture evidence

Check that every fixture of `<Kind>` under `pkg/test/resourcefixture/testdata/basic/` has a real-GCP `_http.log`, an `_audit_probe.log`, and an `_http_mock.log`.

If any file is missing, don't change anything: make no commit, and list what's missing.

### 2. Parent fields

Check where the kind sits in the GCP hierarchy so parent-field mismatches are caught before release.

1. Find the kind's resource pattern. It is the `gcpurls.Template` in `apis/<service>/<version>/<kind_lowercase>_identity.go` or `<kind_lowercase>_identity.generated.go`. If the file has no template, use `status.externalRef` in a fixture's golden object.
2. Decide whether the kind is a child resource. It is one if the pattern has a `<collection>/{id}` pair between the root and the kind's own collection. The root is `projects/{project}`, `folders/{folder}` or `organizations/{organization}`, plus `locations/{location}` if the pattern has it. For example, `projects/{project}/locations/{location}/agents/{agent}/webhooks/{webhook}` is a child of an agent. If the pattern has some other root, stop and say so.
3. A child resource's `<Kind>Spec` has exactly one hierarchy field, a required `parentRef`. It has no `projectRef`, `folderRef`, `organizationRef`, `location`, `region` or `zone`. This is Case B of `.gemini/skills/kcc-direct-greenfield-types-implementer/judgement/references/PARENT_AND_IDENTITY.md`.
4. A kind directly under the root keeps its root reference (`projectRef`, `folderRef` or `organizationRef`), and `location` if the pattern has one. There is nothing more to check.

If a child resource fails step 3, don't change anything: make no commit, and report its resource pattern and the spec's hierarchy fields. Don't change the types to make it pass: reshaping a kind's API is its own change, with its own review.

### 3. Remove the kind from `BLOCKED_KINDS`

Remove `"<Kind>"` from the `BLOCKED_KINDS=( ... )` array in `dev/tasks/build-release-bundle`. Change nothing else.

## PR release note

Include this release note block in the PR description:

```release-note
New Alpha Resources (Direct Reconciler): `<Kind>`
```
