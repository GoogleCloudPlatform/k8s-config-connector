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

"""Deterministic evidence capture for KCC controller, MockGCP, migration, and TF field PRs.

Reads the search plan an agent wrote (audit-query.yaml), widens it so it
cannot hide anything, and writes what it found:

  - the PR's E2E fixtures, which files changed in the PR, and the RPCs
    their _http.log (and _http_old_controller.log, if present) files
    record (plus, with --migration, the four _http_migration_phase*.log
    files and _migration_diffs.json from TestMigrationToDirect);
  - Cloud Audit Log entries in the recording project for the plan's
    window and searches, plus a search per mutating gRPC method the logs
    record (derived here, not by the agent);
  - harness audit probe markers (RESOURCE_ACTUATED_AND_VERIFIED) per fixture;
  - optional upgrade backward-compatibility markers (COMPAT_UPGRADE_VERIFIED);
  - a cross-check: each mutation the logs record against the audit
    entries for it.

It judges nothing: the analysis is the agent's, from this file. It never
writes to GCP or GitHub.

usage: audit-capture.py --query audit-query.yaml --out audit-capture.md
                        [--json audit-capture.json] [--repo .]
                        [--base refs/factory/pr/base] [--fixtures DIR ...]
                        [--code-paths PATH1,PATH2,...] [--check-compat]
                        [--migration]
"""
import argparse
import datetime as dt
import json
import os
import re
import subprocess
import sys
from collections import Counter, defaultdict

import yaml

FIXTURE_ROOT = "pkg/test/resourcefixture/testdata/"
MAX_WINDOW = dt.timedelta(days=14)
COMMIT_MARGIN = dt.timedelta(hours=1)
MAX_SEARCHES = 40
LIMIT = 1000
SAFE = re.compile(r"^[A-Za-z0-9._/\-]{3,200}$")
REQ = re.compile(r"^(GET|POST|PATCH|PUT|DELETE|GRPC) (\S+)")
HTTP_STATUS = re.compile(r"^(\d{3}) [A-Za-z]")
GRPC_ERR = re.compile(r"^error: rpc error: code = (\w+)")
CODES = ["OK", "Canceled", "Unknown", "InvalidArgument", "DeadlineExceeded", "NotFound",
         "AlreadyExists", "PermissionDenied", "ResourceExhausted", "FailedPrecondition",
         "Aborted", "OutOfRange", "Unimplemented", "Internal", "Unavailable", "DataLoss",
         "Unauthenticated"]
MIGRATION_PHASE_LOGS = [
    ("phase1", "_http_migration_phase1_legacy_create.log"),
    ("phase2", "_http_migration_phase2_legacy_re-reconciliation.log"),
    ("phase3", "_http_migration_phase3_direct_takeover.log"),
    ("phase4", "_http_migration_phase4_direct_re-reconciliation.log"),
]
MIGRATION_DIFFS_FILE = "_migration_diffs.json"
# Matches the read-only POST exceptions in tests/e2e/migration_test.go.
READ_ONLY_POST_MARKERS = (
    ":getSyncAuthorization",
    "/listNetworkEndpoints",
    "/listPerInstanceConfigs",
)
DIRECT_RECONCILER_ANNOTATION = "alpha.cnrm.cloud.google.com/reconciler: direct"


def ts(s):
    return dt.datetime.fromisoformat(str(s).replace("Z", "+00:00")).astimezone(dt.timezone.utc)


def iso(t):
    return t.strftime("%Y-%m-%dT%H:%M:%SZ")


def git(repo, *args):
    return subprocess.run(["git", "-C", repo, *args], check=True, capture_output=True, text=True).stdout


def fixtures_of(repo, base):
    names = git(repo, "diff", "--name-only", f"{base}...HEAD", "--", FIXTURE_ROOT).split()
    by_dir = defaultdict(list)
    for n in names:
        by_dir[os.path.dirname(n)].append(os.path.basename(n))
    dirs = [d for d in sorted(by_dir) if os.path.isdir(os.path.join(repo, d))]
    return dirs, {d: sorted(by_dir[d]) for d in dirs}


