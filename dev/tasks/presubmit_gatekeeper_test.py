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

"""Tests for dev/tasks/presubmit-gatekeeper. Run: python3 dev/tasks/presubmit_gatekeeper_test.py"""

import importlib.machinery
import importlib.util
import os
import sys
import unittest

sys.dont_write_bytecode = True
_HERE = os.path.dirname(os.path.abspath(__file__))
_loader = importlib.machinery.SourceFileLoader(
    "presubmit_gatekeeper", os.path.join(_HERE, "presubmit-gatekeeper")
)
_spec = importlib.util.spec_from_loader("presubmit_gatekeeper", _loader)
gk = importlib.util.module_from_spec(_spec)
_loader.exec_module(gk)

STATIC_JOBS = ["plan-tests", "prepare-test-matrix", "unit-tests-operator", "tests-e2e-direct-iam"]
MATRIX_SPECS = [
    ("priority-e2e-fixtures-", 1),
    ("tests-e2e-fixtures-", 1),
    ("tests-e2e-samples-", 1),
    ("tests-scenarios-", 1),
    ("unit-tests-", 1),
    ("fuzz-roundtrippers-", 1),
]


def make_job(name, status="completed", conclusion="success", jid=None):
    return {
        "id": jid or abs(hash(name)) % 100000,
        "name": name,
        "status": status,
        "conclusion": conclusion if status == "completed" else None,
        "html_url": f"https://github.com/org/repo/actions/runs/1/job/{name}",
    }


def all_green_jobs():
    return [
        make_job("presubmit-gatekeeper", status="in_progress"),
        make_job("plan-tests"),
        make_job("prepare-test-matrix"),
        make_job("unit-tests-operator"),
        make_job("tests-e2e-direct-iam"),
        make_job("priority-e2e-fixtures-apikeys"),
        make_job("tests-e2e-fixtures-fast-1-of-12"),
        make_job("tests-e2e-samples-all"),
        make_job("tests-scenarios-all"),
        make_job("unit-tests-1-of-4"),
        make_job("fuzz-roundtrippers-1-of-8"),
    ]


class FakeClock:
    def __init__(self):
        self.now = 0.0
        self.sleeps = []

    def monotonic(self):
        return self.now

    def sleep(self, sec):
        self.sleeps.append(sec)
        self.now += sec


