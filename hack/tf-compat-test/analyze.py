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

"""Analyze Phase 2 HTTP/gRPC traffic from kcc-runner after CRD + controller upgrade.

Verifies that when the new controller reconciles an existing resource created by
the old controller (without the newly added field):
  1. At least one SUCCESSFUL GCP read (2xx HTTP or OK gRPC) occurred, proving
     the new controller actually fetched live state from GCP.
  2. ZERO failed GCP reads (non-2xx HTTP, non-OK gRPC, or transport errors)
     occurred.
  3. ZERO mutating GCP API requests (POST, PUT, PATCH, DELETE, or mutating gRPC)
     were sent.

Exits 0 on PASS, 1 on FAIL.
"""
import argparse
import json
import re
import sys
from urllib.parse import urlparse

IGNORED_HOSTS = (
    "oauth2.googleapis.com",
    "accounts.google.com",
    "sts.googleapis.com",
    "metadata.google.internal",
)

# Read-only POST endpoints (aligned with tests/e2e/migration_test.go).
READ_ONLY_POST_SUBSTRINGS = (
    ":getSyncAuthorization",
    "/listNetworkEndpoints",
    "/listPerInstanceConfigs",
    ":getIamPolicy",
    ":testIamPermissions",
    ":batchGet",
)

HTTP_CODE_RE = re.compile(r"^(\d{3})(?:\s|$)")


def is_ignored(rec):
    url = rec.get("url", "")
    if rec.get("protocol") == "HTTP":
        host = (urlparse(url).hostname or "").lower()
        if host in IGNORED_HOSTS:
            return True
        if host == "logging.googleapis.com" and "/entries:write" in url:
            return True
    return False


def is_read_only(rec):
    method = (rec.get("method") or "").upper()
    url = rec.get("url", "")
    if method in ("GET", "HEAD", "OPTIONS"):
        return True
    if method == "POST":
        return any(sub in url for sub in READ_ONLY_POST_SUBSTRINGS)
    if method == "GRPC":
        rpc_method = url.rsplit("/", 1)[-1]
        if url.startswith("/google.longrunning."):
            return rpc_method.startswith(("Get", "List"))
        return rpc_method.startswith(("Get", "List"))
    return False


def is_status_ok(rec):
    """Return True iff the recorded HTTP status is 2xx or gRPC status is OK."""
    status = (rec.get("status") or "").strip()
    protocol = (rec.get("protocol") or "").upper()
    method = (rec.get("method") or "").upper()
    if protocol == "GRPC" or method == "GRPC":
        return status == "OK"
    m = HTTP_CODE_RE.match(status)
    if not m:
        return False
    code = int(m.group(1))
    return 200 <= code < 300


def analyze_records(records):
    ok_reads = []
    failed_reads = []
    mutations = []
    ignored = 0
    for rec in records:
        if is_ignored(rec):
            ignored += 1
            continue
        if is_read_only(rec):
            if is_status_ok(rec):
                ok_reads.append(rec)
            else:
                failed_reads.append(rec)
        else:
            mutations.append(rec)
    reads = ok_reads + failed_reads
    passed = len(ok_reads) > 0 and len(failed_reads) == 0 and len(mutations) == 0
    return {
        "passed": passed,
        "read_count": len(reads),
        "ok_read_count": len(ok_reads),
        "failed_read_count": len(failed_reads),
        "mutation_count": len(mutations),
        "ignored_count": ignored,
        "reads": reads,
        "ok_reads": ok_reads,
        "failed_reads": failed_reads,
        "mutations": mutations,
    }


def load_jsonl(path):
    records = []
    with open(path, encoding="utf-8") as f:
        for line_no, raw in enumerate(f, 1):
            raw = raw.strip()
            if not raw:
                continue
            try:
                records.append(json.loads(raw))
            except json.JSONDecodeError as e:
                raise ValueError(f"{path}:{line_no}: invalid JSON: {e}") from e
    return records