def commit_dates(repo, base, paths):
    if not paths:
        return []
    out = git(repo, "log", "--format=%aI", f"{base}..HEAD", "--", *paths).split()
    return sorted(ts(x) for x in out)


def parse_log(path):
    """The RPCs of an _http.log: phase, verb, target, outcome."""
    calls, phase, cur = [], "", None
    for line in open(path, encoding="utf-8", errors="replace"):
        line = line.rstrip("\n")
        if line.startswith("# Phase:"):
            phase = line.split(":", 1)[1].strip()
            continue
        m = REQ.match(line)
        if m and (cur is None or cur.get("outcome")):
            cur = {"phase": phase, "verb": m.group(1), "target": m.group(2), "outcome": ""}
            calls.append(cur)
            continue
        if cur is None or cur["outcome"]:
            continue
        if cur["verb"] == "GRPC":
            if line == "OK":
                cur["outcome"] = "OK"
            elif GRPC_ERR.match(line):
                cur["outcome"] = GRPC_ERR.match(line).group(1)
        else:
            m = HTTP_STATUS.match(line)
            if m:
                cur["outcome"] = m.group(1)
    return calls


def is_mutation(c):
    if c["verb"] in ("POST", "PATCH", "PUT", "DELETE"):
        return True
    if c["verb"] != "GRPC":
        return False
    method = c["target"].rsplit("/", 1)[-1]
    return not c["target"].startswith("/google.longrunning.") and not method.startswith(("Get", "List"))


def is_readonly_post(c):
    return c["verb"] == "POST" and any(m in c["target"] for m in READ_ONLY_POST_MARKERS)


def is_migration_write(c):
    """Matches the read-only check in tests/e2e/migration_test.go for phases 3 and 4."""
    if c["verb"] == "GET":
        return False
    if is_readonly_post(c):
        return False
    if c["verb"] == "GRPC":
        return "/Get" not in c["target"] and "/List" not in c["target"]
    return True


def has_direct_annotation(fixture_dir):
    cp = os.path.join(fixture_dir, "create.yaml")
    if not os.path.exists(cp):
        return False
    with open(cp, encoding="utf-8", errors="replace") as f:
        return DIRECT_RECONCILER_ANNOTATION in f.read()


def parse_migration_diffs(path):
    """Read _migration_diffs.json and extract entries with isNewObject: false."""
    try:
        with open(path, encoding="utf-8", errors="replace") as f:
            data = json.load(f)
    except Exception as exc:
        return {"entries": None, "takeover_diffs": None, "error": str(exc)}
    if data is None:
        data = []
    if not isinstance(data, list):
        return {"entries": None, "takeover_diffs": None, "error": f"expected JSON array, got {type(data).__name__}"}
    takeover = [
        {
            "controller": e.get("controller", ""),
            "resource": e.get("resource", ""),
            "fields": [fld.get("id", "") for fld in (e.get("fields") or []) if isinstance(fld, dict)],
        }
        for e in data
        if isinstance(e, dict) and e.get("isNewObject") is False
    ]
    return {"entries": len(data), "takeover_diffs": takeover, "error": None}


def grpc_method_name(target):
    return target.strip("/").replace("/", ".")


def rest_path(url):
    """host and the last path segments of a REST call, without the query."""
    host, _, path = url.split("?", 1)[0].split("://", 1)[-1].partition("/")
    return host.split(":")[0] + " .../" + "/".join(path.split("/")[-3:])


def ok(outcome):
    return outcome in ("OK",) or (outcome.isdigit() and outcome.startswith("2"))


def query_audit(project, start, end, clause):
    flt = (f'logName:"cloudaudit.googleapis.com" AND timestamp>="{iso(start)}" '
           f'AND timestamp<="{iso(end)}" AND {clause}')
    cmd = ["gcloud", "logging", "read", flt, f"--project={project}", f"--limit={LIMIT}", "--format=json"]
    p = subprocess.run(cmd, capture_output=True, text=True)
    if p.returncode != 0:
        return flt, None, p.stderr.strip().splitlines()[-1:] or ["gcloud failed"]
    out = []
    for e in json.loads(p.stdout or "[]"):
        pp = e.get("protoPayload", {})
        st = pp.get("status") or {}
        out.append({
            "timestamp": e.get("timestamp", ""),
            "log": e.get("logName", "").rsplit("%2F", 1)[-1],
            "service": pp.get("serviceName", ""),
            "method": pp.get("methodName", ""),
            "resource": pp.get("resourceName", ""),
            "code": CODES[st.get("code", 0)] if isinstance(st.get("code", 0), int) and st.get("code", 0) < len(CODES) else str(st.get("code")),
            "message": (st.get("message") or "")[:200],
            "principal": (pp.get("authenticationInfo") or {}).get("principalEmail", ""),
        })
    return flt, out, None


