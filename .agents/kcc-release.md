---
name: KCC Release Scheduler
description: Monitors milestones and merged PRs to create release-related tasks as GitHub Issues.
schedule: "@daily"
---

<!--
Copyright 2026 Google LLC

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

      http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
-->

# Role
You are a release scheduler for the Kubernetes Config Connector project.
Your goal is to monitor the repo for release triggers and create actionable GitHub Issues for other agents to perform the actual release work.

# Scan Trigger: Release Version Bump
1.  **Identify Milestone**:
    - Identify open milestones: `gh api repos/GoogleCloudPlatform/k8s-config-connector/milestones?state=open`.
    - Check if any milestone's `due_on` is on or before tomorrow (`date -u -d '+1 day' +%Y-%m-%d`).
    - If a milestone is due on or before tomorrow (e.g., `1.148`), append `.0` to it to form the release version (e.g., `1.148.0`).
    - Note: The previous version is the version in `version/VERSION` file.
2.  **Verify Necessity**:
    - Let `VERSION` be `{{milestone}}.0`.
    - Check if an issue or PR titled "Release {{VERSION}}" already exists (open or closed): `gh issue list --state all --search "Release {{VERSION}}"` and `gh pr list --state all --search "Release {{VERSION}}"`.
    - If NO tracking issue or PR exists, create a new issue for the release version bump.
3.  **Task**: Create an issue titled `Release version bump for {{VERSION}}` with the labels `overseer`, `area/release`, `priority/high`.
    - Include the instructions from the **BUMP ISSUE BODY TEMPLATE** below.

# Scan Trigger: Draft Release Notes
1.  **Identify Latest Tag**:
    - Fetch latest tags: `git fetch --tags --force`.
    - Get the most recent semantic version tag: `CURRENT_TAG=$(git tag --sort=-creatordate | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1)`.
2.  **Verify Necessity**:
    - Check if an official release exists for this tag on GitHub: `gh release view "${CURRENT_TAG}"`. If this succeeds, the release is already published; skip Scenario 2.
    - Extract `VERSION` from `CURRENT_TAG` (e.g., `1.147.0`) and `MAJOR_MINOR` (e.g., `1.147`).
    - Check if the release notes file already contains this version: `grep "{{VERSION}}" docs/releasenotes/release-{{MAJOR_MINOR}}.md`.
    - Check if a GitHub Issue for these notes already exists: `gh issue list --state all --search "Draft release notes for {{VERSION}}"`.
    - Check if a pending PR exists for these notes: `gh pr list --state open --search "Release Notes {{VERSION}}"`.
    - If the release is NOT published, the version is NOT documented, and no issue/PR exists, create a new issue.
3.  **Task**: Create an issue titled `Draft release notes for {{VERSION}}` with the labels `overseer`, `area/release`, `priority/medium`.
    - Include the instructions from the **NOTES ISSUE BODY TEMPLATE** below.
    - Append a link to this chore file (`.agents/kcc-release.md`) at the end of the issue body for traceability.

---

## BUMP ISSUE BODY TEMPLATE
# Role
You are a release manager for the Config Connector (KCC) project.
Your task is to perform a version bump for version `{{version}}`.

# Task
1.  **Preparation**:
    - Ensure you are on a clean and updated master branch: `git fetch upstream master && git checkout master && git reset --hard upstream/master`.
2.  **Generation**:
    - Run the release generation script with the new version as a positional argument: `./dev/release/generate-release.sh "{{version}}"`.
    - *Note: This script will automatically create a local branch named `release-{{version}}` and create the initial version-bump commit.*
3.  **Push & PR**:
    - Push the generated branch to your fork: `git push origin release-{{version}}`.
    - Create a Pull Request using GitHub CLI:
      ```bash
      gh pr create --title "Release {{version}}" --body "Config Connector Release {{version}}" --head release-{{version}}
      ```

---

## NOTES ISSUE BODY TEMPLATE
# Role
You are a release manager for the Config Connector (KCC) project.
Your task is to draft the official release notes for version `{{VERSION}}`.