class PresubmitGatekeeperTest(unittest.TestCase):

    def run_monitor(self, snapshots, run_attempt=1, deadline_seconds=1000.0):
        idx = {"i": 0}
        clock = FakeClock()
        logs = []

        def fetch():
            i = idx["i"]
            idx["i"] += 1
            snap = snapshots[min(i, len(snapshots) - 1)]
            if isinstance(snap, Exception):
                raise snap
            return snap

        rc = gk.monitor(
            fetch,
            self_job_name="presubmit-gatekeeper",
            expected_static_jobs=STATIC_JOBS,
            expected_matrix_prefixes=MATRIX_SPECS,
            run_attempt=run_attempt,
            fast_poll_seconds=5.0,
            fast_phase_seconds=20.0,
            poll_seconds=10.0,
            settle_seconds=5.0,
            rerun_grace_seconds=5.0,
            deadline_seconds=deadline_seconds,
            max_consecutive_errors=3,
            sleep_fn=clock.sleep,
            monotonic_fn=clock.monotonic,
            log_fn=logs.append,
        )
        return rc, idx["i"], clock, logs

    def test_waits_through_stage0_stage1_stage2_and_confirms(self):
        # Poll 1: t=0, only plan-tests in_progress + self
        snap1 = [
            make_job("presubmit-gatekeeper", status="in_progress"),
            make_job("plan-tests", status="in_progress"),
        ]
        # Poll 2: Danger Window #1 — plan-tests completed, Stage 1 jobs not materialized yet!
        snap2 = [
            make_job("presubmit-gatekeeper", status="in_progress"),
            make_job("plan-tests", status="completed", conclusion="success"),
        ]
        # Poll 3: Danger Window #2 — Stage 1 + prepare-test-matrix completed, Stage 2 not materialized yet!
        snap3 = [
            make_job("presubmit-gatekeeper", status="in_progress"),
            make_job("plan-tests"),
            make_job("prepare-test-matrix"),
            make_job("unit-tests-operator"),
            make_job("unit-tests-1-of-4"),
            make_job("fuzz-roundtrippers-1-of-8"),
        ]
        # Poll 4: Stage 2 materialized, one fixture job still running
        snap4 = [
            j if j["name"] != "tests-e2e-fixtures-fast-1-of-12"
            else make_job("tests-e2e-fixtures-fast-1-of-12", status="in_progress")
            for j in all_green_jobs()
        ]
        # Poll 5: All completed -> triggers confirmation poll
        # Poll 6: Confirmation poll still all completed -> exit 0!
        snap5 = all_green_jobs()

        rc, polls, _, _ = self.run_monitor([snap1, snap2, snap3, snap4, snap5, snap5])
        self.assertEqual(rc, 0)
        self.assertEqual(polls, 6)

    def test_unit_tests_operator_does_not_satisfy_unit_tests_matrix(self):
        # unit-tests-operator starts with "unit-tests-" but is a static job, not the matrix.
        jobs = [j for j in all_green_jobs() if j["name"] != "unit-tests-1-of-4"]
        ev = gk.evaluate_jobs(jobs, "presubmit-gatekeeper", STATIC_JOBS, MATRIX_SPECS)
        self.assertEqual(ev["missing_matrices"], ["unit-tests-* (0/1)"])

    def test_priority_fixtures_do_not_satisfy_remaining_fixtures_matrix(self):
        # Even with multiple priority fixture jobs present, tests-e2e-fixtures-matrix must
        # independently materialize before gatekeeper can pass.
        jobs = [j for j in all_green_jobs() if j["name"] != "tests-e2e-fixtures-fast-1-of-12"]
        jobs.append(make_job("priority-e2e-fixtures-pubsub"))
        ev = gk.evaluate_jobs(jobs, "presubmit-gatekeeper", STATIC_JOBS, MATRIX_SPECS)
        self.assertEqual(ev["missing_matrices"], ["tests-e2e-fixtures-* (0/1)"])

    def test_scope_none_all_skipped_passes(self):
        jobs = [
            make_job("presubmit-gatekeeper", status="in_progress"),
            make_job("plan-tests", conclusion="success"),
            make_job("prepare-test-matrix", conclusion="skipped"),
            make_job("unit-tests-operator", conclusion="skipped"),
            make_job("tests-e2e-direct-iam", conclusion="skipped"),
            make_job("priority-e2e-fixtures-${{ matrix.service }}", conclusion="skipped", jid=101),
            make_job("tests-e2e-fixtures-${{ matrix.name }}", conclusion="skipped", jid=102),
            make_job("tests-e2e-samples-${{ matrix.service }}", conclusion="skipped"),
            make_job("tests-scenarios-${{ matrix.suite }}", conclusion="skipped"),
            make_job("unit-tests-${{ matrix.shard }}", conclusion="skipped"),
            make_job("fuzz-roundtrippers-${{ matrix.shard }}", conclusion="skipped"),
        ]
        rc, polls, _, _ = self.run_monitor([jobs, jobs])
        self.assertEqual(rc, 0)
        self.assertEqual(polls, 2)

    def test_fail_fast_on_attempt_1_even_while_other_jobs_running(self):
        snap = [
            make_job("presubmit-gatekeeper", status="in_progress"),
            make_job("plan-tests"),
            make_job("prepare-test-matrix", status="in_progress"),
            make_job("unit-tests-1-of-4", status="completed", conclusion="failure"),
        ]
        rc, polls, _, logs = self.run_monitor([snap], run_attempt=1)
        self.assertEqual(rc, 1)
        self.assertEqual(polls, 1)
        self.assertTrue(any("unit-tests-1-of-4: failure" in l for l in logs))
        self.assertTrue(any("Re-run failed jobs" in l for l in logs))

    def test_fail_fast_on_plan_tests_failure(self):
        snap = [
            make_job("presubmit-gatekeeper", status="in_progress"),
            make_job("plan-tests", status="completed", conclusion="failure"),
        ]
        rc, polls, _, _ = self.run_monitor([snap], run_attempt=1)
        self.assertEqual(rc, 1)
        self.assertEqual(polls, 1)

    def test_fail_fast_on_cancelled_or_timed_out_job(self):
        for bad in ("cancelled", "timed_out", "action_required", "startup_failure"):
            snap = [
                make_job("presubmit-gatekeeper", status="in_progress"),
                make_job("plan-tests"),
                make_job("smoketest-with-kind", status="completed", conclusion=bad),
            ]
            rc, polls, _, _ = self.run_monitor([snap], run_attempt=1)
            self.assertEqual(rc, 1, f"expected failure for conclusion={bad}")
            self.assertEqual(polls, 1)

    def test_confirmation_poll_catches_late_materialized_job(self):
        # Poll 1 looks done; Poll 2 (confirmation) discovers a newly appeared pending job!
        snap1 = all_green_jobs()
        snap2 = all_green_jobs() + [make_job("tests-e2e-fixtures-fast-2-of-12", status="queued")]
        snap3 = all_green_jobs() + [make_job("tests-e2e-fixtures-fast-2-of-12", status="completed")]
        rc, polls, _, _ = self.run_monitor([snap1, snap2, snap3, snap3])
        self.assertEqual(rc, 0)
        self.assertEqual(polls, 4)

    def test_rerun_attempt_2_waits_past_brief_stale_failure_and_passes(self):
        # Poll 1 of attempt 2 briefly still shows stale failure; poll 2 transitions to in_progress;
        # polls 3 & 4 succeed.
        stale = [
            j if j["name"] != "priority-e2e-fixtures-apikeys"
            else make_job("priority-e2e-fixtures-apikeys", status="completed", conclusion="failure")
            for j in all_green_jobs()
        ]
        running = [
            j if j["name"] != "priority-e2e-fixtures-apikeys"
            else make_job("priority-e2e-fixtures-apikeys", status="in_progress")
            for j in all_green_jobs()
        ]
        done = all_green_jobs()
        rc, polls, clock, _ = self.run_monitor([stale, running, done, done], run_attempt=2)
        self.assertEqual(rc, 0)
        self.assertEqual(polls, 4)
        self.assertGreaterEqual(clock.sleeps[0], 5.0)  # initial rerun grace

    def test_rerun_gatekeeper_only_still_fails_if_other_job_remains_failed(self):
        still_failed = [
            j if j["name"] != "priority-e2e-fixtures-apikeys"
            else make_job("priority-e2e-fixtures-apikeys", status="completed", conclusion="failure")
            for j in all_green_jobs()
        ]
        rc, polls, _, _ = self.run_monitor([still_failed, still_failed], run_attempt=2)
        self.assertEqual(rc, 1)
        self.assertEqual(polls, 2)

    def test_transient_api_errors_recover_and_persistent_errors_fail(self):
        done = all_green_jobs()
        # 2 transient errors then success -> passes
        rc, _, _, _ = self.run_monitor([RuntimeError("502"), RuntimeError("503"), done, done])
        self.assertEqual(rc, 0)

        # 3 consecutive errors (max_consecutive_errors=3) -> fails
        rc, polls, _, _ = self.run_monitor([RuntimeError("502")] * 5)
        self.assertEqual(rc, 1)
        self.assertEqual(polls, 3)

    def test_deadline_times_out_cleanly(self):
        pending = [make_job("presubmit-gatekeeper", status="in_progress"), make_job("plan-tests", status="in_progress")]
        rc, _, _, logs = self.run_monitor([pending], deadline_seconds=12.0)
        self.assertEqual(rc, 1)
        self.assertTrue(any("Timed out" in l for l in logs))

    def test_fetcher_steps_down_per_page_on_502(self):
        import urllib.error

        seen_urls = []
        logs = []
        fetcher = gk.JobsFetcher(
            api_url="https://api.github.com",
            repo="org/repo",
            run_id=123,
            run_attempt=2,
            token="tok",
            per_page=100,
            sleep_fn=lambda _: None,
            log_fn=logs.append,
        )

        def fake_fetch_page(url):
            seen_urls.append(url)
            if "per_page=100" in url:
                raise urllib.error.HTTPError(url, 502, "Bad Gateway", {}, None)
            return [make_job("plan-tests")], None

        fetcher._fetch_page = fake_fetch_page
        jobs = fetcher.fetch_jobs()
        self.assertEqual(len(jobs), 1)
        self.assertEqual(fetcher.per_page, 50)
        self.assertEqual(len(seen_urls), 2)
        self.assertIn("per_page=100", seen_urls[0])
        self.assertIn("per_page=50", seen_urls[1])
        self.assertTrue(any("Stepping down per_page from 100 to 50" in l for l in logs))

    def test_parse_helpers(self):
        self.assertEqual(gk.parse_static_jobs("a, b , ,c"), ["a", "b", "c"])
        self.assertEqual(
            gk.parse_matrix_prefixes("tests-e2e-fixtures-:2,unit-tests-:1"),
            [("tests-e2e-fixtures-", 2), ("unit-tests-", 1)],
        )
        self.assertEqual(
            gk.parse_next_link(
                '<https://api.github.com/x?page=2>; rel="next", <https://api.github.com/x?page=3>; rel="last"'
            ),
            "https://api.github.com/x?page=2",
        )
        self.assertIsNone(gk.parse_next_link('<https://api.github.com/x?page=1>; rel="prev"'))


if __name__ == "__main__":
    unittest.main()
