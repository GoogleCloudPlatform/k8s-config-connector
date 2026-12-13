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

import unittest

import analyze


class AnalyzeTest(unittest.TestCase):
    def test_pass_get_only(self):
        res = analyze.analyze_records([
            {"protocol": "HTTP", "method": "POST", "url": "https://oauth2.googleapis.com/token", "status": "200 OK"},
            {"protocol": "HTTP", "method": "GET", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1", "status": "200 OK"},
            {"protocol": "HTTP", "method": "POST", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1:getIamPolicy", "status": "200 OK"},
        ])
        self.assertTrue(res["passed"])
        self.assertEqual(res["read_count"], 2)
        self.assertEqual(res["ok_read_count"], 2)
        self.assertEqual(res["failed_read_count"], 0)
        self.assertEqual(res["mutation_count"], 0)
        self.assertEqual(res["ignored_count"], 1)

    def test_fail_on_patch(self):
        res = analyze.analyze_records([
            {"protocol": "HTTP", "method": "GET", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1", "status": "200 OK"},
            {"protocol": "HTTP", "method": "PATCH", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1", "status": "200 OK"},
        ])
        self.assertFalse(res["passed"])
        self.assertEqual(res["ok_read_count"], 1)
        self.assertEqual(res["mutation_count"], 1)

    def test_fail_on_put_or_post_mutation(self):
        res = analyze.analyze_records([
            {"protocol": "HTTP", "method": "GET", "url": "https://container.googleapis.com/v1beta1/projects/p/locations/us-central1/clusters/c1", "status": "200 OK"},
            {"protocol": "HTTP", "method": "PUT", "url": "https://container.googleapis.com/v1beta1/projects/p/locations/us-central1/clusters/c1", "status": "200 OK"},
        ])
        self.assertFalse(res["passed"])
        self.assertEqual(res["mutation_count"], 1)

    def test_fail_on_zero_reads(self):
        res = analyze.analyze_records([
            {"protocol": "HTTP", "method": "POST", "url": "https://oauth2.googleapis.com/token", "status": "200 OK"},
        ])
        self.assertFalse(res["passed"])
        self.assertEqual(res["ok_read_count"], 0)

    def test_fail_on_403_read(self):
        res = analyze.analyze_records([
            {"protocol": "HTTP", "method": "GET", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1", "status": "403 Forbidden"},
        ])
        self.assertFalse(res["passed"])
        self.assertEqual(res["ok_read_count"], 0)
        self.assertEqual(res["failed_read_count"], 1)

    def test_fail_on_500_read_alongside_200(self):
        res = analyze.analyze_records([
            {"protocol": "HTTP", "method": "GET", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1", "status": "200 OK"},
            {"protocol": "HTTP", "method": "GET", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1", "status": "500 Internal Server Error"},
        ])
        self.assertFalse(res["passed"])
        self.assertEqual(res["ok_read_count"], 1)
        self.assertEqual(res["failed_read_count"], 1)

    def test_fail_on_transport_error_read(self):
        res = analyze.analyze_records([
            {"protocol": "HTTP", "method": "GET", "url": "https://compute.googleapis.com/compute/v1/projects/p/global/backendServices/bs1", "status": "error: dial tcp timeout"},
        ])
        self.assertFalse(res["passed"])
        self.assertEqual(res["ok_read_count"], 0)
        self.assertEqual(res["failed_read_count"], 1)

    def test_grpc_read_vs_mutation_and_error(self):
        ok = analyze.analyze_records([
            {"protocol": "GRPC", "method": "GRPC", "url": "/google.spanner.admin.database.v1.DatabaseAdmin/GetDatabase", "status": "OK"},
        ])
        self.assertTrue(ok["passed"])
        self.assertEqual(ok["ok_read_count"], 1)

        err_read = analyze.analyze_records([
            {"protocol": "GRPC", "method": "GRPC", "url": "/google.spanner.admin.database.v1.DatabaseAdmin/GetDatabase", "status": "error: rpc error: code = PermissionDenied"},
        ])
        self.assertFalse(err_read["passed"])
        self.assertEqual(err_read["ok_read_count"], 0)
        self.assertEqual(err_read["failed_read_count"], 1)

        bad = analyze.analyze_records([
            {"protocol": "GRPC", "method": "GRPC", "url": "/google.spanner.admin.database.v1.DatabaseAdmin/GetDatabase", "status": "OK"},
            {"protocol": "GRPC", "method": "GRPC", "url": "/google.spanner.admin.database.v1.DatabaseAdmin/UpdateDatabase", "status": "OK"},
        ])
        self.assertFalse(bad["passed"])
        self.assertEqual(bad["mutation_count"], 1)


if __name__ == "__main__":
    unittest.main()