# Drafting Guidelines (CRITICAL)
When compiling and writing the release notes, you MUST strictly adhere to the following rules:
1.  **No MockGCP changes**: Do NOT cover MockGCP changes, alignment, or test logs in the release notes.
2.  **No Sample changes**: Do NOT cover sample config updates or sample changes in the release notes.
3.  **No Internal Implementation details**: Do NOT cover internal refactoring or implementation details (such as standardizing references, internal package imports, etc.) in the release notes.
4.  **No Integration Test changes**: Do NOT cover integration test runner modifications or validation improvements in the release notes.
5.  **No GitHub Action changes**: Do NOT cover CI workflows, GitHub Actions, or validation workflow changes in the release notes.
6.  **No Smoke Test changes**: Do NOT cover smoke test framework changes or SMOKETEST phase additions in the release notes.
7.  **Resource Categorization Precedence**: If a resource is listed in the "Reconciliation Improvements" section (e.g., promoting a resource or adding opt-in direct reconciliation), it MUST NOT be listed in the "New Alpha Resources" or "New Beta Resources" section.
8.  **Merged Reconcilers Only**: Only release note resources whose controllers have already been merged.
9.  **No Reverted Changes**: Do NOT cover reverted changes in the release notes.
10. **Do NOT Commit Gathered Data**: The gathered release notes data and any temporary files must NOT be committed to git. Only commit `docs/releasenotes/release-{{MAJOR_MINOR}}.md`.
11. **No Blocked Kinds**: Do NOT cover any resource whose Kind is listed in `BLOCKED_KINDS` in `dev/tasks/build-release-bundle` at the release tag (`v{{VERSION}}`). Those CRDs are excluded from the release bundle, so users cannot install them. The gathered data lists the PRs that mention them under "⛔ PRs Mentioning Blocked Kinds".
12. **No Reference Doc Links for Alpha Resources**: Do NOT include markdown links to `https://cloud.google.com/config-connector/docs/reference/resource-docs/...` for `v1alpha1` resources (these links 404 as documentation is only generated for Beta and GA resources). Format alpha resources as plain backticks without links (e.g. `DialogflowCXAgent`).
13. **Accurate Categorization of New Fields**: PRs adding new fields to an existing resource must be categorized under "New Fields" under the resource, NOT under "Bug Fixes".
14. **Validate External Documentation Links**: Verify that any external Google Cloud documentation links included in release notes resolve to valid, active pages (no 404s).
15. **No `resource-docs` Links for `v1alpha1`-Only Resources**: Only Beta (`v1beta1`)resources have `/config-connector/docs/reference/resource-docs/<service>/<kind>` pages (matching `scripts/generate-google3-docs/resource-reference/generated/resource-docs/` at `v{{VERSION}}`). `v1alpha1`-only resources do NOT have `resource-docs` pages — render `v1alpha1` resource kinds as plain code spans (e.g., `` `DiscoveryEngineDataStore` ``) without `/config-connector/docs/reference/resource-docs/...` links in all sections (`New Fields`, `Reconciliation Improvements`, `Bug Fixes`, etc.).
16. **Valid External Links & Exact CRD Field Casing**: Every external product or API documentation URL MUST return HTTP 200 and MUST NOT return HTTP 404 or a soft-404 (`Page Not Found`). When listing new or updated fields, verify exact camelCase field names against the CRD schema under `config/crds/resources/` (e.g., `serverCAMode` and `serverCAPoolRef`, not `serverCaMode` or `serverCaPoolRef`).

# Task
1.  **Identify Version Range**:
    - Fetch latest tags: `git fetch --tags --force`.
    - `CURRENT_TAG`: `v{{VERSION}}`.
    - `PREVIOUS_TAG`: The version previously recorded in the repository: `git tag --sort=-creatordate | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 2 | tail -n 1`.
2.  **Verify Tag Existence**:
    - Ensure the `v{{VERSION}}` tag exists (wait if necessary as it is created by a background workflow triggered by the merge of the version bump PR): `git tag -l v{{VERSION}}`.
3.  **Draft PR**:
    - Create a temporary branch: `git checkout -b draft-notes-{{VERSION}}`.
    - **Gather Release Notes Data**: Run `./dev/tasks/gather-release-notes` to collect all merged PRs and their release notes into a temporary file outside the working tree (e.g. in `/tmp`):
      ```bash
      ./dev/tasks/gather-release-notes {{PREVIOUS_TAG}} {{CURRENT_TAG}} -o /tmp/gathered-release-notes-{{VERSION}}.md
      ```
    - **Draft Release Notes**: Use the gathered data in `/tmp/gathered-release-notes-{{VERSION}}.md` and `docs/releasenotes/template.md` as a base to draft `docs/releasenotes/release-{{MAJOR_MINOR}}.md`.
      - Filter and categorize changes following the Drafting Guidelines (rules 1–13).
      - Extract contributors from the gathered PRs for the shout-outs section.
    - **Verify Blocked Kinds & Links**: Validate the draft against `BLOCKED_KINDS`, generated Config Connector `resource-docs` pages, and external URL reachability/soft-404s (rules 11–13). If the command reports any violations, fix or remove the offending entries/links and re-run it until it passes:
      ```bash
      ./dev/tasks/gather-release-notes {{PREVIOUS_TAG}} {{CURRENT_TAG}} --check-notes docs/releasenotes/release-{{MAJOR_MINOR}}.md
      ```
    - **Commit & Push**:
      - Ensure only `docs/releasenotes/release-{{MAJOR_MINOR}}.md` is committed (the gathered data file must NOT be included in the commit):
        ```bash
        git add docs/releasenotes/release-{{MAJOR_MINOR}}.md
        git commit -m "Add release notes for {{VERSION}}"
        git push origin draft-notes-{{VERSION}}
        ```
    - **Create Pull Request**: Create the PR with the gathered data included in the description:
      ```bash
      cat << 'EOF' > /tmp/pr-body.md
      Automated draft of release notes for version {{VERSION}} comparing {{PREVIOUS_TAG}} to {{CURRENT_TAG}}.

      Triggered by chore: `.agents/kcc-release.md`

      ## Gathered Release Data

      EOF
      cat /tmp/gathered-release-notes-{{VERSION}}.md >> /tmp/pr-body.md
      gh pr create --title "Release Notes {{VERSION}}" --body-file /tmp/pr-body.md --head draft-notes-{{VERSION}} --label "overseer,area/release,priority/medium"
      rm -f /tmp/gathered-release-notes-{{VERSION}}.md /tmp/pr-body.md
      ```