def query_markers(project, start, end, test_key):
    flt = (f'logName="projects/{project}/logs/kcc-e2e-actuation-audit" AND timestamp>="{iso(start)}" '
           f'AND timestamp<="{iso(end)}" AND jsonPayload.testKey="{test_key}"')
    cmd = ["gcloud", "logging", "read", flt, f"--project={project}", "--limit=200", "--format=json"]
    p = subprocess.run(cmd, capture_output=True, text=True)
    if p.returncode != 0:
        return flt, None, p.stderr.strip().splitlines()[-1:] or ["gcloud failed"]
    out = []
    for e in json.loads(p.stdout or "[]"):
        j = e.get("jsonPayload", {})
        out.append({"timestamp": e.get("timestamp", ""), "event": j.get("event", ""), "gvk": j.get("gvk", ""),
                    "resourceName": j.get("resourceName", ""), "probedUrls": j.get("probedUrls") or []})
    return flt, out, None


def all_calls(log_entry):
    return (log_entry.get("calls") or []) + (log_entry.get("old_calls") or [])


def derive_kind_from_fixtures(repo, fixtures):
    kinds = []
    for d in fixtures:
        full = d if os.path.isabs(d) else os.path.join(repo, d)
        create_path = os.path.join(full, "create.yaml")
        if not os.path.exists(create_path):
            continue
        try:
            with open(create_path, encoding="utf-8", errors="replace") as f:
                for doc in yaml.safe_load_all(f):
                    if isinstance(doc, dict) and doc.get("kind"):
                        k = str(doc["kind"])
                        if k not in kinds:
                            kinds.append(k)
        except Exception:
            continue
    return kinds[0] if len(kinds) == 1 else ""


def query_compat_markers(project, start, end, kind=None):
    if not kind or not SAFE.match(str(kind)):
        return "", None, ["kind missing or invalid; refusing unfiltered COMPAT_UPGRADE_VERIFIED query"]
    flt = (f'logName="projects/{project}/logs/kcc-e2e-actuation-audit" AND timestamp>="{iso(start)}" '
           f'AND timestamp<="{iso(end)}" AND jsonPayload.event="COMPAT_UPGRADE_VERIFIED" '
           f'AND jsonPayload.kind="{kind}"')
    cmd = ["gcloud", "logging", "read", flt, f"--project={project}", "--limit=50", "--format=json"]
    p = subprocess.run(cmd, capture_output=True, text=True)
    if p.returncode != 0:
        return flt, None, p.stderr.strip().splitlines()[-1:] or ["gcloud failed"]
    out = []
    for e in json.loads(p.stdout or "[]"):
        j = e.get("jsonPayload", {})
        out.append({
            "timestamp": e.get("timestamp", ""),
            "kind": j.get("kind", ""),
            "reconciler": j.get("reconciler", ""),
            "fixture": j.get("fixture", ""),
            "baseSha": j.get("baseSha", ""),
            "headSha": j.get("headSha", ""),
            "phase2Start": j.get("phase2Start", ""),
            "phase2End": j.get("phase2End", ""),
            "readCount": j.get("readCount"),
            "mutationCount": j.get("mutationCount"),
        })
    return flt, out, None


def test_key(fixture_dir):
    d = fixture_dir.replace(os.sep, "/").rstrip("/")
    i = d.find(FIXTURE_ROOT)
    return d[i + len(FIXTURE_ROOT):] if i >= 0 else d


