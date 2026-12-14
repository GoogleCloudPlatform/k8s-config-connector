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

"""Helpers for hack/tf-compat-test/run.sh:
  - render: YAML-safe fixture placeholder substitution (handles bare vs
    quoted/prefixed ${TEST_ORG_ID} and ${TEST_FOLDER_ID} without producing
    nested quotes).
  - select-crds: extracts exact KCC Kinds from fixture manifests and copies
    only matching CRDs (by spec.names.kind) into a scoped CRD directory.
  - primary-ref: extracts Kind/name for --kind from single- or multi-doc
    create.yaml.
  - find-crd: finds CRD file(s) matching spec.names.kind == <Kind>.
  - wait-reconcile: waits deterministically on kcc-runner's structured
    reconcile JSONL log for a reconcile_end event after a given UTC timestamp.
"""
import argparse
import datetime as dt
import glob
import json
import os
import re
import shutil
import sys
import time

try:
    import yaml
except ImportError:  # pragma: no cover
    yaml = None

# Bare YAML scalar lines whose ENTIRE value is ${TEST_ORG_ID} or ${TEST_FOLDER_ID}
# (numeric strings that YAML would parse as int if left unquoted).
BARE_NUMERIC_PLACEHOLDER_RE = re.compile(
    r"^([ \t]*(?:[^#\n]*?:|-)[ \t]+)\$\{(TEST_ORG_ID|TEST_FOLDER_ID)\}([ \t]*(?:#.*)?)$",
    re.MULTILINE,
)
UNRESOLVED_RE = re.compile(r"\$\{[A-Za-z_][A-Za-z0-9_]*\}")

# Core / non-CRD Kubernetes kinds that may appear in dependencies.yaml.
NON_CRD_KINDS = frozenset({
    "ConfigMap",
    "Namespace",
    "Secret",
    "ServiceAccount",
})


def render_text(content, replacements):
    """Substitute fixture placeholders in YAML text safely.

    Numeric ID placeholders (${TEST_ORG_ID}, ${TEST_FOLDER_ID}) are quoted ONLY
    when they stand alone as an unquoted YAML scalar value (e.g.
    `external: ${TEST_ORG_ID}` -> `external: "12345"`). When already quoted
    (`"organizations/${TEST_ORG_ID}"`) or embedded in a path
    (`organizations/${TEST_ORG_ID}`), the raw value is substituted so quotes
    are never nested.
    """
    def _quote_bare(match):
        prefix, key, suffix = match.group(1), match.group(2), match.group(3)
        val = replacements.get(key, "")
        return f'{prefix}"{val}"{suffix}'

    out = BARE_NUMERIC_PLACEHOLDER_RE.sub(_quote_bare, content)
    for key, val in replacements.items():
        out = out.replace("${" + key + "}", val)
    return out


def find_unresolved(content):
    """Return list of (line_no, placeholder) for non-comment lines."""
    hits = []
    for idx, line in enumerate(content.splitlines(), 1):
        stripped = line.lstrip()
        if stripped.startswith("#"):
            continue
        code = line.split("#", 1)[0]
        for m in UNRESOLVED_RE.finditer(code):
            hits.append((idx, m.group(0)))
    return hits


def iter_yaml_docs(paths):
    docs = []
    for path in paths:
        if not path or not os.path.exists(path):
            continue
        with open(path, encoding="utf-8") as f:
            for doc in yaml.safe_load_all(f):
                if isinstance(doc, dict):
                    docs.append(doc)
    return docs


def extract_fixture_kinds(manifest_paths, extra_kinds=()):
    kinds = set(extra_kinds)
    for doc in iter_yaml_docs(manifest_paths):
        kind = doc.get("kind")
        if kind and kind not in NON_CRD_KINDS:
            kinds.add(kind)
    return sorted(kinds)


def match_crds_by_kind(crd_dir, wanted_kinds):
    """Return {kind: path} by checking spec.names.kind in each CRD YAML."""
    wanted = set(wanted_kinds)
    found = {}
    for path in sorted(glob.glob(os.path.join(crd_dir, "*.yaml"))):
        if len(found) == len(wanted):
            break
        # Fast pre-filter before full YAML parse for ~900 CRD files.
        with open(path, encoding="utf-8", errors="replace") as f:
            raw = f.read()
        matched_candidate = False
        for k in wanted - set(found):
            if f"kind: {k}\n" in raw or f"kind: {k}\r\n" in raw:
                matched_candidate = True
                break
        if not matched_candidate:
            continue
        doc = yaml.safe_load(raw)
        if not isinstance(doc, dict) or doc.get("kind") != "CustomResourceDefinition":
            continue
        crd_kind = ((doc.get("spec") or {}).get("names") or {}).get("kind")
        if crd_kind in wanted:
            found[crd_kind] = path
    return found


