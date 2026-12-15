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

"""Unit tests for .agents/scripts/audit-capture.py window computation."""

import datetime as dt
import importlib.machinery
import importlib.util
import os
import sys
import unittest

sys.dont_write_bytecode = True
_HERE = os.path.dirname(os.path.abspath(__file__))
_loader = importlib.machinery.SourceFileLoader("audit_capture", os.path.join(_HERE, "audit-capture.py"))
_spec = importlib.util.spec_from_loader("audit_capture", _loader)
ac = importlib.util.module_from_spec(_spec)
_loader.exec_module(ac)


def _ts(s):
    return dt.datetime.fromisoformat(str(s).replace("Z", "+00:00")).astimezone(dt.timezone.utc)


class AuditCaptureWindowTest(unittest.TestCase):
    def setUp(self):
        self.now = _ts("2026-12-15T12:00:00Z")

    def test_non_compat_mode_preserves_window(self):
        """Non-compat mode keeps existing window behavior unchanged."""
        start = _ts("2026-12-14T10:00:00Z")
        end = _ts("2026-12-14T18:00:00Z")
        out_start, out_end, notes = ac.compute_window(start, end, dates=[], check_compat=False, now=self.now)
        self.assertEqual(out_start, start)
        self.assertEqual(out_end, end)
        self.assertEqual(notes, [])

    def test_non_compat_mode_widens_to_fixture_commit_dates(self):
        """Fixture commit dates move start and end with COMMIT_MARGIN (1 hour)."""
        start = _ts("2026-12-14T10:00:00Z")
        end = _ts("2026-12-14T18:00:00Z")
        dates = [_ts("2026-12-14T08:00:00Z"), _ts("2026-12-14T20:00:00Z")]

        out_start, out_end, notes = ac.compute_window(start, end, dates=dates, check_compat=False, now=self.now)
        self.assertEqual(out_start, _ts("2026-12-14T07:00:00Z"))  # 08:00 - 1h
        self.assertEqual(out_end, _ts("2026-12-14T21:00:00Z"))    # 20:00 + 1h
        self.assertEqual(len(notes), 2)
        self.assertIn("window start moved from 2026-12-14T10:00:00Z to cover the first fixture commit (2026-12-14T08:00:00Z)", notes[0])
        self.assertIn("window end moved from 2026-12-14T18:00:00Z to cover the last fixture commit (2026-12-14T20:00:00Z)", notes[1])

    def test_non_compat_mode_cuts_window_exceeding_max_window(self):
        """Window longer than MAX_WINDOW (14 days) is cut from start."""
        start = _ts("2026-11-20T00:00:00Z")
        end = _ts("2026-12-10T00:00:00Z")  # 20 days span
        out_start, out_end, notes = ac.compute_window(start, end, dates=[], check_compat=False, now=self.now)
        self.assertEqual(out_end, end)
        self.assertEqual(out_start, end - ac.MAX_WINDOW)  # 2026-11-26T00:00:00Z
        self.assertIn("window cut to 14 days, ending 2026-12-10T00:00:00Z", notes[0])

    def test_check_compat_widens_end_to_now_when_end_before_now(self):
        """--check-compat widens end up to now when end < now."""
        # PR with last commit 2 days ago, compat run happens after last commit
        start = self.now - dt.timedelta(days=4)
        end = self.now - dt.timedelta(days=2)
        dates = [start + dt.timedelta(hours=2), end - dt.timedelta(hours=1)]

        out_start, out_end, notes = ac.compute_window(start, end, dates=dates, check_compat=True, now=self.now)
        self.assertEqual(out_start, start)
        self.assertEqual(out_end, self.now)
        self.assertTrue(any("to cover compat verification" in n for n in notes))

    def test_check_compat_widening_respects_max_window_without_pushing_start(self):
        """Widening respects MAX_WINDOW without pushing start past the earliest fixture commit."""
        # Earliest commit was 16 days ago; plan start was 15 days ago.
        earliest_commit = self.now - dt.timedelta(days=16)
        plan_start = self.now - dt.timedelta(days=15)
        last_commit = self.now - dt.timedelta(days=14)
        plan_end = last_commit + dt.timedelta(hours=1)
        dates = [earliest_commit, last_commit]

        # start will move to earliest_commit - 1 hour: 16 days + 1 hour before now.
        expected_start = earliest_commit - ac.COMMIT_MARGIN

        out_start, out_end, notes = ac.compute_window(plan_start, plan_end, dates=dates, check_compat=True, now=self.now)

        # start MUST NOT be pushed forward past expected_start.
        self.assertEqual(out_start, expected_start)
        # end must be capped at start + MAX_WINDOW, which is strictly before now.
        self.assertEqual(out_end, expected_start + ac.MAX_WINDOW)
        self.assertLess(out_end, self.now)
        # Verify no "window cut" note was produced because target_end was capped.
        self.assertFalse(any("window cut" in n for n in notes))
        self.assertTrue(any("to cover compat verification" in n for n in notes))

    def test_check_compat_widens_when_start_is_older_than_max_window(self):
        """When issue start is months old but fixture commit is recent, --check-compat widens end to now."""
        # Issue created 60 days ago; fixture commit occurred 2 days ago; plan_end was set to commit + 1h.
        issue_start = self.now - dt.timedelta(days=60)
        recent_commit = self.now - dt.timedelta(days=2)
        plan_end = recent_commit + dt.timedelta(hours=1)
        dates = [recent_commit]

        out_start, out_end, notes = ac.compute_window(issue_start, plan_end, dates=dates, check_compat=True, now=self.now)

        # end should widen to now rather than being clipped by issue_start + MAX_WINDOW.
        self.assertEqual(out_end, self.now)
        # start should be cut to 14 days ending at now.
        self.assertEqual(out_start, self.now - ac.MAX_WINDOW)
        self.assertTrue(any("to cover compat verification" in n for n in notes))
        self.assertTrue(any("window cut to 14 days" in n for n in notes))

    def test_check_compat_no_op_when_end_already_at_or_after_now(self):
        """When end is already >= now, check_compat does not alter end or add a compat note."""
        start = self.now - dt.timedelta(days=2)
        end = self.now + dt.timedelta(hours=1)
        out_start, out_end, notes = ac.compute_window(start, end, dates=[], check_compat=True, now=self.now)
        self.assertEqual(out_start, start)
        self.assertEqual(out_end, end)
        self.assertEqual(notes, [])

    def test_end_not_after_start_raises_value_error(self):
        """end <= start raises ValueError."""
        start = self.now
        end = self.now - dt.timedelta(hours=1)
        with self.assertRaises(ValueError):
            ac.compute_window(start, end, dates=[], check_compat=False, now=self.now)

    def test_end_not_after_start_raises_value_error_with_check_compat(self):
        """Malformed query with end <= start raises ValueError even with check_compat=True."""
        start = self.now - dt.timedelta(hours=2)
        end = self.now - dt.timedelta(hours=3)
        with self.assertRaises(ValueError):
            ac.compute_window(start, end, dates=[], check_compat=True, now=self.now)

    def test_unsorted_dates_are_sorted(self):
        """compute_window sorts dates so earliest and latest commits are correctly identified."""
        start = _ts("2026-12-14T10:00:00Z")
        end = _ts("2026-12-14T18:00:00Z")
        dates = [_ts("2026-12-14T20:00:00Z"), _ts("2026-12-14T08:00:00Z")]
        out_start, out_end, notes = ac.compute_window(start, end, dates=dates, check_compat=False, now=self.now)
        self.assertEqual(out_start, _ts("2026-12-14T07:00:00Z"))
        self.assertEqual(out_end, _ts("2026-12-14T21:00:00Z"))

    def test_accepts_rfc3339_strings(self):
        """compute_window handles ISO/RFC3339 string parameters seamlessly."""
        start_str = "2026-12-14T00:00:00Z"
        end_str = "2026-12-14T12:00:00Z"
        now_str = "2026-12-15T00:00:00Z"
        dates_str = ["2026-12-14T06:00:00Z"]
        out_start, out_end, notes = ac.compute_window(start_str, end_str, dates=dates_str, check_compat=True, now=now_str)
        self.assertEqual(out_start, _ts(start_str))
        self.assertEqual(out_end, _ts(now_str))
        self.assertTrue(any("to cover compat verification" in n for n in notes))


if __name__ == "__main__":
    unittest.main()