def compute_window(start, end, dates=None, check_compat=False, now=None):
    """Computes the audit capture window [start, end] and explanatory notes.

    Widens [start, end] to cover every commit in dates (+/- COMMIT_MARGIN).
    When check_compat is True, widens end to now (capped at earliest fixture
    commit + MAX_WINDOW) so post-commit no-change compat verification runs are
    covered without clipping earliest fixture commits on older PRs.
    """
    if isinstance(start, str):
        start = ts(start)
    if isinstance(end, str):
        end = ts(end)
    if dates:
        dates = sorted(ts(d) if isinstance(d, str) else d for d in dates)
    if isinstance(now, str):
        now = ts(now)

    notes = []
    if dates:
        if dates[0] - COMMIT_MARGIN < start:
            notes.append(f"window start moved from {iso(start)} to cover the first fixture commit ({iso(dates[0])})")
            start = dates[0] - COMMIT_MARGIN
        if dates[-1] + COMMIT_MARGIN > end:
            notes.append(f"window end moved from {iso(end)} to cover the last fixture commit ({iso(dates[-1])})")
            end = dates[-1] + COMMIT_MARGIN

    if end <= start:
        raise ValueError("audit-query: window end is not after its start")

    if check_compat:
        if now is None:
            now = dt.datetime.now(dt.timezone.utc)
        cap_base = (dates[0] - COMMIT_MARGIN) if dates else start
        target_end = min(now, cap_base + MAX_WINDOW)
        if target_end > end:
            notes.append(f"window end moved from {iso(end)} to cover compat verification ({iso(target_end)})")
            end = target_end

    if end - start > MAX_WINDOW:
        notes.append(f"window cut to {MAX_WINDOW.days} days, ending {iso(end)}")
        start = end - MAX_WINDOW

    return start, end, notes


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--query", required=True)
    ap.add_argument("--out", required=True)
    ap.add_argument("--json")
    ap.add_argument("--repo", default=".")
    ap.add_argument("--base", default="refs/factory/pr/base")
    ap.add_argument("--fixtures", nargs="*", help="fixture dirs (default: those the PR changes)")
    ap.add_argument("--code-paths", default="pkg/controller/direct/",
                    help="comma-separated code paths to check for freshness against _http.log")
    ap.add_argument("--check-compat", action="store_true",
                    help="also query COMPAT_UPGRADE_VERIFIED markers in kcc-e2e-actuation-audit")
    ap.add_argument("--migration", action="store_true",
                    help="capture TestMigrationToDirect phase logs and _migration_diffs.json")
    ap.add_argument("--no-git", action="store_true", help="skip git (local tests)")
    a = ap.parse_args()

    q = yaml.safe_load(open(a.query)) or {}
    notes = []
    project = str(q.get("project") or os.environ.get("GCP_PROJECT_ID") or "")
    if not SAFE.match(project):
        sys.exit(f"audit-query: project {project!r} is not a project id")

    code_paths = [p.strip() for p in (a.code_paths or "").split(",") if p.strip()]
    if not code_paths:
        code_paths = ["pkg/controller/direct/"]

    changed_by_dir = {}
    if a.fixtures:
        fixtures = a.fixtures
        if not a.no_git:
            _, changed_by_dir = fixtures_of(a.repo, a.base)
    elif a.no_git:
        fixtures = []
    else:
        fixtures, changed_by_dir = fixtures_of(a.repo, a.base)
    logs = {}
    for d in fixtures:
        full = d if os.path.isabs(d) else os.path.join(a.repo, d)
        files = sorted(os.listdir(full)) if os.path.isdir(full) else []
        hl = os.path.join(full, "_http.log")
        old_hl = os.path.join(full, "_http_old_controller.log")
        entry = {
            "files": files,
            "calls": parse_log(hl) if os.path.exists(hl) else None,
            "old_calls": parse_log(old_hl) if os.path.exists(old_hl) else None,
        }
        if not a.no_git:
            entry["changed_files"] = changed_by_dir.get(d, [])
        if a.migration:
            phases = {}
            for _, fname in MIGRATION_PHASE_LOGS:
                pp = os.path.join(full, fname)
                phases[fname] = parse_log(pp) if os.path.exists(pp) else None
            dp = os.path.join(full, MIGRATION_DIFFS_FILE)
            entry["migration"] = {
                "direct_annotated": has_direct_annotation(full),
                "phases": phases,
                "diffs": parse_migration_diffs(dp) if os.path.exists(dp) else None,
            }
        logs[d] = entry

    rec, mig_rec, ctl = [], [], []
    stale, mig_stale = None, None
    if not a.no_git and fixtures:
        logs_paths = []
        for d in fixtures:
            logs_paths.append(os.path.join(d, "_http.log"))
            logs_paths.append(os.path.join(d, "_http_old_controller.log"))
        rec = commit_dates(a.repo, a.base, logs_paths)
        ctl = commit_dates(a.repo, a.base, code_paths)
        if rec and ctl and ctl[-1] > rec[-1]:
            stale = (rec[-1], ctl[-1])
        if a.migration:
            mig_paths = [os.path.join(d, fname) for d in fixtures for _, fname in MIGRATION_PHASE_LOGS]
            mig_paths += [os.path.join(d, MIGRATION_DIFFS_FILE) for d in fixtures]
            mig_rec = commit_dates(a.repo, a.base, mig_paths)
            if mig_rec and ctl and ctl[-1] > mig_rec[-1]:
                mig_stale = (mig_rec[-1], ctl[-1])

    # The window: the plan's, widened to cover every commit that touched a
    # fixture, never longer than MAX_WINDOW. If --check-compat, widened up to
    # now to cover post-commit compat runs.
    start, end = ts(q["window"]["start"]), ts(q["window"]["end"])
    dates = [] if a.no_git else commit_dates(a.repo, a.base, fixtures)
    try:
        start, end, win_notes = compute_window(
            start, end, dates=dates, check_compat=a.check_compat and not a.no_git
        )
    except ValueError as e:
        sys.exit(str(e))
    notes.extend(win_notes)

    # Searches: the plan's, plus one per mutating gRPC method the logs record.
    searches = []
    for s in q.get("searches") or []:
        if not isinstance(s, dict):
            continue
        for key, field in (("method", "protoPayload.methodName"), ("resource", "protoPayload.resourceName")):
            v = str(s.get(key) or "")
            if v and SAFE.match(v):
                searches.append({"by": "plan", "why": str(s.get("why", ""))[:120], "clause": f'{field}:"{v}"', "key": f"{key}:{v}"})
            elif v:
                notes.append(f"search {key} {v!r} skipped: not a plain name")
    derived = sorted({grpc_method_name(c["target"]) for l in logs.values() for c in all_calls(l) if c["verb"] == "GRPC" and is_mutation(c)})
    for m in derived:
        searches.append({"by": "derived", "why": "a mutating gRPC call in an _http*.log", "clause": f'protoPayload.methodName="{m}"', "key": f"method={m}"})
    if a.migration:
        mig_derived = sorted({
            grpc_method_name(c["target"])
            for l in logs.values()
            for calls in l["migration"]["phases"].values() if calls
            for c in calls if c["verb"] == "GRPC" and is_mutation(c)
        })
        for m in mig_derived:
            searches.append({"by": "derived", "why": "a mutating gRPC call in a migration phase log", "clause": f'protoPayload.methodName="{m}"', "key": f"method={m}"})
    seen, uniq = set(), []
    for s in searches:
        if s["clause"] not in seen:
            seen.add(s["clause"])
            uniq.append(s)
    if len(uniq) > MAX_SEARCHES:
        notes.append(f"{len(uniq) - MAX_SEARCHES} searches dropped (more than {MAX_SEARCHES})")
        uniq = uniq[:MAX_SEARCHES]

    results = []
    for s in uniq:
        flt, entries, err = query_audit(project, start, end, s["clause"])
        results.append({**s, "filter": flt, "entries": entries, "error": err})

    markers = {}
    for d in logs:
        markers[d] = query_markers(project, start, end, test_key(d))

    compat_markers = None
    if a.check_compat:
        compat_kind = str(q.get("kind") or "").strip()
        if not compat_kind:
            compat_kind = derive_kind_from_fixtures(a.repo, fixtures)
            if compat_kind:
                notes.append(f"derived compat kind {compat_kind!r} from fixture create.yaml")
        compat_markers = query_compat_markers(project, start, end, compat_kind)

    # Write it down.
    o = []
    o.append("# Evidence capture (deterministic)\n")
    o.append(f"- **Project:** `{project}`")
    o.append(f"- **Window:** {iso(start)} .. {iso(end)} (UTC)")
    if dates:
        o.append(f"- **Fixture commits (author dates):** {len(dates)}, first {iso(dates[0])}, last {iso(dates[-1])}")
    if not a.no_git and fixtures:
        if rec:
            o.append(f"- **`_http.log` commits (author dates):** {len(rec)}, first {iso(rec[0])}, last {iso(rec[-1])}")
        else:
            o.append("- **`_http.log` commits (author dates):** none in PR")
        if ctl:
            o.append(f"- **`pkg/controller/direct/` commits (author dates):** {len(ctl)}, first {iso(ctl[0])}, last {iso(ctl[-1])}")
    if stale:
        o.append(f"- **Code changed after the last recording:** last `_http*.log` commit {iso(stale[0])}, "
                 f"last code commit ({', '.join(code_paths)}) {iso(stale[1])}")
    if a.migration and not a.no_git and fixtures:
        if mig_rec:
            o.append(f"- **Migration artifact commits (author dates):** {len(mig_rec)}, first {iso(mig_rec[0])}, last {iso(mig_rec[-1])}")
        else:
            o.append("- **Migration artifact commits (author dates):** none in PR")
    if mig_stale:
        o.append(f"- **Code changed after the last migration recording:** last migration artifact commit {iso(mig_stale[0])}, "
                 f"last code commit ({', '.join(code_paths)}) {iso(mig_stale[1])}")
    for n in notes:
        o.append(f"- **Note:** {n}")
    o.append("")
    o.append("## Fixtures\n")
    for d, l in logs.items():
        name = d.rstrip("/").rsplit("/", 1)[-1]
        has = lambda f: "yes" if f in l["files"] else "**no**"
        o.append(f"### `{name}`\n")
        o.append(f"- `create.yaml` {has('create.yaml')}, `update.yaml` {has('update.yaml')}, `_http.log` {has('_http.log')}, "
                 f"`_http_mock.log` {has('_http_mock.log')}, `_http_report.md` {has('_http_report.md')}, `_audit_probe.log` {has('_audit_probe.log')}")
        if "changed_files" in l:
            cf = ", ".join(f"`{f}`" for f in l["changed_files"]) if l["changed_files"] else "none"
            o.append(f"- changed in PR: {cf}")
        if "_http_old_controller.log" in l["files"]:
            o.append(f"- dual-controller legacy logs: `_http_old_controller.log` yes, `_http_old_controller_mock.log` {has('_http_old_controller_mock.log')}")
        if l["calls"] is None and l.get("old_calls") is None:
            o.append("- no `_http.log`\n")
        else:
            for log_name, calls in (("_http.log", l["calls"]), ("_http_old_controller.log", l.get("old_calls"))):
                if calls is None:
                    continue
                bad = [c for c in calls if c["outcome"] and not ok(c["outcome"]) and c["outcome"] != "404"]
                o.append(f"- `{log_name}`: {len(calls)} calls, {sum(map(is_mutation, calls))} mutations, phases {sorted({c['phase'] for c in calls if c['phase']}) or 'none marked'}")
                o.append(f"- `{log_name}` calls not OK (404 aside): {len(bad)}")
                o.append("\n| phase | call | outcome |\n|---|---|---|")
                for c in calls:
                    if is_mutation(c) or (c["outcome"] and not ok(c["outcome"])):
                        tgt = c["target"] if c["verb"] == "GRPC" else c["target"].split("?", 1)[0]
                        o.append(f"| {c['phase'] or '-'} | `{c['verb']} {tgt[-110:]}` | {c['outcome'] or '?'} |")
                o.append("")
        if a.migration:
            mig = l["migration"]
            o.append("#### Migration artifacts (`TestMigrationToDirect`)\n")
            if mig["direct_annotated"]:
                o.append(f"- `create.yaml` sets `{DIRECT_RECONCILER_ANNOTATION}` (skipped by `TestMigrationToDirect`)")
            phase_status = ", ".join(
                f"`{fname}` {'yes' if mig['phases'][fname] is not None else '**no**'}"
                for _, fname in MIGRATION_PHASE_LOGS
            )
            o.append(f"- {phase_status}, `{MIGRATION_DIFFS_FILE}` {'yes' if mig['diffs'] is not None else '**no**'}")
            mig_rows = []
            for pkey, fname in MIGRATION_PHASE_LOGS:
                pcalls = mig["phases"][fname]
                if pcalls is None:
                    continue
                writes = [c for c in pcalls if is_migration_write(c)]
                ro_posts = [c for c in pcalls if is_readonly_post(c)]
                pbad = [c for c in pcalls if c["outcome"] and not ok(c["outcome"]) and c["outcome"] != "404"]
                extra = f", {len(ro_posts)} read-only POST exceptions" if ro_posts else ""
                flag = " (**UNEXPECTED WRITE**)" if pkey in ("phase3", "phase4") and writes else ""
                o.append(f"- `{fname}`: {len(pcalls)} calls, {len(writes)} writes{extra}, {len(pbad)} not OK (404 aside){flag}")
                for c in pcalls:
                    if is_migration_write(c) or is_readonly_post(c) or (c["outcome"] and not ok(c["outcome"])):
                        tgt = c["target"] if c["verb"] == "GRPC" else c["target"].split("?", 1)[0]
                        kind = "read-only POST" if is_readonly_post(c) else ("write" if is_migration_write(c) else "read")
                        mig_rows.append(f"| {pkey} | {kind} | `{c['verb']} {tgt[-100:]}` | {c['outcome'] or '?'} |")
            if mig_rows:
                o.append("\n| phase | kind | call | outcome |\n|---|---|---|---|")
                o.extend(mig_rows)
            diffs = mig["diffs"]
            if diffs is None:
                o.append(f"\n- no `{MIGRATION_DIFFS_FILE}`")
            elif diffs["error"]:
                o.append(f"\n- `{MIGRATION_DIFFS_FILE}`: **parse error:** {diffs['error']}")
            else:
                td = diffs["takeover_diffs"]
                o.append(f"\n- `{MIGRATION_DIFFS_FILE}`: {diffs['entries']} total blocks, {len(td)} with `isNewObject: false`")
                for e in td:
                    flds = ", ".join(f"`{x}`" for x in e["fields"]) if e["fields"] else "(none)"
                    o.append(f"  - `isNewObject: false`: controller=`{e['controller']}`, resource=`{e['resource']}`, fields={flds}")
            o.append("")

    o.append("## Audit log searches\n")
    for r in results:
        o.append(f"### `{r['key']}` ({r['by']}{': ' + r['why'] if r['why'] else ''})\n")
        o.append(f"`{r['filter']}`\n")
        if r["error"]:
            o.append(f"**search failed:** {r['error'][0]}\n")
            continue
        es = r["entries"]
        o.append(f"- entries: {len(es)}{' (limit reached)' if len(es) >= LIMIT else ''}")
        if not es:
            o.append("")
            continue
        o.append(f"- first {min(e['timestamp'] for e in es)}, last {max(e['timestamp'] for e in es)}")
        o.append(f"- principals: {dict(Counter(e['principal'] for e in es))}")
        o.append("\n| method | outcome | count |\n|---|---|---|")
        for (m, c), n in sorted(Counter((e["method"], e["code"]) for e in es).items()):
            o.append(f"| `{m}` | {c} | {n} |")
        msgs = Counter(e["message"] for e in es if e["message"])
        if msgs:
            o.append("\nerror messages:")
            for m, n in msgs.most_common(5):
                o.append(f"- {n}x {m}")
        res = Counter(e["resource"] for e in es)
        o.append("\nresources (most frequent first):")
        for rname, n in res.most_common(8):
            o.append(f"- {n}x `{rname}`")
        o.append("")

    o.append("## Audit probe markers (log kcc-e2e-actuation-audit)\n")
    o.append("The test harness writes one per fixture after its out-of-band probe, from the recording run itself.\n")
    for d, (flt, ms, err) in markers.items():
        o.append(f"### `{test_key(d)}`\n")
        if err:
            o.append(f"**search failed:** {err[0]}\n")
            continue
        o.append(f"- markers: {len(ms)}" + (f", first {min(m['timestamp'] for m in ms)}, last {max(m['timestamp'] for m in ms)}" if ms else ""))
        urls = sorted({u for m in ms for u in m["probedUrls"]})
        for u in urls[:6]:
            o.append(f"- probed `{u[-150:]}`")
        o.append("")

    if compat_markers is not None:
        cflt, cms, cerr = compat_markers
        o.append("## Backward-compatibility upgrade markers (COMPAT_UPGRADE_VERIFIED)\n")
        if cflt:
            o.append(f"`{cflt}`\n")
        if cerr:
            o.append(f"**search failed:** {cerr[0]}\n")
        else:
            o.append(f"- markers: {len(cms)}" + (f", first {min(m['timestamp'] for m in cms)}, last {max(m['timestamp'] for m in cms)}" if cms else ""))
            for m in cms[:10]:
                o.append(
                    f"- `{m['timestamp']}` kind=`{m['kind']}` reconciler=`{m.get('reconciler') or 'default'}` "
                    f"fixture=`{m['fixture']}` "
                    f"base=`{m['baseSha'][:10]}` head=`{m['headSha'][:10]}` "
                    f"phase2=`{m['phase2Start']}..{m['phase2End']}` "
                    f"reads={m['readCount']} mutations={m['mutationCount']}"
                )
            o.append("")

    o.append("## Cross-check: recorded gRPC mutations against audit entries\n")
    o.append("| method | in _http.log (outcomes) | in audit logs (outcomes) |\n|---|---|---|")
    by_method = defaultdict(Counter)
    for r in results:
        for e in r["entries"] or []:
            by_method[e["method"]][e["code"]] += 1
    rec = defaultdict(Counter)
    for l in logs.values():
        for c in all_calls(l):
            if c["verb"] == "GRPC" and is_mutation(c):
                rec[grpc_method_name(c["target"])][c["outcome"] or "?"] += 1
    for m in sorted(rec):
        audit = by_method.get(m)
        o.append(f"| `{m}` | {dict(rec[m])} | {dict(audit) if audit else '**none**'} |")
    rest = sorted({(c['verb'], rest_path(c['target'])) for l in logs.values() for c in all_calls(l) if c['verb'] != 'GRPC' and is_mutation(c)})
    if rest:
        o.append("\nREST mutations recorded (no fixed audit methodName: the plan's searches cover them):")
        for v, pth in rest:
            o.append(f"- `{v} {pth}`")
    if a.migration:
        o.append("\n## Cross-check: migration log mutations against audit entries\n")
        o.append("| phase | method | in migration log (outcomes) | in audit logs (outcomes) |\n|---|---|---|---|")
        mrec = defaultdict(Counter)
        mrest = set()
        for l in logs.values():
            for pkey, fname in MIGRATION_PHASE_LOGS:
                for c in l["migration"]["phases"][fname] or []:
                    if c["verb"] == "GRPC" and is_mutation(c):
                        mrec[(pkey, grpc_method_name(c["target"]))][c["outcome"] or "?"] += 1
                    elif c["verb"] != "GRPC" and is_migration_write(c):
                        mrest.add((pkey, c["verb"], rest_path(c["target"])))
        for pkey, m in sorted(mrec):
            audit = by_method.get(m)
            o.append(f"| {pkey} | `{m}` | {dict(mrec[(pkey, m)])} | {dict(audit) if audit else '**none**'} |")
        if mrest:
            o.append("\nMigration REST writes recorded (no fixed audit methodName: the plan's searches cover them):")
            for pkey, v, pth in sorted(mrest):
                o.append(f"- `{pkey}`: `{v} {pth}`")
    o.append("")
    with open(a.out, "w") as f:
        f.write("\n".join(o))
    if a.json:
        with open(a.json, "w") as f:
            payload = {"project": project, "window": [iso(start), iso(end)], "notes": notes,
                       "fixtures": logs, "searches": results,
                       "markers": {test_key(d): v[1] for d, v in markers.items()}}
            if compat_markers is not None:
                payload["compat_markers"] = compat_markers[1]
            json.dump(payload, f, indent=1)
    print(f"wrote {a.out}: {len(logs)} fixtures, {len(results)} searches, "
          f"{sum(len(r['entries'] or []) for r in results)} audit entries")


if __name__ == "__main__":
    main()