def render_markdown(res, title="Phase 2 (New Controller Upgrade Reconcile) Traffic"):
    lines = [f"## {title}", ""]
    status = "PASS" if res["passed"] else "FAIL"
    lines.append(f"- **Verdict:** **{status}**")
    lines.append(f"- **Successful GCP Read calls (2xx/OK):** {res['ok_read_count']}")
    lines.append(f"- **Failed GCP Read calls:** {res['failed_read_count']}")
    lines.append(f"- **GCP Mutating calls:** {res['mutation_count']}")
    lines.append(f"- **Ignored auth/infra calls:** {res['ignored_count']}")
    lines.append("")

    if res["ok_read_count"] == 0:
        lines.append("> **FAIL:** No successful GCP read calls (2xx/OK) were recorded during Phase 2; the new controller may not have reconciled the resource against GCP.")
        lines.append("")

    if res["failed_reads"]:
        lines.append("### Failed Read Requests (FAIL)")
        lines.append("")
        lines.append("| Timestamp | Method | URL | Status |")
        lines.append("|---|---|---|---|")
        for r in res["failed_reads"]:
            lines.append(f"| `{r.get('timestamp', '')}` | `{r.get('method', '')}` | `{r.get('url', '')}` | `{r.get('status', '')}` |")
        lines.append("")

    if res["mutations"]:
        lines.append("### Unexpected Mutating Requests (FAIL)")
        lines.append("")
        lines.append("| Timestamp | Method | URL | Status |")
        lines.append("|---|---|---|---|")
        for m in res["mutations"]:
            lines.append(f"| `{m.get('timestamp', '')}` | `{m.get('method', '')}` | `{m.get('url', '')}` | `{m.get('status', '')}` |")
        lines.append("")

    if res["ok_reads"]:
        lines.append("### Recorded Successful Read Requests")
        lines.append("")
        lines.append("| Timestamp | Method | URL | Status |")
        lines.append("|---|---|---|---|")
        for r in res["ok_reads"]:
            lines.append(f"| `{r.get('timestamp', '')}` | `{r.get('method', '')}` | `{r.get('url', '')}` | `{r.get('status', '')}` |")
        lines.append("")

    return "\n".join(lines)


def main():
    ap = argparse.ArgumentParser(description="Analyze Phase 2 upgrade HTTP/gRPC traffic for zero mutations and successful reads.")
    ap.add_argument("--log", required=True, help="Path to phase2 JSONL traffic log")
    ap.add_argument("--report-out", help="Optional path to write Markdown report")
    ap.add_argument("--json-out", help="Optional path to write JSON summary")
    args = ap.parse_args()

    records = load_jsonl(args.log)
    res = analyze_records(records)
    md = render_markdown(res)
    if args.report_out:
        with open(args.report_out, "w", encoding="utf-8") as f:
            f.write(md)
    if args.json_out:
        with open(args.json_out, "w", encoding="utf-8") as f:
            json.dump(res, f, indent=2)

    print(
        f"compat-analyze: verdict={'PASS' if res['passed'] else 'FAIL'} "
        f"ok_reads={res['ok_read_count']} failed_reads={res['failed_read_count']} "
        f"mutations={res['mutation_count']} ignored={res['ignored_count']}"
    )
    if res["mutations"]:
        for m in res["mutations"]:
            print(f"  UNEXPECTED MUTATION: {m.get('method')} {m.get('url')} -> {m.get('status')}", file=sys.stderr)
    if res["failed_reads"]:
        for r in res["failed_reads"]:
            print(f"  FAILED READ: {r.get('method')} {r.get('url')} -> {r.get('status')}", file=sys.stderr)
    if res["ok_read_count"] == 0:
        print("  ERROR: zero successful GCP read requests (2xx/OK) recorded during Phase 2", file=sys.stderr)

    sys.exit(0 if res["passed"] else 1)


if __name__ == "__main__":
    main()
