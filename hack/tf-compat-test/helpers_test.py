#!/usr/bin/env python3
# Copyright 2026 Google LLC
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#      http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

import json
import os
import subprocess
import sys
import tempfile
import unittest

import helpers


class HelpersTest(unittest.TestCase):
    def test_render_text_quotes_only_bare_org_and_folder_ids(self):
        src = (
            "metadata:\n"
            "  name: res-${uniqueId}\n"
            "  annotations:\n"
            "    cnrm.cloud.google.com/organization-id: ${TEST_ORG_ID}\n"
            "spec:\n"
            "  bareFolder: ${TEST_FOLDER_ID}\n"
            "  alreadyQuoted: \"${TEST_ORG_ID}\"\n"
            "  prefixed: organizations/${TEST_ORG_ID}\n"
            "  quotedPrefixed: \"organizations/${TEST_ORG_ID}/locations/global\"\n"
            "  folderPrefixed: folders/${TEST_FOLDER_ID}\n"
            "  project: ${projectId}\n"
        )
        out = helpers.render_text(src, {
            "uniqueId": "u1",
            "projectId": "my-proj",
            "TEST_ORG_ID": "123450001",
            "TEST_FOLDER_ID": "123451001",
        })
        self.assertIn('organization-id: "123450001"', out)
        self.assertIn('bareFolder: "123451001"', out)
        self.assertIn('alreadyQuoted: "123450001"', out)
        self.assertIn("prefixed: organizations/123450001", out)
        self.assertIn('quotedPrefixed: "organizations/123450001/locations/global"', out)
        self.assertIn("folderPrefixed: folders/123451001", out)
        self.assertNotIn('""', out)
        self.assertEqual(helpers.find_unresolved(out), [])
        if helpers.yaml is not None:
            parsed = helpers.yaml.safe_load(out)
            self.assertEqual(parsed["metadata"]["annotations"]["cnrm.cloud.google.com/organization-id"], "123450001")
            self.assertEqual(parsed["spec"]["bareFolder"], "123451001")
            self.assertEqual(parsed["spec"]["quotedPrefixed"], "organizations/123450001/locations/global")

    def test_find_reconcile_end_respects_timestamp_and_min_rv(self):
        records = [
            {
                "timestamp": "2026-12-13T07:00:01Z",
                "event": "reconcile_end",
                "kind": "ComputeBackendService",
                "namespace": "ns1",
                "name": "bs1",
                "resourceVersion": "40",
            },
            {
                "timestamp": "2026-12-13T07:00:05Z",
                "event": "reconcile_end",
                "kind": "ComputeBackendService",
                "namespace": "ns1",
                "name": "bs1",
                "resourceVersion": "40",
            },
            {
                "timestamp": "2026-12-13T07:00:08Z",
                "event": "reconcile_end",
                "kind": "ComputeBackendService",
                "namespace": "ns1",
                "name": "bs1",
                "resourceVersion": "42",
            },
        ]
        # Pre-touch RV (40) is rejected even though its timestamp is after cutoff.
        match = helpers.find_reconcile_end(
            records, "ComputeBackendService", "ns1", "bs1",
            after_ts="2026-12-13T07:00:04Z", min_rv="41",
        )
        self.assertIsNotNone(match)
        self.assertEqual(match["resourceVersion"], "42")

        none_match = helpers.find_reconcile_end(
            records, "ComputeBackendService", "ns1", "bs1",
            after_ts="2026-12-13T07:00:09Z", min_rv="42",
        )
        self.assertIsNone(none_match)

    @unittest.skipIf(helpers.yaml is None, "PyYAML not installed")
    def test_match_crds_by_kind_ignores_descriptions_and_selects_primary_multidoc(self):
        with tempfile.TemporaryDirectory() as td:
            # CRD whose description mentions ComputeBackendService but whose kind is OtherKind.
            with open(os.path.join(td, "other.yaml"), "w", encoding="utf-8") as f:
                f.write(
                    "apiVersion: apiextensions.k8s.io/v1\n"
                    "kind: CustomResourceDefinition\n"
                    "spec:\n"
                    "  names:\n"
                    "    kind: OtherKind\n"
                    "  versions:\n"
                    "  - name: v1beta1\n"
                    "    schema:\n"
                    "      openAPIV3Schema:\n"
                    "        description: |\n"
                    "          kind: ComputeBackendService\n"
                )
            target_crd = os.path.join(td, "bs.yaml")
            with open(target_crd, "w", encoding="utf-8") as f:
                f.write(
                    "apiVersion: apiextensions.k8s.io/v1\n"
                    "kind: CustomResourceDefinition\n"
                    "spec:\n"
                    "  names:\n"
                    "    kind: ComputeBackendService\n"
                )
            found = helpers.match_crds_by_kind(td, ["ComputeBackendService"])
            self.assertEqual(found, {"ComputeBackendService": target_crd})

            create_path = os.path.join(td, "create.yaml")
            with open(create_path, "w", encoding="utf-8") as f:
                f.write(
                    "apiVersion: compute.cnrm.cloud.google.com/v1beta1\n"
                    "kind: ComputeHealthCheck\n"
                    "metadata:\n"
                    "  name: hc-1\n"
                    "---\n"
                    "apiVersion: compute.cnrm.cloud.google.com/v1beta1\n"
                    "kind: ComputeBackendService\n"
                    "metadata:\n"
                    "  name: bs-1\n"
                )
            self.assertEqual(
                helpers.select_primary_ref(create_path, "ComputeBackendService"),
                ("ComputeBackendService", "bs-1"),
            )
            self.assertEqual(
                helpers.extract_fixture_kinds([create_path]),
                ["ComputeBackendService", "ComputeHealthCheck"],
            )

    @unittest.skipIf(helpers.yaml is None, "PyYAML not installed")
    def test_apply_reconciler_annotation_only_targets_matching_kind(self):
        src = (
            "apiVersion: compute.cnrm.cloud.google.com/v1beta1\n"
            "kind: ComputeHealthCheck\n"
            "metadata:\n"
            "  name: hc-1\n"
            "---\n"
            "apiVersion: compute.cnrm.cloud.google.com/v1beta1\n"
            "kind: ComputeBackendService\n"
            "metadata:\n"
            "  name: bs-1\n"
            "  annotations:\n"
            "    existing: keep\n"
        )
        # default leaves YAML unchanged
        self.assertEqual(helpers.apply_reconciler_annotation(src, "ComputeBackendService", "default"), src)

        # direct annotates only ComputeBackendService while preserving existing annotations
        out = helpers.apply_reconciler_annotation(src, "ComputeBackendService", "direct")
        docs = list(helpers.yaml.safe_load_all(out))
        self.assertNotIn("annotations", docs[0]["metadata"])
        self.assertEqual(docs[1]["metadata"]["annotations"]["existing"], "keep")
        self.assertEqual(docs[1]["metadata"]["annotations"]["alpha.cnrm.cloud.google.com/reconciler"], "direct")

    def test_wait_reconcile_expected_reconciler_mismatch_exits_4(self):
        script = os.path.join(os.path.dirname(__file__), "helpers.py")
        with tempfile.TemporaryDirectory() as td:
            log_path = os.path.join(td, "reconcile.jsonl")
            with open(log_path, "w", encoding="utf-8") as f:
                f.write(json.dumps({
                    "timestamp": "2026-12-13T07:00:08Z",
                    "event": "reconcile_end",
                    "kind": "ComputeBackendService",
                    "namespace": "ns1",
                    "name": "bs1",
                    "resourceVersion": "42",
                    "reconciler": "tf",
                }) + "\n")
            base_cmd = [
                sys.executable, "-B", script, "wait-reconcile",
                "--log", log_path,
                "--kind", "ComputeBackendService",
                "--namespace", "ns1",
                "--name", "bs1",
                "--after", "2026-12-13T07:00:04Z",
                "--min-rv", "41",
                "--timeout", "5",
            ]
            p_mismatch = subprocess.run(
                base_cmd + ["--expected-reconciler", "direct"],
                capture_output=True, text=True,
            )
            self.assertEqual(p_mismatch.returncode, 4, p_mismatch.stderr)
            self.assertIn("expected reconciler 'direct'", p_mismatch.stderr)

            p_match = subprocess.run(
                base_cmd + ["--expected-reconciler", "tf"],
                capture_output=True, text=True,
            )
            self.assertEqual(p_match.returncode, 0, p_match.stderr)


if __name__ == "__main__":
    unittest.main()