def apply_reconciler_annotation(rendered_yaml, expected_kind, reconciler):
    """When reconciler == 'direct', inject alpha.cnrm.cloud.google.com/reconciler: direct
    on the document(s) matching expected_kind in rendered_yaml."""
    if not reconciler or reconciler == "default":
        return rendered_yaml
    if reconciler != "direct":
        raise ValueError(f"unsupported reconciler {reconciler!r}; expected 'default' or 'direct'")
    if yaml is None:
        raise RuntimeError("PyYAML is required to inject reconciler annotation")
    docs = [d for d in yaml.safe_load_all(rendered_yaml) if isinstance(d, dict)]
    matched = False
    for doc in docs:
        if doc.get("kind") == expected_kind:
            meta = doc.setdefault("metadata", {})
            ann = meta.setdefault("annotations", {})
            ann["alpha.cnrm.cloud.google.com/reconciler"] = "direct"
            matched = True
    if not matched:
        raise ValueError(f"could not find kind {expected_kind!r} to annotate with reconciler=direct")
    return yaml.safe_dump_all(docs, sort_keys=False)


def select_primary_ref(create_yaml_path, expected_kind):
    docs = iter_yaml_docs([create_yaml_path])
    for doc in docs:
        if doc.get("kind") == expected_kind:
            name = (doc.get("metadata") or {}).get("name")
            if name:
                return expected_kind, name
    if len(docs) == 1:
        k = docs[0].get("kind")
        n = (docs[0].get("metadata") or {}).get("name")
        if k and n:
            return k, n
    raise ValueError(f"could not find resource of kind {expected_kind!r} in {create_yaml_path}")


def _parse_ts(s):
    return dt.datetime.fromisoformat(str(s).replace("Z", "+00:00")).astimezone(dt.timezone.utc)


def _rv_ge(rv, min_rv):
    if not min_rv:
        return True
    if not rv:
        return False
    if str(rv).isdigit() and str(min_rv).isdigit():
        return int(rv) >= int(min_rv)
    return str(rv) == str(min_rv)


def find_reconcile_end(records, kind, namespace, name, after_ts, min_rv=""):
    """Return the first reconcile_end record for kind/ns/name at or after after_ts
    and (when min_rv is given) with resourceVersion >= min_rv."""
    cutoff = _parse_ts(after_ts)
    for rec in records:
        if rec.get("event") != "reconcile_end":
            continue
        if rec.get("kind") != kind or rec.get("namespace") != namespace or rec.get("name") != name:
            continue
        ts_raw = rec.get("timestamp")
        if not ts_raw:
            continue
        if _parse_ts(ts_raw) < cutoff:
            continue
        if not _rv_ge(rec.get("resourceVersion", ""), min_rv):
            continue
        return rec
    return None


def cmd_render(args):
    with open(args.src, encoding="utf-8") as f:
        src = f.read()
    repl = {
        "uniqueId": args.unique_id,
        "projectId": args.project_id,
        "projectNumber": args.project_number,
        "futureTimestamp": args.future_timestamp,
        "TEST_ORG_ID": args.test_org_id,
        "TEST_FOLDER_ID": args.test_folder_id,
        "TEST_BILLING_ACCOUNT_ID": args.test_billing_account_id,
    }
    rendered = render_text(src, repl)
    unresolved = find_unresolved(rendered)
    if unresolved:
        for line_no, ph in unresolved:
            print(f"ERROR: unresolved placeholder {ph} at {args.dst}:{line_no}", file=sys.stderr)
        sys.exit(1)
    # Validate rendered output parses cleanly as YAML.
    if yaml is not None:
        try:
            list(yaml.safe_load_all(rendered))
        except yaml.YAMLError as e:
            print(f"ERROR: rendered YAML is invalid ({args.dst}): {e}", file=sys.stderr)
            sys.exit(1)
    if args.reconciler and args.reconciler != "default":
        if not args.kind:
            print("ERROR: --kind is required when --reconciler != default", file=sys.stderr)
            sys.exit(1)
        rendered = apply_reconciler_annotation(rendered, args.kind, args.reconciler)
    with open(args.dst, "w", encoding="utf-8") as f:
        f.write(rendered)


def cmd_select_crds(args):
    kinds = extract_fixture_kinds(args.manifests, extra_kinds=[args.kind])
    found = match_crds_by_kind(args.src_crd_dir, kinds)
    missing = sorted(set(kinds) - set(found))
    if missing:
        print(f"ERROR: could not find base CRD(s) in {args.src_crd_dir} for kind(s): {', '.join(missing)}", file=sys.stderr)
        sys.exit(1)
    os.makedirs(args.dst_crd_dir, exist_ok=True)
    for kind, src_path in sorted(found.items()):
        shutil.copy2(src_path, os.path.join(args.dst_crd_dir, os.path.basename(src_path)))
        print(f"selected CRD {kind}: {os.path.basename(src_path)}")


def cmd_find_crd(args):
    found = match_crds_by_kind(args.crd_dir, [args.kind])
    if args.kind not in found:
        sys.exit(1)
    print(found[args.kind])


def cmd_primary_ref(args):
    kind, name = select_primary_ref(args.create_yaml, args.kind)
    print(f"{kind}/{name}")


def cmd_wait_reconcile(args):
    deadline = time.monotonic() + args.timeout
    while time.monotonic() < deadline:
        if args.pid:
            try:
                os.kill(args.pid, 0)
            except OSError:
                print(f"ERROR: kcc-runner (pid {args.pid}) exited while waiting for Phase 2 reconcile_end", file=sys.stderr)
                sys.exit(2)
        if os.path.exists(args.log):
            records = []
            with open(args.log, encoding="utf-8") as f:
                for line in f:
                    line = line.strip()
                    if not line:
                        continue
                    try:
                        records.append(json.loads(line))
                    except json.JSONDecodeError:
                        continue
            match = find_reconcile_end(records, args.kind, args.namespace, args.name, args.after, args.min_rv)
            if match is not None:
                print(json.dumps(match))
                if args.expected_reconciler and match.get("reconciler") != args.expected_reconciler:
                    print(
                        f"ERROR: expected reconciler {args.expected_reconciler!r} but got {match.get('reconciler')!r}",
                        file=sys.stderr,
                    )
                    sys.exit(4)
                if match.get("error"):
                    sys.exit(1)
                sys.exit(0)
        time.sleep(1)
    print(f"ERROR: timed out after {args.timeout}s waiting for reconcile_end of {args.kind}/{args.name} after {args.after}", file=sys.stderr)
    sys.exit(3)


def main():
    ap = argparse.ArgumentParser()
    sub = ap.add_subparsers(dest="cmd", required=True)

    p_ren = sub.add_parser("render")
    p_ren.add_argument("--src", required=True)
    p_ren.add_argument("--dst", required=True)
    p_ren.add_argument("--unique-id", required=True)
    p_ren.add_argument("--project-id", required=True)
    p_ren.add_argument("--project-number", required=True)
    p_ren.add_argument("--future-timestamp", default="2035-01-01T10:00:00Z")
    p_ren.add_argument("--test-org-id", default="")
    p_ren.add_argument("--test-folder-id", default="")
    p_ren.add_argument("--test-billing-account-id", default="")
    p_ren.add_argument("--reconciler", default="default", choices=["default", "direct"])
    p_ren.add_argument("--kind", default="")
    p_ren.set_defaults(func=cmd_render)

    p_sel = sub.add_parser("select-crds")
    p_sel.add_argument("--kind", required=True)
    p_sel.add_argument("--src-crd-dir", required=True)
    p_sel.add_argument("--dst-crd-dir", required=True)
    p_sel.add_argument("--manifests", nargs="+", required=True)
    p_sel.set_defaults(func=cmd_select_crds)

    p_find = sub.add_parser("find-crd")
    p_find.add_argument("--kind", required=True)
    p_find.add_argument("--crd-dir", required=True)
    p_find.set_defaults(func=cmd_find_crd)

    p_pri = sub.add_parser("primary-ref")
    p_pri.add_argument("--kind", required=True)
    p_pri.add_argument("--create-yaml", required=True)
    p_pri.set_defaults(func=cmd_primary_ref)

    p_wait = sub.add_parser("wait-reconcile")
    p_wait.add_argument("--log", required=True)
    p_wait.add_argument("--kind", required=True)
    p_wait.add_argument("--namespace", required=True)
    p_wait.add_argument("--name", required=True)
    p_wait.add_argument("--after", required=True)
    p_wait.add_argument("--min-rv", default="")
    p_wait.add_argument("--expected-reconciler", default="")
    p_wait.add_argument("--timeout", type=int, default=300)
    p_wait.add_argument("--pid", type=int, default=0)
    p_wait.set_defaults(func=cmd_wait_reconcile)

    args = ap.parse_args()
    args.func(args)


if __name__ == "__main__":
    main()
