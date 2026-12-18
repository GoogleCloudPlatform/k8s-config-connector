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

import argparse
import csv
import os
import shutil
import subprocess
import re
import sys
import json
import tarfile
from collections import Counter, defaultdict
from datetime import datetime, timezone

def run_shell(cmd, cwd=None):
    result = subprocess.run(cmd, shell=True, capture_output=True, text=True, cwd=cwd)
    return result

def get_gcp_resources(googleapis_dir):
    resources = {} 
    service_rpcs = {} # Map service to its RPCs
    service_messages = {} # Map service_pkg to set of message names
    
    for root, _, files in os.walk(googleapis_dir):
        if "third_party" in root: continue
        for file in files:
            if not file.endswith(".proto"): continue
            path = os.path.join(root, file)
            with open(path, 'r', errors='ignore') as f:
                content = f.read()
                
                # Identify service from package
                pkg_match = re.search(r'package\s+([a-z0-9.]+);', content)
                service_pkg = pkg_match.group(1) if pkg_match else "unknown"
                if service_pkg not in service_rpcs:
                    service_rpcs[service_pkg] = set()
                if service_pkg not in service_messages:
                    service_messages[service_pkg] = set()
                
                # Extract RPCs in this file
                rpc_matches = re.findall(r'rpc\s+([A-Za-z0-9]+)', content)
                service_rpcs[service_pkg].update(rpc_matches)

                # Extract messages in this file
                msg_matches = re.findall(r'message\s+([A-Za-z0-9]+)', content)
                service_messages[service_pkg].update(msg_matches)

                # Split by possible resource markers to isolate blocks
                blocks = re.split(r'google\.api\.resource', content)
                for block in blocks:
                    type_match = re.search(r'type:\s*"([^"]+)"', block)
                    if type_match:
                        rtype = type_match.group(1)
                        if "/" not in rtype: continue
                        
                        # Determine if this is a standard message-level google.api.resource definition
                        is_definition = not block.startswith('_reference') and not block.startswith('_container') and not block.startswith('_definition')
                        
                        if is_definition:
                            if rtype not in resources or not resources[rtype].get('is_proto_defined', False):
                                service_name, name = rtype.split('/')
                                resources[rtype] = {
                                    'service': service_name.split('.')[0],
                                    'pkg': service_pkg,
                                    'name': name,
                                    'ops': set(),
                                    'patterns': [],
                                    'is_proto_defined': True
                                }
                            p_matches = re.findall(r'pattern:\s*"([^"]+)"', block)
                            resources[rtype]['patterns'].extend(p_matches)
                        else:
                            if rtype not in resources:
                                service_name, name = rtype.split('/')
                                resources[rtype] = {
                                    'service': service_name.split('.')[0],
                                    'pkg': service_pkg,
                                    'name': name,
                                    'ops': set(),
                                    'patterns': [],
                                    'is_proto_defined': False
                                }
                            p_matches = re.findall(r'pattern:\s*"([^"]+)"', block)
                            resources[rtype]['patterns'].extend(p_matches)

    # 3. Match ops to resources within their service package
    for rtype, info in resources.items():
        name = info['name']
        pkg = info['pkg']
        
        if info.get('is_proto_defined', False):
            # Standard gRPC/Proto resource: match RPCs in its home package and versioned sibling packages
            all_rpcs = set()
            if pkg in service_rpcs:
                all_rpcs.update(service_rpcs[pkg])
                
            pkg_prefix = pkg
            if '.common' in pkg:
                pkg_prefix = pkg.split('.common')[0]
            elif '.v' in pkg:
                m = re.search(r'\.v\d', pkg)
                if m:
                    pkg_prefix = pkg[:m.start()]
                    
            if pkg_prefix != pkg:
                for other_pkg, rpcs in service_rpcs.items():
                    if other_pkg.startswith(pkg_prefix) and other_pkg != pkg:
                        all_rpcs.update(rpcs)
                        
            create_variants = [
                f"Create{name}", f"Insert{name}", f"BatchCreate{name}", f"Upload{name}", f"Upsert{name}"
            ]
            for v in create_variants:
                if v in all_rpcs:
                    info['ops'].add('CREATE')
                    break
            read_variants = [
                f"Get{name}", f"Describe{name}", f"Read{name}", f"BatchGet{name}"
            ]
            for v in read_variants:
                if v in all_rpcs:
                    info['ops'].add('READ')
                    break
            update_variants = [
                f"Update{name}", f"Patch{name}", f"BatchUpdate{name}", f"Upsert{name}"
            ]
            for v in update_variants:
                if v in all_rpcs:
                    info['ops'].add('UPDATE')
                    break
            delete_variants = [
                f"Delete{name}", f"Finish{name}", f"Abort{name}", 
                f"Cancel{name}", f"Terminate{name}", f"Destroy{name}", 
                f"Disable{name}", f"Deactivate{name}", f"Remove{name}"
            ]
            for v in delete_variants:
                if v in all_rpcs:
                    info['ops'].add('DELETE')
                    break
        else:
            # REST-only or legacy resource: look up operations in request message names
            endpoint = info['service']
            
            # Map some service names if needed (e.g. sql to sqladmin/sql)
            service_keywords = [endpoint]
            if endpoint == "sql":
                service_keywords.append("sqladmin")
                
            # Collect all message names from matching packages
            all_msgs = set()
            for service_pkg, msgs in service_messages.items():
                if any(kw in service_pkg for kw in service_keywords):
                    all_msgs.update(msgs)
                    
            create_verbs = ['create', 'insert', 'upload', 'upsert']
            read_verbs = ['get', 'describe', 'read']
            update_verbs = ['update', 'patch', 'upsert']
            delete_verbs = ['delete', 'finish', 'abort', 'cancel', 'terminate', 'destroy', 'disable', 'deactivate', 'remove']
            
            for msg in all_msgs:
                if not msg.endswith('Request'): continue
                if name.lower() in msg.lower():
                    msg_lower = msg.lower()
                    if any(v in msg_lower for v in create_verbs):
                        info['ops'].add('CREATE')
                    if any(v in msg_lower for v in read_verbs):
                        info['ops'].add('READ')
                    if any(v in msg_lower for v in update_verbs):
                        info['ops'].add('UPDATE')
                    if any(v in msg_lower for v in delete_verbs):
                        info['ops'].add('DELETE')
                
    # Clear pkg for non-proto-defined (REST-only) resources as they do not have a true proto package
    for rtype, info in resources.items():
        if not info.get('is_proto_defined', False):
            info['pkg'] = ""
                
    return resources

def get_kcc_resources(kcc_dir):
    resources = []
    static_config_path = os.path.join(kcc_dir, "pkg/controller/resourceconfig/static_config.go")
    if os.path.exists(static_config_path):
        with open(static_config_path, 'r') as f:
            for line in f:
                m = re.search(r'Group:\s*"([a-z0-9.]+)"\s*,\s*Kind:\s*"([A-Za-z0-9]+)"', line)
                if m:
                    resources.append({
                        'group': m.group(1),
                        'kind': m.group(2)
                    })
    return resources

def match_resources(gcp_resources, kcc_resources):
    covered = set()
    kcc_map = {}
    for res in kcc_resources:
        service = res['group'].replace(".cnrm.cloud.google.com", "")
        if service not in kcc_map: kcc_map[service] = []
        kcc_map[service].append(res['kind'])

    service_aliases = {
        "cloudresourcemanager": ["resourcemanager"],
        "analyticshub": ["bigqueryanalyticshub"],
        "biglake": ["bigquerybiglake"],
        "container": ["container", "gke"],
        "sqladmin": ["sql"],
        "cloudquota": ["cloudquotas"],
        "cloudids": ["ids"],
        "file": ["filestore"],
        "bigtableadmin": ["bigtable"],
        "cloudbilling": ["billing"],
        "cloudkms": ["kms"],
        "aiplatform": ["aiplatform", "vertexai"],
        "cloudasset": ["asset"],
        "batch": ["cloudbatch"],
    }

    kcc_kind_aliases = {
        "aiplatform/EntityType": ["VertexAIFeaturestoreEntityType"],
        "aiplatform/Feature": ["VertexAIFeaturestoreEntityTypeFeature"],
        "aiplatform/Index": ["VertexAIIndex"],
        "aiplatform/IndexEndpoint": ["VertexAIIndexEndpoint"],
    }

    for gcp_type, info in gcp_resources.items():
        gcp_service_base = info['service']
        gcp_name = info['name']
        matched_kcc_service = None
        if gcp_type == "iam.googleapis.com/AccessPolicy":
            matched_kcc_service = "accesscontextmanager"
        elif gcp_service_base in kcc_map:
            matched_kcc_service = gcp_service_base
        elif gcp_service_base.endswith('s') and gcp_service_base[:-1] in kcc_map:
            matched_kcc_service = gcp_service_base[:-1]
        elif gcp_service_base + 's' in kcc_map:
            matched_kcc_service = gcp_service_base + 's'
        else:
            for canonical_name, aliases in service_aliases.items():
                all_variants = [canonical_name] + aliases
                if gcp_service_base in all_variants:
                    for variant in all_variants:
                        if variant in kcc_map:
                            matched_kcc_service = variant
                            break
                    if matched_kcc_service:
                        break
        
        if not matched_kcc_service: continue
        name_norm = gcp_name.lower()
        for kcc_kind in kcc_map[matched_kcc_service]:
            kind_norm = kcc_kind.lower()
            prefixes = [matched_kcc_service.replace("-", "").lower(), gcp_service_base.replace("-", "").lower(), "gcp", "google", "cloud", "bigquery", "api"]
            if kind_norm == name_norm:
                covered.add(gcp_type)
                break
            found_prefix_match = False
            for p in prefixes:
                if kind_norm.startswith(p) and len(kind_norm) > len(p):
                    if kind_norm[len(p):] == name_norm:
                        covered.add(gcp_type)
                        found_prefix_match = True
                        break
            if found_prefix_match: break
            if kind_norm.endswith('s') and kind_norm[:-1] == name_norm:
                covered.add(gcp_type)
                break
    return covered

def is_leaf(patterns):
    for p in patterns:
        segments = [s for s in p.split('/') if s]
        if len(segments) == 4:
            if segments[0] in ["projects", "folders", "organizations"]:
                return True
        if len(segments) == 6:
            if segments[0] == "projects" and segments[2] in ["locations", "regions"]:
                return True
    return False

def is_next_layer(patterns):
    for p in patterns:
        segments = [s for s in p.split('/') if s]
        if len(segments) == 6:
            if segments[0] in ["projects", "folders", "organizations"] and segments[2] not in ["locations", "regions"]:
                return True
        if len(segments) == 8:
            if segments[0] == "projects" and segments[2] in ["locations", "regions"]:
                return True
    return False

def is_next_next_layer(patterns):
    for p in patterns:
        segments = [s for s in p.split('/') if s]
        if len(segments) == 8:
            if segments[0] in ["projects", "folders", "organizations"] and segments[2] not in ["locations", "regions"]:
                return True
        if len(segments) == 10:
            if segments[0] == "projects" and segments[2] in ["locations", "regions"]:
                return True
    return False

def get_layer(patterns, ops):
    has_create = 'CREATE' in ops
    has_delete = 'DELETE' in ops

    if has_create and has_delete:
        if is_leaf(patterns):
            return "Easy (Leaf)"
        elif is_next_layer(patterns):
            return "Next Layer (1 Parent)"
        elif is_next_next_layer(patterns):
            return "Next Next Layer (2 Parents)"
        else:
            return "Deeply Nested"

    if len(ops) > 0:
        if not has_create:
            return "Adoptable"
        else:
            return "Partially Manageable"

    return "Not Manageable"

SERVICE_PREFIXES_DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                                    "..", "..", "..", "dev", "tools", "controllerbuilder", "serviceprefixes")

def load_service_prefixes(prefixes_dir=SERVICE_PREFIXES_DIR):
    """Returns {"prefixes": {api: servicePrefix}, "acronyms": {word: replacement}, "entries": [...]}.

    Prefixes come from service-prefixes.yaml (approved) and
    service-prefix-pending.yaml (proposed); acronyms from acronyms.yaml. These
    files have a fixed, hand-maintained layout, so they are parsed line by line
    to avoid a PyYAML dependency.

    "entries" has every API entry in file order, approved first, as
    {"api", "prefix", "packages", "pending"}; "packages" is its protoPackages.
    "prefixes" keeps the first prefix listed for an api.
    """
    prefixes = {}
    entries = []
    for name in ("service-prefixes.yaml", "service-prefix-pending.yaml"):
        entry = None
        in_packages = False
        with open(os.path.join(prefixes_dir, name), 'r') as f:
            for line in f:
                m = re.match(r'^  - api:\s*(\S+)\s*$', line)
                if m:
                    entry = {"api": m.group(1), "prefix": "", "packages": [],
                             "pending": name == "service-prefix-pending.yaml"}
                    entries.append(entry)
                    in_packages = False
                    continue
                if not entry:
                    continue
                m = re.match(r'^    servicePrefix:\s*(\S+)\s*$', line)
                if m:
                    entry["prefix"] = entry["prefix"] or m.group(1)
                    prefixes.setdefault(entry["api"], m.group(1))
                if re.match(r'^    \w+:', line):
                    in_packages = bool(re.match(r'^    protoPackages:\s*$', line))
                    continue
                m = re.match(r'^      - (\S+)\s*$', line)
                if m and in_packages:
                    entry["packages"].append(m.group(1))

    acronyms = {}
    in_acronyms = False
    with open(os.path.join(prefixes_dir, "acronyms.yaml"), 'r') as f:
        for line in f:
            if line.startswith("acronyms:"):
                in_acronyms = True
                continue
            m = re.match(r'^  (\S+):\s*(\S+)\s*$', line)
            if in_acronyms and m:
                acronyms[m.group(1)] = m.group(2)

    return {"prefixes": prefixes, "acronyms": acronyms, "entries": entries}

def load_deprecated_services():
    deprecated_file = os.path.join(os.path.dirname(__file__), "deprecated_services.json")
    deprecated_set = set()
    if os.path.exists(deprecated_file):
        with open(deprecated_file, 'r') as f:
            deprecated_data = json.load(f)
            for item in deprecated_data:
                service_base = item["service"].replace(".googleapis.com", "").lower()
                for kind in item["kinds"]:
                    deprecated_set.add((service_base, kind.lower()))
    return deprecated_set

service_prefixes_config = load_service_prefixes()
service_prefixes = service_prefixes_config.get("prefixes", {})
acronym_corrections = service_prefixes_config.get("acronyms", {})

def get_predicted_kcc_kind(service, gcp_name):
    prefix = service_prefixes.get(service)
    if not prefix:
        parts = re.split(r'[-_]', service)
        prefix = "".join(p.capitalize() for p in parts)

    # Standardize names that start with a lowercase prefix to their proper CamelCase prefix
    if gcp_name.lower().startswith(prefix.lower()):
        kind = prefix + gcp_name[len(prefix):]
    else:
        kind = f"{prefix}{gcp_name}"

    # Apply global case-sensitive acronym and product corrections
    for old_acr, new_acr in acronym_corrections.items():
        kind = re.sub(fr'{old_acr}([A-Z]|$)', fr'{new_acr}\1', kind)

    return kind

def prepare_repo(repo_url, target_dir, sha):
    if not os.path.exists(target_dir):
        res = run_shell(f"git clone --depth 100 {repo_url} {target_dir}")
        if res.returncode != 0:
            sys.exit(f"failed to clone {repo_url} into {target_dir}: {res.stderr.strip()}")
    if not resolve_commit(target_dir, sha):
        fetch_res = run_shell(f"git fetch --depth 1 origin {sha}", cwd=target_dir)
        if fetch_res.returncode != 0:
            run_shell("git fetch origin master --depth 100", cwd=target_dir)
    checkout_res = run_shell(f"git checkout -f {sha}", cwd=target_dir)
    if checkout_res.returncode != 0:
        sys.exit(f"failed to checkout {sha} in {target_dir}: {checkout_res.stderr.strip()}")


def export_kcc_archive(repo, sha, temp_dir):
    """Exports repo@sha into temp_dir with `git archive` without modifying repo or its .git directory.

    Returns (extract_dir, full_sha), or (None, "") if sha cannot be resolved in repo.
    """
    full = resolve_commit(repo, sha)
    if not full:
        return None, ""
    dest = os.path.join(temp_dir, "kcc-tree-%s" % full[:12])
    if os.path.exists(dest):
        return dest, full
    os.makedirs(dest, exist_ok=True)
    archive = subprocess.Popen(["git", "-C", repo, "archive", full], stdout=subprocess.PIPE)
    try:
        with tarfile.open(fileobj=archive.stdout, mode="r|") as tar:
            tar.extractall(dest)
    except Exception:
        archive.kill()
        archive.wait()
        shutil.rmtree(dest, ignore_errors=True)
        raise
    if archive.wait() != 0:
        shutil.rmtree(dest, ignore_errors=True)
        sys.exit("failed to export %s from %s with git archive" % (sha, repo))
    return dest, full

def singularize_name(name):
    """Singularizes a resource name cleanly."""
    if name.endswith('Series'):
        return name
    if name.endswith('ies'):
        return name[:-3] + 'y'
    if name.endswith('es') and name[:-2].endswith(('s', 'sh', 'ch', 'x', 'z')):
        return name[:-2]
    if name.endswith('s') and not name.endswith(('ss', 'us')):
        return name[:-1]
    return name

def canonicalize_resource_name(name):
    """Strips hierarchical prefixes (Global, Regional, Zonal) from resource names and singularizes them."""
    prefixes = ["Global", "Regional", "Zonal"]
    for p in prefixes:
        if name.startswith(p) and len(name) > len(p) and name[len(p)].isupper():
            name = name[len(p):]
            break
    return singularize_name(name)

def unify_hierarchies(resources):
    """Groups GCP resources by their canonical name to avoid overcounting."""
    unified = {}
    for rtype, info in resources.items():
        service = info['service']
        canonical_name = canonicalize_resource_name(info['name'])
        key = f"{service}/{canonical_name}"
        
        if key not in unified:
            unified[key] = {
                'service': service,
                'pkg': info['pkg'],
                'name': canonical_name,
                'ops': set(),
                'patterns': [],
                'rtypes': [] # Keep track of original rtypes
            }
        
        unified[key]['ops'].update(info['ops'])
        unified[key]['patterns'].extend(info['patterns'])
        unified[key]['rtypes'].append(rtype)

    for key in unified:
        unified[key]['patterns'] = list(dict.fromkeys(unified[key]['patterns']))

    return unified

def run_gap_analysis(googleapis_sha, kcc_sha, k, update_gap, resources_list, googleapis_dir, kcc_dir):
    """Legacy gap analysis: CRUD-based categories, gap_analysis.txt and resources_list.json."""
    gcp_raw = get_gcp_resources(googleapis_dir)
    
    # Apply Skip List before unification
    skip_file = os.path.join(os.path.dirname(__file__), "coverage_skip.json")
    skipped_count = 0
    gcp_filtered = {}
    if os.path.exists(skip_file):
        with open(skip_file, 'r') as f:
            skip_data = json.load(f)
            patterns = [re.compile(s['pattern']) for s in skip_data.get('skips', [])]
            
            for rtype, info in gcp_raw.items():
                is_skipped = False
                for p in patterns:
                    if p.match(rtype):
                        is_skipped = True
                        skipped_count += 1
                        break
                if not is_skipped:
                    gcp_filtered[rtype] = info
    else:
        gcp_filtered = gcp_raw

    # Unify hierarchies (Global/Regional/Zonal -> Base)
    gcp_resources = unify_hierarchies(gcp_filtered)
    all_gcp_raw_count = len(gcp_raw)

    kcc_resources = get_kcc_resources(kcc_dir)

    # match_resources needs to work with unified keys now
    covered = set()
    key_to_kcc_kind = {}
    kcc_map = {}
    for res in kcc_resources:
        service = res['group'].replace(".cnrm.cloud.google.com", "")
        if service not in kcc_map: kcc_map[service] = []
        kcc_map[service].append(res['kind'])

    service_aliases = {
        "cloudresourcemanager": ["resourcemanager"],
        "analyticshub": ["bigqueryanalyticshub"],
        "biglake": ["bigquerybiglake"],
        "container": ["container", "gke"],
        "sqladmin": ["sql"],
        "cloudquota": ["cloudquotas"],
        "cloudids": ["ids"],
        "file": ["filestore"],
        "bigtableadmin": ["bigtable"],
        "cloudbilling": ["billing"],
        "cloudkms": ["kms"],
        "aiplatform": ["aiplatform", "vertexai"],
        "cloudasset": ["asset"],
        "batch": ["cloudbatch"],
    }

    kcc_kind_aliases = {
        "aiplatform/EntityType": ["VertexAIFeaturestoreEntityType"],
        "aiplatform/Feature": ["VertexAIFeaturestoreEntityTypeFeature"],
        "aiplatform/Index": ["VertexAIIndex"],
        "aiplatform/IndexEndpoint": ["VertexAIIndexEndpoint"],
    }

    for key, info in gcp_resources.items():
        if key in kcc_kind_aliases:
            found_alias = False
            for alias_kind in kcc_kind_aliases[key]:
                for service_kinds in kcc_map.values():
                    if alias_kind in service_kinds:
                        covered.add(key)
                        key_to_kcc_kind[key] = alias_kind
                        found_alias = True
                        break
                if found_alias: break
            if found_alias: continue
            
        gcp_service_base = info['service']
        gcp_name = info['name']
        matched_kcc_services = []
        if key == "iam/AccessPolicy":
            matched_kcc_services = ["accesscontextmanager"]
        else:
            variants = [gcp_service_base]
            if gcp_service_base.endswith('s'):
                variants.append(gcp_service_base[:-1])
            variants.append(gcp_service_base + 's')
            
            for canonical_name, aliases in service_aliases.items():
                all_variants = [canonical_name] + aliases
                if gcp_service_base in all_variants:
                    variants.extend(all_variants)
            
            for v in set(variants):
                if v in kcc_map:
                    matched_kcc_services.append(v)
        
        if not matched_kcc_services: continue
        name_norm = gcp_name.lower()
        
        all_service_prefixes = [s.replace("-", "").lower() for s in variants]
        
        for matched_kcc_service in matched_kcc_services:
            for kcc_kind in kcc_map[matched_kcc_service]:
                kind_norm = kcc_kind.lower()
                prefixes = all_service_prefixes + [gcp_service_base.replace("-", "").lower(), "gcp", "google", "cloud", "bigquery", "api"]
                if kind_norm == name_norm:
                    covered.add(key)
                    key_to_kcc_kind[key] = kcc_kind
                    break
                found_prefix_match = False
                for p in prefixes:
                    if kind_norm.startswith(p) and len(kind_norm) > len(p):
                        if kind_norm[len(p):] == name_norm:
                            covered.add(key)
                            key_to_kcc_kind[key] = kcc_kind
                            found_prefix_match = True
                            break
                if found_prefix_match: break
                if kind_norm.endswith('s') and kind_norm[:-1] == name_norm:
                    covered.add(key)
                    key_to_kcc_kind[key] = kcc_kind
                    break
            if key in covered: break
    
    # Categorization
    all_gcp_keys = set(gcp_resources.keys())
    covered = {key for key in covered if key in all_gcp_keys}
    missing = all_gcp_keys - covered

    deprecated_services = load_deprecated_services()
    deprecated_keys = set()
    for key, info in gcp_resources.items():
        if key in key_to_kcc_kind:
            kcc_kind = key_to_kcc_kind[key]
        else:
            kcc_kind = get_predicted_kcc_kind(info['service'], info['name'])
        if (info['service'].lower(), kcc_kind.lower()) in deprecated_services:
            deprecated_keys.add(key)

    implemented_deprecated = covered & deprecated_keys
    missing_deprecated = missing & deprecated_keys

    active_covered = covered - deprecated_keys
    active_missing = missing - deprecated_keys
    
    # Calculate how many raw rtypes were unified
    total_raw_rtypes = sum(len(info['rtypes']) for info in gcp_resources.values())
    unification_count = total_raw_rtypes - len(gcp_resources)

    # Manageable = Has at least one CRUD function (excluding deprecated keys)
    manageable_gcp = {key for key, info in gcp_resources.items() if len(info['ops']) > 0}
    missing_manageable = manageable_gcp - covered - deprecated_keys

    # Fully Manageable = Has both CREATE and DELETE functions (excluding deprecated keys)
    fully_manageable_gcp = {key for key, info in gcp_resources.items() if 'CREATE' in info['ops'] and 'DELETE' in info['ops']}
    missing_fully_manageable = fully_manageable_gcp - covered - deprecated_keys

    # Partially Manageable = Has CREATE but lacks DELETE (excluding deprecated keys)
    partially_manageable_gcp = {key for key, info in gcp_resources.items() if 'CREATE' in info['ops'] and 'DELETE' not in info['ops']}
    missing_partially_manageable = partially_manageable_gcp - covered - deprecated_keys

    # Adoptable = Has no CREATE but has at least one other CRUD function (excluding deprecated keys)
    adoptable_gcp = {key for key, info in gcp_resources.items() if 'CREATE' not in info['ops'] and len(info['ops']) > 0}
    missing_adoptable = adoptable_gcp - covered - deprecated_keys

    # Easy = Fully Manageable AND Leaf pattern
    missing_easy = {key for key in missing_fully_manageable if is_leaf(gcp_resources[key]['patterns'])}
    
    # Next Layer = Fully Manageable AND 1 parent deep
    missing_next_layer = {key for key in missing_fully_manageable if is_next_layer(gcp_resources[key]['patterns'])}
    
    # Next Next Layer = Fully Manageable AND 2 parents deep
    missing_next_next_layer = {key for key in missing_fully_manageable if is_next_next_layer(gcp_resources[key]['patterns'])}
    
    # Generate Gap Analysis Table for tracking
    gap_file = os.path.join(os.path.dirname(__file__), "gap_analysis.txt")
    list_file = os.path.join(os.path.dirname(__file__), "resources_list.json")

    total_manageable = len(covered) + len(missing_manageable)
    manageable_coverage = len(covered) / max(1, total_manageable)
    
    if update_gap:
        now = datetime.now().strftime("%Y-%m-%d %H:%M:%S")

        missing_non_manageable = len(active_missing - missing_manageable)
        missing_deeply_nested = len(missing_fully_manageable - missing_easy - missing_next_layer - missing_next_next_layer)

        analysis_lines = [
            f"Gap Analysis Snapshot - {now}",
            f"GoogleAPIs SHA: {googleapis_sha}",
            f"KCC SHA:        {kcc_sha}",
            "-" * 55,
            f"{'Metric':<30} | {'Value':<10}",
            "-" * 55,
            f"{'Total GCP Resources (Raw)':<30} | {all_gcp_raw_count:<10}",
            f"{'  ├── Processed (Unified)':<30} | {len(all_gcp_keys):<10}",
            f"{'  ├── Deprecated Resources':<30} | {len(deprecated_keys):<10}",
            f"{'  ├── Skipped Resources':<30} | {skipped_count:<10}",
            f"{'  └── Unified (Hierarchical)':<30} | {unification_count:<10}",
            "-" * 55,
            f"{'Implemented in KCC':<30} | {len(active_covered):<10}",
            f"{'Missing from KCC':<30} | {len(active_missing):<10}",
            f"{'  ├── Unmanageable':<30} | {missing_non_manageable:<10}",
            f"{'  └── Manageable':<30} | {len(missing_manageable):<10}",
            f"{'        ├── Adoptable':<30} | {len(missing_adoptable):<10}",
            f"{'        ├── Partially Manageable':<30} | {len(missing_partially_manageable):<10}",
            f"{'        └── Fully Manageable':<30} | {len(missing_fully_manageable):<10}",
            f"{'              ├── Easy (Leaf)':<30} | {len(missing_easy):<10}",
            f"{'              ├── Next Layer':<30} | {len(missing_next_layer):<10}",
            f"{'              ├── Next Next Layer':<30} | {len(missing_next_next_layer):<10}",
            f"{'              └── Deeply Nested':<30} | {missing_deeply_nested:<10}",
            "-" * 55,
            f"{'Total API Coverage':<30} | {len(covered)/max(1, len(all_gcp_keys)):.2%}",
            f"{'Manageable Coverage':<30} | {manageable_coverage:.2%}",
            ""
        ]
        
        with open(gap_file, 'w') as f:
            f.write("\n".join(analysis_lines))

    if resources_list:
        coverage_list = []
        for key, info in sorted(gcp_resources.items()):
            available_ops = sorted(list(info['ops']))
            missing_ops = sorted(list({'CREATE', 'READ', 'UPDATE', 'DELETE'} - info['ops']))
            layer = get_layer(info['patterns'], info['ops'])
            status = "deprecated" if key in deprecated_keys else ("implemented" if key in covered else "missing")

            if key in key_to_kcc_kind:
                kcc_kind = key_to_kcc_kind[key]
            else:
                kcc_kind = get_predicted_kcc_kind(info['service'], info['name'])

            coverage_list.append({
                "resource": key,
                "service": info['service'],
                "kind": kcc_kind,
                "patterns": info['patterns'],
                "layer": layer,
                "available_ops": available_ops,
                "missing_ops": missing_ops,
                "status": status
            })

        with open(list_file, 'w') as f:
            json.dump(coverage_list, f, indent=2)

    if update_gap:
        print(f"\n[SAVED] Gap analysis snapshot written to {gap_file}")
    if resources_list:
        print(f"[SAVED] All resources coverage list written to {list_file}")

    print(f"\n--- Top {k} Missing Manageable Resources ---")
    
    def sort_key(m):
        if m in missing_easy: return 0
        if m in missing_next_layer: return 1
        if m in missing_next_next_layer: return 2
        if m in missing_fully_manageable: return 3
        return 4
        
    for m in sorted(list(missing_manageable), key=lambda x: (sort_key(x), x))[:k]:
        patterns = ", ".join(gcp_resources[m]['patterns'])
        rtypes = ", ".join(gcp_resources[m]['rtypes'])
        layer = "Unknown"
        if m in missing_easy:
            layer = "Easy (Leaf)"
        elif m in missing_next_layer:
            layer = "Next Layer (1 Parent)"
        elif m in missing_next_next_layer:
            layer = "Next Next Layer (2 Parents)"
        elif m in missing_fully_manageable:
            layer = "Deeply Nested"
        elif m in missing_adoptable:
            layer = "Adoptable"
        else:
            layer = "Partially Manageable"

        available_ops = gcp_resources[m]['ops']
        missing_ops = {'CREATE', 'READ', 'UPDATE', 'DELETE'} - available_ops
        print(f"  - {m}")
        print(f"    Patterns:      {patterns}")
        print(f"    ProtoPath:     {rtypes}")
        print(f"    Layer:         {layer}")
        print(f"    Available Ops: {sorted(list(available_ops)) if available_ops else 'None'}")
        print(f"    Missing Ops:   {sorted(list(missing_ops)) if missing_ops else 'None'}")

# =============================================================================
# Manageability mode (--manageability)
#
# Classifies every resource in googleapis as Fully Manageable, Partially
# Manageable (no DELETE / no CREATE), Needs review or Dropped, by what its API
# can do. What KCC has for it is recorded next to that (kcc_status,
# kcc_stability) and never drops a resource. KCC kinds that no googleapis
# resource maps to are listed too, so every kind is on the list. Each dropped
# row carries the reason and a link (GitHub permalink) to the rule or data that
# dropped it. See README.md ("Manageability Mode") for the rules.
#
# Unlike the legacy gap analysis above, this mode reads a protoc-compiled
# descriptor set (exact RPC names, HTTP bindings, request fields and
# deprecation options) and re-implements the gates that controllerbuilder
# enforces in generate-types (non-GA, deprecated, non-declarative) and the
# server-generated ID check in generate-identity, reading their data straight
# from the KCC checkout so the list stays in sync with the tooling.
# =============================================================================

KCC_GITHUB = "https://github.com/GoogleCloudPlatform/k8s-config-connector/blob/%s/%s"
GOOGLEAPIS_GITHUB = "https://github.com/googleapis/googleapis/blob/%s/%s"
GREENFIELD_REL = "hack/tools/greenfield"
ND_REL = "dev/tools/controllerbuilder/pkg/commands/generatetypes/nondeclarative.go"
DEP_REL = "dev/tools/controllerbuilder/pkg/commands/generatetypes/deprecated.go"
SERVICE_PREFIXES_REL = "dev/tools/controllerbuilder/serviceprefixes"
CRD_REL = "config/crds/resources"
STATIC_CONFIG_REL = "pkg/controller/resourceconfig/static_config.go"
DIRECT_CONTROLLERS_REL = "pkg/controller/direct"
APIS_REL = "apis"
BUILD_RELEASE_BUNDLE_REL = "dev/tasks/build-release-bundle"
# Rule data next to this script (GREENFIELD_REL) that the list is computed from.
RULE_FILES = ("coverage_skip.json", "policy_exclusions.json", "deprecated_services.json", "cp_resources_list.json",
              "saas_exclusions.json", "manual_setup.json", "blocked_on_v1beta1_feature_gap.json",
              "non_blocking_test_requirements.json")
# Every file of the KCC tree that the list is computed from. meta.kcc_ref is the newest commit that changed one
# of them (see kcc_input_commit), so the list only changes when its inputs do. Read them through kcc_input_path.
KCC_INPUT_PATHS = (APIS_REL, CRD_REL, DIRECT_CONTROLLERS_REL, STATIC_CONFIG_REL, ND_REL, DEP_REL,
                   SERVICE_PREFIXES_REL, BUILD_RELEASE_BUNDLE_REL) + tuple(
                       "%s/%s" % (GREENFIELD_REL, f) for f in RULE_FILES)
# Mirrors isNonGAProto in dev/tools/controllerbuilder/pkg/commands/generatetypes/generatetypescommand.go.
NONGA_SEGMENT_RE = re.compile(r"(?i)^v[0-9]+[a-z0-9]*(alpha|beta)[a-z0-9]*$")
VERSION_SEGMENT_RE = re.compile(r"^v\d+[a-z0-9]*$")
# One word of a PascalCase name: Api, Hub, URL, V2. Mirrors pascalWordRe in tests/apichecks/kind_name_violations_test.go.
PASCAL_WORD_RE = re.compile(r"[A-Z]+[a-z0-9]*|[a-z0-9]+")
PB_TYPE_STRING = 9
PB_TYPE_MESSAGE = 11

DECISION_IN_SCOPE_RELEASED = "In-Scope (Released)"
DECISION_IN_SCOPE_TIER_1 = "In-Scope (Tier 1)"
DECISION_IN_SCOPE_TIER_2 = "In-Scope (Tier 2)"
DECISION_LEGACY_EXCEPTION = "In-Scope (Legacy Exception)"
DECISION_NEEDS_REVIEW = "In-Scope (Needs Review)"
DECISION_NO_GOOGLEAPIS = "No googleapis resource"
DECISION_DROPPED = "Dropped"
DECISION_ORDER = [
    DECISION_IN_SCOPE_RELEASED,
    DECISION_IN_SCOPE_TIER_1,
    DECISION_IN_SCOPE_TIER_2,
    DECISION_LEGACY_EXCEPTION,
    DECISION_NEEDS_REVIEW,
    DECISION_NO_GOOGLEAPIS,
    DECISION_DROPPED,
]
IN_SCOPE_DECISIONS = frozenset([
    DECISION_IN_SCOPE_RELEASED,
    DECISION_IN_SCOPE_TIER_1,
    DECISION_IN_SCOPE_TIER_2,
    DECISION_LEGACY_EXCEPTION,
    DECISION_NEEDS_REVIEW,
])
# kcc_status: how far KCC is with a resource. It doesn't depend on the version the kind serves (kcc_stability).
STATUS_NET_NEW = "net-new"
STATUS_BROWNFIELD = "brownfield (TF/DCL)"
STATUS_TYPES_ONLY = "in progress (types only)"
STATUS_DIRECT = "implemented (direct)"
STATUS_OTHER = "implemented (other controller)"
STATUS_ORDER = [STATUS_NET_NEW, STATUS_BROWNFIELD, STATUS_TYPES_ONLY, STATUS_DIRECT, STATUS_OTHER]
STATUS_SHORT = {STATUS_NET_NEW: "net-new", STATUS_BROWNFIELD: "brownfield", STATUS_TYPES_ONLY: "types-only",
                STATUS_DIRECT: "direct", STATUS_OTHER: "other-ctrl"}
# kcc_stability: a kind is stable when it serves v1beta1, and alpha when it only serves v1alpha1. Empty for net-new.
STABILITY_STABLE = "stable"
STABILITY_ALPHA = "alpha"
# Drop reasons in precedence order; policy:<reason> drops (policy_exclusions.json) sort last.
DROP_ORDER = ["non-gcp", "deprecated", "non-ga-only", "no-public-proto",
              "no-crud", "read-only",
              "nondeclarative:no-actual-state", "nondeclarative:ephemeral",
              "nondeclarative:data-plane", "nondeclarative:bulk-rpc",
              "nondeclarative:cross-resource-side-effects",
              "skip-list", "example-api", "non-gcp-env",
              "saas", "manual-setup", "blocked-on-v1beta1-feature-gap", "parent-dropped"]

# Proto packages and physical-hardware resources targeting non-GCP deployments/environments.
NON_GCP_ENV_PACKAGES = (
    ("google.spanner.admin.omni.", "Spanner Omni deployment (%s), non-GCP environment"),
    ("google.spanner.auth.", "Spanner Omni standalone user auth (%s), non-GCP environment"),
    ("google.devtools.resultstore.", "Bazel ResultStore (%s), non-GCP build tool service"),
    ("google.cloud.gsuiteaddons.", "Google Workspace add-ons (%s), non-GCP environment"),
    ("google.cloud.channel.", "Cloud Channel Partner Sales Console resale across GCP/Workspace/Maps/Chrome using apps.order DwD auth (%s), non-GCP environment"),
    ("google.cloud.baremetalsolution.", "Bare Metal Solution dedicated physical bare-metal hardware under specialized allowlist-only access (%s), non-GCP environment"),
)
NON_GCP_ENV_RESOURCE_TYPES = {
    "vmmigration.googleapis.com/DatacenterConnector": "On-prem VMware OVA connector appliance requiring external vCenter environment, non-GCP environment",
    "vmmigration.googleapis.com/MigratingVm": "External VMware vCenter/AWS source VM migration targeting non-GCP source VM inventory, non-GCP environment",
    "vmmigration.googleapis.com/Source": "External VMware vCenter/AWS migration source environment outside GCP, non-GCP environment",
}

MANAGEABILITY_COLUMNS = [
    "id", "decision", "kcc_status", "kcc_stability", "api_group", "api_family", "kind", "resource_type", "service",
    "api_area", "layer", "ops", "flags", "drop_reason", "drop_detail", "drop_link", "all_drop_reasons",
    "server_generated_id", "nondeclarative_go", "kcc_kinds", "kcc_match", "kcc_link", "in_cp_list", "proto_message",
    "proto_link", "other_packages", "patterns", "in_local_googleapis", "first_googleapis_sha", "first_googleapis_link",
    "rpcs", "unannotated", "ga", "predicted_kind",
]

# API groups: Google Cloud is google.cloud.* plus the Cloud APIs whose protos live in other packages.
API_GROUP_CLOUD = "Google Cloud"
API_GROUP_OTHER = "Other Google APIs"
API_GROUP_ORDER = [API_GROUP_CLOUD, API_GROUP_OTHER]
CLOUD_PACKAGE_PREFIXES = (
    "google.cloud.", "google.spanner.", "google.bigtable.", "google.iam.", "google.storage.", "google.storagetransfer.",
    "google.logging.", "google.monitoring.", "google.pubsub.", "google.firestore.", "google.datastore.",
    "google.appengine.", "google.container.", "google.privacy.dlp.", "google.identity.accesscontextmanager.",
    "google.api.",  # API Keys, Cloud Quotas, Service Usage, Service Management
    "google.devtools.",  # Artifact Registry, Cloud Build, Cloud Trace, Profiler, Error Reporting, ...
    "google.dataflow.",  # Dataflow v1beta3
    "google.firebase.",  # Firebase FCM Connection
    "google.partner.aistreams.",  # AI Streams v1alpha1
    "grafeas.",  # Container Analysis
)
OTHER_API_FAMILIES = (  # everything else is "Misc" (Health, Gemini API, Actions, Home, ChromeOS, ...)
    ("google.apps.", "Workspace"), ("google.chat.", "Workspace"),
    ("google.ads.", "Ads & Marketing"), ("google.marketingplatform.", "Ads & Marketing"),
    ("google.analytics.", "Ads & Marketing"),
    ("google.shopping.", "Shopping"),
    ("google.maps.", "Maps"), ("maps.", "Maps"), ("google.streetview.", "Maps"),
)


def api_group_of(pkg):
    """-> (api_group, api_family). Rows without a proto package are KCC (Google Cloud) kinds."""
    if not pkg or pkg.startswith(CLOUD_PACKAGE_PREFIXES):
        return API_GROUP_CLOUD, ""
    for prefix, family in OTHER_API_FAMILIES:
        if pkg.startswith(prefix):
            return API_GROUP_OTHER, family
    return API_GROUP_OTHER, "Misc"

# googleapis resource type -> KCC kinds whose names don't follow the proto message name (added to other matches).
MANUAL_KIND_ALIASES = {
    "iam.googleapis.com/Role": ["IAMCustomRole"],
    "sqladmin.googleapis.com/DatabaseInstance": ["SQLInstance"],
    "sourcerepo.googleapis.com/Repo": ["SourceRepoRepository"],
    "storagetransfer.googleapis.com/TransferJob": ["StorageTransferJob"],
    "compute.googleapis.com/NetworkEndpointGroup": ["ComputeNetworkEndpointGroup", "ComputeRegionNetworkEndpointGroup",
                                                    "ComputeGlobalNetworkEndpointGroup"],
    "compute.googleapis.com/Project": ["ComputeProjectMetadata", "ComputeSharedVPCHostProject",
                                       "ComputeSharedVPCServiceProject"],
    "appengine.googleapis.com/Service": ["AppEngineServiceSplitTraffic"],
    "grafeas.io/Note": ["ContainerAnalysisNote"],
    "grafeas.io/Occurrence": ["ContainerAnalysisOccurrence"],
    "cloudasset.googleapis.com/Feed": ["CloudAssetFolderFeed", "CloudAssetOrganizationFeed", "CloudAssetProjectFeed"],
}
# googleapis resource type -> the exact KCC kinds (replaces all other matches).
MANUAL_KIND_OVERRIDES = {
    "cloudfunctions.googleapis.com/CloudFunction": ["CloudFunctionsFunction"],  # Cloud Functions v1
    "cloudfunctions.googleapis.com/Function": ["CloudFunctions2Function"],  # Cloud Functions v2
}
# KCC kinds that are never matched to a googleapis resource by name. They set the IAM allow policy of another
# resource (getIamPolicy/setIamPolicy), which no API declares as a resource of its own: IAMPolicy is not the
# deny policy google.iam.v2.Policy. They are listed under DECISION_NO_GOOGLEAPIS like every unmatched kind.
KCC_ONLY_KINDS = frozenset(["IAMAuditConfig", "IAMPartialPolicy", "IAMPolicy", "IAMPolicyMember"])
# googleapis service -> KCC API group prefixes, used to find TF/DCL kinds (which have no +kcc:proto annotations).
MATCH_SERVICE_ALIASES = {
    "cloudresourcemanager": ["resourcemanager", "tags"], "analyticshub": ["bigqueryanalyticshub"],
    "biglake": ["bigquerybiglake"], "container": ["container", "gke"], "sqladmin": ["sql"],
    "cloudquota": ["cloudquotas"], "cloudids": ["ids", "cloudids"], "file": ["filestore"],
    "bigtableadmin": ["bigtable"], "cloudbilling": ["billing", "billingbudgets"], "cloudkms": ["kms"],
    "aiplatform": ["aiplatform", "vertexai"], "cloudasset": ["asset"], "batch": ["cloudbatch"],
    "bigquerydatatransfer": ["bigquerydatatransfer"], "cloudscheduler": ["cloudscheduler"],
    "cloudfunctions": ["cloudfunctions", "cloudfunctions2"], "run": ["run"], "iam": ["iam"],
    "storagetransfer": ["storagetransfer"], "cloudbuild": ["cloudbuild"], "cloudidentity": ["cloudidentity"],
    "osconfig": ["osconfig"], "datacatalog": ["datacatalog"], "monitoring": ["monitoring"],
}
# Services skipped when synthesizing resources for unannotated APIs (shared types, Ads, LRO, IAM policy).
# Top-level `google.api` holds shared types (`HttpBody`, `MonitoredResourceDescriptor`), checked with exact equality.
SYNTH_SKIP_PACKAGE_PREFIXES = ("google.ads.", "google.longrunning", "google.iam.v1", "grafeas")
SYNTH_SKIP_EXACT_PACKAGES = ("google.api",)
# Specific unannotated resource types excluded from synthesis (and therefore from total counts).
SYNTH_SKIP_TYPES = {
    # Not a standalone resource — it is conceptually the `backup_config` field (`BackupConfig`, volume.proto:526)
    # on `NetAppVolume`, not a separate CRUD resource. It only gets synthesized by Loop B because:
    #   1. `UpdateBackupConfig` is a custom action (`POST .../storagePools/*:updateBackupConfig`,
    #      cloud_netapp_service.proto:943), not a standard REST PATCH/PUT update.
    #   2. `ListBackupConfigs` returns a 2-field wrapper tuple `VolumeBackupConfig { volume_uuid, backup_config }`
    #      (volume.proto:219) with no `google.api.resource` annotation, no `name` field, and no Create/Get/Delete RPC.
    # Because `Volume` references `BackupConfig` rather than the wrapper name `VolumeBackupConfig`, a field-type
    # check alone would miss it; excluding it here keeps it out of the resource universe and total counts.
    "netapp.googleapis.com/VolumeBackupConfig": (
        "Not a standalone resource; wrapper tuple for Volume.backup_config paired with a custom "
        "POST :updateBackupConfig action on StoragePool."
    ),
}
# Parent collections that don't count towards the layer depth.
LAYER_SKIP_PARENTS = {"projects", "folders", "organizations", "billingAccounts", "locations", "regions", "zones",
                      "global"}
# Second-wave non-standard creation/mutation/deletion verbs checked in ops_for only when first wave finds no C or U.
SECOND_WAVE_CREATE_PREFIXES = ("Enable", "Add", "Train", "Assign", "Grant", "Initialize", "Place")
SECOND_WAVE_UPDATE_PREFIXES = ("Modify",)
SECOND_WAVE_DELETE_PREFIXES = ("Revoke",)
SECOND_WAVE_CREATE_RPCS = {
    "analyticshub.googleapis.com/Subscription": ("SubscribeListing", "SubscribeDataExchange"),
    "bigquerydatatransfer.googleapis.com/Run": ("ScheduleTransferRuns", "StartManualTransferRuns"),
    "bigtableadmin.googleapis.com/Snapshot": ("SnapshotTable",),
    "memorystore.googleapis.com/Backup": ("BackupInstance",),
    "osconfig.googleapis.com/PatchJob": ("ExecutePatchJob",),
    "redis.googleapis.com/Backup": ("BackupCluster",),
    "translate.googleapis.com/AdaptiveMtFile": ("ImportAdaptiveMtFile",),
}


# --- Minimal, dependency-free decoder for a protoc FileDescriptorSet ---------
def _pb_varint(b, i):
    r = 0
    s = 0
    while True:
        x = b[i]
        i += 1
        r |= (x & 0x7F) << s
        if x < 0x80:
            return r, i
        s += 7


def _pb_fields(b):
    i = 0
    n = len(b)
    while i < n:
        key, i = _pb_varint(b, i)
        fn, wt = key >> 3, key & 7
        if wt == 0:
            v, i = _pb_varint(b, i)
        elif wt == 2:
            ln, i = _pb_varint(b, i)
            v = b[i:i + ln]
            i += ln
        elif wt == 1:
            v = b[i:i + 8]
            i += 8
        elif wt == 5:
            v = b[i:i + 4]
            i += 4
        else:
            raise ValueError("unsupported protobuf wire type %d" % wt)
        yield fn, wt, v


def _pb_str(v):
    return bytes(v).decode("utf-8", "replace")


def _pb_packed(v):
    out = []
    i = 0
    while i < len(v):
        x, i = _pb_varint(v, i)
        out.append(x)
    return out


def _pb_resource(v):
    r = {"type": "", "patterns": [], "plural": ""}
    for fn, _, x in _pb_fields(v):
        if fn == 1:
            r["type"] = _pb_str(x)
        elif fn == 2:
            r["patterns"].append(_pb_str(x))
        elif fn == 5:
            r["plural"] = _pb_str(x)
    return r


_PB_HTTP_VERBS = {2: "GET", 3: "PUT", 4: "POST", 5: "DELETE", 6: "PATCH"}


def _pb_http(v, out, depth=0):
    for fn, _, x in _pb_fields(v):
        if fn in _PB_HTTP_VERBS:
            out.append((_PB_HTTP_VERBS[fn], _pb_str(x)))
        elif fn == 8:  # custom
            kind = path = ""
            for f2, _, y in _pb_fields(x):
                if f2 == 1:
                    kind = _pb_str(y)
                elif f2 == 2:
                    path = _pb_str(y)
            out.append((kind, path))
        elif fn == 11 and depth == 0:  # additional_bindings
            _pb_http(x, out, depth + 1)


def _pb_field(v):
    name, ftype, type_name, behaviors = "", 0, "", []
    for fn, _, x in _pb_fields(v):
        if fn == 1:
            name = _pb_str(x)
        elif fn == 5:
            ftype = x
        elif fn == 6:
            type_name = _pb_str(x)
        elif fn == 8:
            for f2, w2, y in _pb_fields(x):
                if f2 == 1052:  # google.api.field_behavior
                    behaviors.extend(_pb_packed(y) if w2 == 2 else [y])
    return (name, ftype, type_name, tuple(behaviors))


def _pb_message(v, prefix, fname, out):
    m = {"name": "", "fields": [], "deprecated": False, "resource": None, "file": fname}
    nested = []
    for fn, _, x in _pb_fields(v):
        if fn == 1:
            m["name"] = _pb_str(x)
        elif fn == 2:
            m["fields"].append(_pb_field(x))
        elif fn == 3:
            nested.append(x)
        elif fn == 7:
            for f2, _, y in _pb_fields(x):
                if f2 == 3:
                    m["deprecated"] = bool(y)
                elif f2 == 1053:  # google.api.resource
                    m["resource"] = _pb_resource(y)
    m["full"] = prefix + "." + m["name"]
    out.append(m)
    for x in nested:
        _pb_message(x, m["full"], fname, out)


def _pb_service(v, pkg, fname):
    svc = {"name": "", "methods": [], "deprecated": False, "default_host": "", "file": fname}
    raw = []
    for fn, _, x in _pb_fields(v):
        if fn == 1:
            svc["name"] = _pb_str(x)
        elif fn == 2:
            raw.append(x)
        elif fn == 3:
            for f2, _, y in _pb_fields(x):
                if f2 == 33:
                    svc["deprecated"] = bool(y)
                elif f2 == 1049:  # google.api.default_host
                    svc["default_host"] = _pb_str(y)
    for x in raw:
        mt = {"name": "", "input": "", "output": "", "deprecated": False, "http": []}
        for fn, _, y in _pb_fields(x):
            if fn == 1:
                mt["name"] = _pb_str(y)
            elif fn == 2:
                mt["input"] = _pb_str(y)
            elif fn == 3:
                mt["output"] = _pb_str(y)
            elif fn == 4:
                for f2, _, z in _pb_fields(y):
                    if f2 == 33:
                        mt["deprecated"] = bool(z)
                    elif f2 == 72295728:  # google.api.http
                        _pb_http(z, mt["http"])
        svc["methods"].append(mt)
    svc["full"] = "." + (pkg + "." if pkg else "") + svc["name"]
    return svc


def decode_descriptor_set(pb_path):
    """Returns [{name, package, messages, services}] for every file in a FileDescriptorSet."""
    with open(pb_path, "rb") as f:
        data = memoryview(f.read())
    files = []
    for fn, _, fv in _pb_fields(data):
        if fn != 1:
            continue
        fd = {"name": "", "package": "", "messages": [], "services": []}
        raw_msgs, raw_svcs = [], []
        for f2, _, x in _pb_fields(fv):
            if f2 == 1:
                fd["name"] = _pb_str(x)
            elif f2 == 2:
                fd["package"] = _pb_str(x)
            elif f2 == 4:
                raw_msgs.append(x)
            elif f2 == 6:
                raw_svcs.append(x)
        prefix = "." + fd["package"] if fd["package"] else ""
        for x in raw_msgs:
            _pb_message(x, prefix, fd["name"], fd["messages"])
        for x in raw_svcs:
            fd["services"].append(_pb_service(x, fd["package"], fd["name"]))
        files.append(fd)
    return files


# --- googleapis checkout / compilation helpers --------------------------------
def git_output(repo, *args):
    r = subprocess.run(["git", "-C", repo] + list(args), capture_output=True, text=True)
    return r.stdout.strip() if r.returncode == 0 else ""


def resolve_commit(repo, sha):
    return git_output(repo, "rev-parse", "--verify", "--quiet", sha + "^{commit}")


def kcc_input_path(kcc_dir, rel):
    """Path of a KCC file or directory that the list is computed from. It must be declared in KCC_INPUT_PATHS."""
    if not any(rel == p or rel.startswith(p + "/") for p in KCC_INPUT_PATHS):
        raise ValueError("%s is read from the KCC tree but isn't in KCC_INPUT_PATHS" % rel)
    return os.path.join(kcc_dir, rel)


def kcc_input_commit(kcc_dir):
    """Returns (commit, uncommitted): the KCC commit the list is built from, and the inputs that differ from it.

    The commit is the newest one that changed a file in KCC_INPUT_PATHS, not HEAD. Both have the same inputs, so
    GitHub links to either show the same lines. This one stays the same when a commit only touches other files,
    such as the commit that checks the generated list in: running the script again on that commit rewrites
    nothing. `uncommitted` lists inputs with local changes or not yet tracked, which no commit can link to.
    """
    paths = list(KCC_INPUT_PATHS)
    head = git_output(kcc_dir, "rev-parse", "HEAD")
    commit = git_output(kcc_dir, "log", "-1", "--format=%H", "HEAD", "--", *paths)
    if not commit or subprocess.run(["git", "-C", kcc_dir, "diff", "--quiet", commit, "HEAD", "--"] + paths,
                                    capture_output=True).returncode != 0:
        commit = head
    changed = git_output(kcc_dir, "diff", "--name-only", "HEAD", "--", *paths).splitlines()
    untracked = git_output(kcc_dir, "ls-files", "--others", "--exclude-standard", "--", *paths).splitlines()
    return commit, sorted(set(changed + untracked))


def export_googleapis_protos(repo, sha, temp_dir):
    """Exports the .proto files of googleapis@sha with `git archive` (the clone's checkout is not touched)."""
    full = resolve_commit(repo, sha)
    if not full:
        return None, None
    dest = os.path.join(temp_dir, "googleapis-" + full)
    if os.path.isdir(dest):
        return dest, full
    tops = [t for t in git_output(repo, "ls-tree", "--name-only", full).split() if t in ("google", "grafeas", "backstory")]
    tmp = dest + ".partial"
    shutil.rmtree(tmp, ignore_errors=True)
    os.makedirs(tmp)
    proc = subprocess.Popen(["git", "-C", repo, "archive", full] + tops, stdout=subprocess.PIPE)
    with tarfile.open(fileobj=proc.stdout, mode="r|") as tf:
        for member in tf:
            if member.isfile() and member.name.endswith(".proto"):
                try:
                    tf.extract(member, tmp, filter="data")
                except TypeError:  # Python < 3.12
                    tf.extract(member, tmp)
    if proc.wait() != 0:
        shutil.rmtree(tmp, ignore_errors=True)
        return None, None
    os.rename(tmp, dest)
    return dest, full


def _protobuf_include_dir():
    candidates = []
    protoc = shutil.which("protoc")
    if protoc:
        candidates.append(os.path.join(os.path.dirname(os.path.realpath(protoc)), "..", "include"))
    candidates += ["/usr/include", "/usr/local/include", "/opt/homebrew/include"]
    for c in candidates:
        if os.path.exists(os.path.join(c, "google", "protobuf", "descriptor.proto")):
            return os.path.abspath(c)
    return None


def compile_descriptor_set(proto_root, out_pb):
    """Compiles every google/ and grafeas/ proto into one descriptor set (cached at out_pb)."""
    if os.path.exists(out_pb):
        return out_pb
    if not shutil.which("protoc"):
        sys.exit("protoc is required for --manageability (apt install protobuf-compiler / brew install protobuf)")
    files = []
    for top in ("google", "grafeas"):
        for root, _, names in os.walk(os.path.join(proto_root, top)):
            files += [os.path.relpath(os.path.join(root, n), proto_root) for n in names if n.endswith(".proto")]
    files.sort()
    include = _protobuf_include_dir()
    excluded = []
    for _ in range(5):  # drop protos with unresolvable imports and retry
        argfile = out_pb + ".args"
        with open(argfile, "w") as f:
            f.write("\n".join(files))
        cmd = ["protoc", "-I", proto_root] + (["-I", include] if include else [])
        cmd += ["--include_imports", "--descriptor_set_out=" + out_pb + ".partial", "@" + argfile]
        r = subprocess.run(cmd, cwd=proto_root, capture_output=True, text=True)
        if r.returncode == 0:
            os.rename(out_pb + ".partial", out_pb)
            os.remove(argfile)
            if excluded:
                print("[WARN] excluded protos that failed to compile: %s" % ", ".join(sorted(excluded)))
            return out_pb
        errors = [l for l in r.stderr.splitlines() if "warning:" not in l]
        bad = {m.group(1) for m in (re.match(r"^([\w./-]+\.proto):\d+:\d+:", l) for l in errors) if m}
        bad &= set(files)
        if not bad:
            sys.exit("protoc failed:\n" + "\n".join(errors[:40]))
        excluded += sorted(bad)
        files = [f for f in files if f not in bad]
    sys.exit("protoc kept failing; excluded so far: %s" % ", ".join(excluded))


def collect_googleapis_pins(kcc_dir):
    """Returns [(sha, users)]: the global pin (apis/git.versions) first, then per-service pins in apis/*/generate.sh."""
    pins = []
    versions = kcc_input_path(kcc_dir, APIS_REL + "/git.versions")
    if os.path.exists(versions):
        with open(versions) as f:
            for line in f:
                m = re.match(r"^https://github.com/googleapis/googleapis\s+([0-9a-f]{40})", line.strip())
                if m:
                    pins.append((m.group(1), ["global (apis/git.versions)"]))
    per_service = defaultdict(set)
    apis_dir = kcc_input_path(kcc_dir, APIS_REL)
    if os.path.isdir(apis_dir):
        for svc in sorted(os.listdir(apis_dir)):
            path = os.path.join(apis_dir, svc, "generate.sh")
            if os.path.exists(path):
                with open(path, errors="replace") as f:
                    for sha in set(re.findall(r"\b([0-9a-f]{40})\b", f.read())):
                        per_service[sha].add(svc)
    global_shas = {p[0] for p in pins}
    for sha in sorted(per_service):
        if sha not in global_shas:
            pins.append((sha, sorted(per_service[sha])))
    return pins


class GitBlobReader:
    """Reads files at arbitrary commits through one `git cat-file --batch` process."""

    def __init__(self, repo):
        self.proc = subprocess.Popen(["git", "-C", repo, "cat-file", "--batch"], stdin=subprocess.PIPE,
                                     stdout=subprocess.PIPE)
        self.cache = {}

    def get(self, sha, path):
        key = (sha, path)
        if key not in self.cache:
            self.proc.stdin.write(("%s:%s\n" % (sha, path)).encode())
            self.proc.stdin.flush()
            header = self.proc.stdout.readline().decode().split()
            if len(header) != 3:
                self.cache[key] = None
            else:
                data = self.proc.stdout.read(int(header[2]))
                self.proc.stdout.read(1)
                self.cache[key] = data.decode("utf-8", "replace")
        return self.cache[key]


def _norm(s):
    return re.sub(r"[^a-z0-9]", "", s.lower())


def apply_acronyms(name, acronyms):
    """Replaces each whole word of a PascalCase name that is a key of acronyms: UrlMap gives URLMap.

    Mirrors applyAcronyms in tests/apichecks/kind_name_violations_test.go. Words match whole, so Apis is left alone.
    """
    return PASCAL_WORD_RE.sub(lambda m: acronyms.get(m.group(0), m.group(0)), name)


def _family(pkg):
    return ".".join(seg for seg in pkg.split(".") if not VERSION_SEGMENT_RE.match(seg))


def _canonical_for_matching(name):
    for p in ("Global", "Regional", "Region", "Zonal"):
        if name.startswith(p) and len(name) > len(p) and name[len(p)].isupper():
            name = name[len(p):]
            break
    return singularize_name(name)


def _is_non_ga(pkg):
    return any(NONGA_SEGMENT_RE.match(seg) for seg in pkg.split("."))


def _major_version(pkg):
    for seg in pkg.split("."):
        m = re.match(r"^v(\d+)", seg)
        if m:
            return int(m.group(1))
    return 0


def _pattern_literals(p):
    """Port of patternLiterals in nondeclarative.go."""
    out = []
    for s in p.strip("/").split("/"):
        if s == "" or s == "*" or s.startswith("{"):
            continue
        if not out and len(s) >= 2 and s[0] == "v" and s[1].isdigit():
            continue
        out.append(s)
    return out


def _matches_resource_pattern(http_path, resource_pattern):
    """Port of matchesResourcePattern in nondeclarative.go."""
    if not http_path or not resource_pattern:
        return False
    base = http_path
    i = base.find(":")
    if i >= 0:
        base = base[:i]
    base = base.replace("{", "").replace("}", "")
    i = base.rfind("=")
    if i >= 0:
        base = base[i + 1:]
    h = _pattern_literals(base)
    return len(h) > 0 and h == _pattern_literals(resource_pattern)


def _http_to_pattern(path):
    """'/compute/v1/projects/{project}/regions/{region}/addresses/{address}' -> resource-style pattern."""
    segs = path.lstrip("/").split("/")
    for i, s in enumerate(segs):
        if VERSION_SEGMENT_RE.match(s):
            segs = segs[i + 1:]
            break
    p = "/".join(segs).split(":")[0]
    p = re.sub(r"\{[a-zA-Z0-9_.]+=([^}]*/[^}]*)\}", r"\1", p)
    p = re.sub(r"\{([a-zA-Z0-9_.]+)=[^}]*\}", r"{\1}", p)
    return p if p.startswith(("projects", "organizations", "folders", "billingAccounts")) else None


def _collection_of(pattern):
    lits = [s for s in pattern.split("/") if s and not s.startswith("{")]
    return lits[-1] if lits else ""


def _read_text(path):
    with open(path, encoding="utf-8", errors="replace") as f:
        return f.read()


class ManageabilityClassifier:
    def __init__(self, files, googleapis_sha, proto_root, kcc_dir, kcc_ref, script_dir, pins, blob_reader,
                 gcp_only=False, use_local_rules=False):
        self.googleapis_sha = googleapis_sha
        self.proto_root = proto_root
        self.kcc_dir = kcc_dir
        self.kcc_ref = kcc_ref
        self.script_dir = script_dir
        self.script_repo_root = os.path.abspath(os.path.join(script_dir, "..", "..", ".."))
        self.use_local_rules = use_local_rules
        self.pins = pins  # [(sha, users, {message full name -> proto file})], global pin first
        self.blobs = blob_reader
        self.gcp_only = gcp_only
        self._line_cache = {}
        self._index(files)
        self._load_rules()
        self._load_kcc_inventory()

    # --- setup ---------------------------------------------------------------
    def _index(self, files):
        self.msgs, self.svcs_by_pkg, self.svcs_by_file = {}, defaultdict(list), defaultdict(list)
        for fd in files:
            for m in fd["messages"]:
                m["pkg"] = fd["package"]
                self.msgs[m["full"]] = m
            for s in fd["services"]:
                self.svcs_by_pkg[fd["package"]].append(s)
                self.svcs_by_file[fd["name"]].append(s)

    def _kcc_text(self, rel, rule=False):
        if rule and self.use_local_rules:
            path = os.path.join(self.script_repo_root, rel)
            if os.path.exists(path):
                return _read_text(path)
        path = kcc_input_path(self.kcc_dir, rel)
        return _read_text(path) if os.path.exists(path) else ""

    def _load_rules(self):
        self._load_nondeclarative_rules()
        self._load_known_deprecated()
        # JSON configs from the analyzed KCC tree (so output depends only on the SHA inputs), with line numbers
        # for permalinks. Falls back to the copies next to this script for older KCC trees that lack them.
        self.config_fallbacks = []
        self.skips = self._load_patterns("coverage_skip.json", "skips")
        self.policy = self._load_patterns("policy_exclusions.json", "exclusions")
        self.saas_exclusions = self._load_patterns("saas_exclusions.json", "exclusions")
        self.manual_setup = self._load_patterns("manual_setup.json", "exclusions")
        self.blocked_on_v1beta1_feature_gap = self._load_patterns("blocked_on_v1beta1_feature_gap.json", "exclusions")
        self.non_blocking_test_reqs = self._load_patterns("non_blocking_test_requirements.json", "flags")
        self._load_blocked_kinds()
        self._load_deprecated_kinds()
        self._load_cp_keys()
        self._load_kind_naming()

    def _load_nondeclarative_rules(self):
        """Loads collection/resource-type maps, bulk prefixes, and rule line numbers from nondeclarative.go."""
        self.ephemeral, self.leaf = {}, {}
        self.ephemeral_types, self.data_plane_types, self.cross_resource_types = {}, {}, {}
        self.bulk_prefixes, self.nd_rule_lines = [], {}
        nd = self._kcc_text(ND_REL, rule=True)
        if not nd:
            print("[WARN] %s not found; non-declarative drops are disabled" % ND_REL)
        block_targets = {
            "var ephemeralCollectionSegments": self.ephemeral,
            "var nonDeclarativeLeafCollections": self.leaf,
            "var nonDeclarativeEphemeralResourceTypes": self.ephemeral_types,
            "var nonDeclarativeDataPlaneResourceTypes": self.data_plane_types,
            "var nonDeclarativeCrossResourceSideEffectsResourceTypes": self.cross_resource_types,
            "var bulkDataPlaneRPCPrefixes": self.bulk_prefixes,
        }
        rule_needles = (
            ("1.1", "if !hasCreate && !hasUpdate && (hasGet || hasDelete)"),
            ("1.2", "if hasCreate && !hasUpdate && (!hasDelete || hasCancel)"),
            ("3.1", "if len(bulkRPCs) > 0"),
        )
        block = None
        for i, ln in enumerate(nd.splitlines(), 1):
            matched_header = next((target for prefix, target in block_targets.items() if ln.startswith(prefix)), None)
            if matched_header is not None:
                block = matched_header
            elif ln.startswith("}"):
                block = None
            elif isinstance(block, dict):
                m = re.match(r'^\s+"([^"]+)":\s+"([^"]+)",', ln)
                if m:
                    block[m.group(1)] = (m.group(2), i)
            elif isinstance(block, list):
                m = re.match(r'^\s+"(\w+)",', ln)
                if m:
                    block.append(m.group(1))
            for key, needle in rule_needles:
                if needle in ln:
                    self.nd_rule_lines[key] = i

    def _load_known_deprecated(self):
        """Loads retired GA packages without `option deprecated` from deprecated.go."""
        self.known_deprecated = {}
        for i, ln in enumerate(self._kcc_text(DEP_REL, rule=True).splitlines(), 1):
            m = re.match(r'^\s+"(google\.[\w.]+)": "([^"]+)",', ln)
            if m:
                self.known_deprecated[m.group(1)] = (m.group(2), i)

    def _load_blocked_kinds(self):
        """Loads unreleased alpha kinds listed in dev/tasks/build-release-bundle's BLOCKED_KINDS array."""
        self.blocked_kinds = set()
        bundle_script = self._kcc_text(BUILD_RELEASE_BUNDLE_REL)
        m_blocked = (re.search(r"BLOCKED_KINDS=\(\s*\n(.*?)\n\)", bundle_script, re.S)
                     or re.search(r"BLOCKED_KINDS=\((.*?)\)", bundle_script, re.S))
        if not m_blocked:
            return
        for ln in m_blocked.group(1).splitlines():
            val = ln.split("#")[0].strip().strip('"').strip("'")
            if val:
                self.blocked_kinds.add(val.lower())

    def _load_deprecated_kinds(self):
        self.deprecated_kinds = {}
        path = self._config_path("deprecated_services.json")
        if not path:
            return
        text = _read_text(path)
        lines = text.splitlines()
        for item in json.loads(text):
            base = item["service"].replace(".googleapis.com", "").lower()
            ln = next((i for i, l in enumerate(lines, 1) if '"service": "%s"' % item["service"] in l), None)
            for kind in item["kinds"]:
                self.deprecated_kinds[(base, kind.lower())] = (item["name"], item["evidence"], ln)

    def _load_cp_keys(self):
        self.cp_keys = set()
        path = self._config_path("cp_resources_list.json")
        if not path:
            return
        for item in json.loads(_read_text(path)):
            self.cp_keys.add(("res", item.get("resource", "").lower()))
            self.cp_keys.add(("kind", _norm(item.get("kind", ""))))

    def _load_kind_naming(self):
        """Loads the service prefixes and acronyms that Kind names are built from (SERVICE_PREFIXES_REL).

        They come from the analyzed KCC tree. A tree from before those files existed uses the ones in this
        script's checkout, which is recorded in config_fallbacks.
        """
        self.prefix_by_pkg, self.prefix_by_family, self.prefix_by_api, self.kind_acronyms = {}, {}, {}, {}
        self.kind_naming = {"source": "", "approved_prefixes": 0, "pending_prefixes": 0, "acronyms": 0}
        files = ("service-prefixes.yaml", "service-prefix-pending.yaml", "acronyms.yaml")
        prefixes_dir = SERVICE_PREFIXES_DIR if self.use_local_rules else kcc_input_path(self.kcc_dir, SERVICE_PREFIXES_REL)
        if not all(os.path.exists(os.path.join(prefixes_dir, f)) for f in files):
            prefixes_dir = SERVICE_PREFIXES_DIR if not self.use_local_rules else kcc_input_path(self.kcc_dir, SERVICE_PREFIXES_REL)
            if not all(os.path.exists(os.path.join(prefixes_dir, f)) for f in files):
                print("[WARN] %s not found; Kind names are guessed from the API names" % SERVICE_PREFIXES_REL)
                return
            if not self.use_local_rules:
                self.config_fallbacks.append(SERVICE_PREFIXES_REL)
        naming = load_service_prefixes(prefixes_dir)
        entries = [e for e in naming["entries"] if e["prefix"]]
        if len(entries) != len(naming["entries"]):
            print("[WARN] no servicePrefix could be read in %s for: %s" % (
                SERVICE_PREFIXES_REL, ", ".join(e["api"] for e in naming["entries"] if not e["prefix"])))
        families = defaultdict(list)
        for i, e in enumerate(entries):
            self.prefix_by_api.setdefault(e["api"], e)
            for pkg in e["packages"]:
                self.prefix_by_pkg.setdefault(pkg, e)
                if i not in families[_family(pkg)]:
                    families[_family(pkg)].append(i)
        self.prefix_by_family = {fam: entries[ids[0]] for fam, ids in families.items() if len(ids) == 1}
        self.kind_acronyms = naming["acronyms"]
        self.kind_naming = {"source": SERVICE_PREFIXES_REL,
                            "approved_prefixes": sum(1 for e in entries if not e["pending"]),
                            "pending_prefixes": sum(1 for e in entries if e["pending"]),
                            "acronyms": len(self.kind_acronyms)}

    def _config_path(self, fname):
        if self.use_local_rules:
            path = os.path.join(self.script_dir, fname)
            if os.path.exists(path):
                return path
            path = kcc_input_path(self.kcc_dir, "%s/%s" % (GREENFIELD_REL, fname))
            return path if os.path.exists(path) else None
        path = kcc_input_path(self.kcc_dir, "%s/%s" % (GREENFIELD_REL, fname))
        if os.path.exists(path):
            return path
        path = os.path.join(self.script_dir, fname)
        if os.path.exists(path):
            self.config_fallbacks.append(fname)
            return path
        return None

    def _service_prefix(self, service, pkg):
        """Returns (service prefix, "approved" | "pending" | "unlisted") for a resource of an API.

        The API is the one whose protoPackages lists the proto package, as in TestKindNamesFollowServicePrefixes
        (tests/apichecks). A package no generate.sh uses yet is matched without its version, then by API name.
        An API in neither service-prefix file is "unlisted": its prefix is a guess from the API name.
        """
        entry = (self.prefix_by_pkg.get(pkg) or self.prefix_by_family.get(_family(pkg))
                 or self.prefix_by_api.get(service))
        if not entry:
            return "".join(p.capitalize() for p in re.split(r"[-_]", service)), "unlisted"
        return entry["prefix"], "pending" if entry["pending"] else "approved"

    def _strip_full_prefix_repeat(self, prefix, name):
        """Drops leading whole words of name when they repeat the full service prefix: APIHub + ApiHubInstance -> Instance."""
        words = PASCAL_WORD_RE.findall(name)
        for n in range(len(words), 0, -1):
            if len("".join(words[:n])) == len(prefix) and prefix.lower() == "".join(words[:n]).lower():
                return "".join(words[n:])
        return name

    def _singularize_settings(self, name):
        """Singularizes a trailing Settings word to Setting (SecuritySettings -> SecuritySetting)."""
        if name.endswith("Settings"):
            return name[:-1]
        return name

    def _predicted_kind(self, service, pkg, name):
        """The Kind a new resource gets: <service prefix><proto message>, with a full leading repeat of the service
        prefix removed, trailing *Settings singularized to *Setting, and acronyms applied to the remainder.

        sqladmin + BackupRun gives SQLAdminBackupRun; accessapproval + AccessApprovalSettings gives
        AccessApprovalSetting. Partial suffix repeats (OracleDatabase + DatabaseConnection ->
        OracleDatabaseDatabaseConnection) are kept. This is the name TestKindNamesFollowServicePrefixes expects.
        """
        prefix = self._service_prefix(service, pkg)[0]
        trimmed = self._strip_full_prefix_repeat(prefix, name)
        return self._singularize_settings(prefix + apply_acronyms(trimmed, self.kind_acronyms))

    def _kind_without_repeat(self, prefix, name):
        """Returns the Kind that says trailing repeated words once, or "" if <prefix><message> repeats nothing
        or only had a full-prefix repeat (already stripped automatically by _predicted_kind).

        A message can start with the words its service prefix ends with: CloudBuild + BuildTrigger gives
        CloudBuildBuildTrigger, and CloudBuildTrigger says them once. Using that Kind needs a knownKindNames
        entry in tests/apichecks/kind_name_violations_test.go.
        """
        words = PASCAL_WORD_RE.findall(name)
        for n in range(len(words), 0, -1):
            start = len(prefix) - len("".join(words[:n]))
            if start <= 0 or prefix[start:].lower() != "".join(words[:n]).lower():
                continue
            # The repeated words must start at a word of the prefix: at Database in OracleDatabase, but not at NS in DNS.
            if prefix[start].isupper() and (not prefix[start - 1].isupper()
                                            or prefix[start + 1:start + 2].islower()):
                return self._singularize_settings(prefix + apply_acronyms("".join(words[n:]), self.kind_acronyms))
        return ""

    def _load_patterns(self, fname, key):
        path = self._config_path(fname)
        if not path:
            return []
        text = _read_text(path)
        lines = text.splitlines()
        out = []
        for s in json.loads(text).get(key, []):
            needle = json.dumps(s["pattern"])
            ln = next((i for i, l in enumerate(lines, 1) if needle in l), None)
            out.append((re.compile(s["pattern"]), s["reason"], "%s/%s" % (GREENFIELD_REL, fname), ln))
        return out

    def _load_kcc_inventory(self):
        self.crd = {}
        crd_dir = kcc_input_path(self.kcc_dir, CRD_REL)
        for fname in sorted(os.listdir(crd_dir)) if os.path.isdir(crd_dir) else []:
            txt = _read_text(os.path.join(crd_dir, fname))
            g = re.search(r"^  group: (\S+)", txt, re.M)
            k = re.search(r"^    kind: (\S+)", txt, re.M)
            if g and k:
                # A version is "  - name: v1beta1", or "    name: v1beta1" when it isn't the item's first key.
                self.crd[k.group(1)] = {
                    "group": g.group(1), "file": "%s/%s" % (CRD_REL, fname),
                    "versions": set(re.findall(r"^  (?:- |  )name: (v\d+(?:alpha|beta)?\d*)\s*$", txt, re.M)),
                    "tf": 'cnrm.cloud.google.com/tf2crd: "true"' in txt,
                    "dcl": 'cnrm.cloud.google.com/dcl2crd: "true"' in txt}
        unversioned = sorted(kind for kind, c in self.crd.items() if not c["versions"])
        if unversioned:
            print("[WARN] no version could be read from the CRDs of: %s" % ", ".join(unversioned))
        self.static = {}
        for m in re.finditer(r'\{Group: "([^"]+)", Kind: "([^"]+)"\}:\s*\{DefaultController: k8s\.ReconcilerType(\w+), '
                             r'SupportedControllers: \[\]k8s\.ReconcilerType\{([^}]*)\}',
                             self._kcc_text(STATIC_CONFIG_REL)):
            self.static[m.group(2)] = (m.group(3), set(re.findall(r"ReconcilerType(\w+)", m.group(4))))
        # Rows are built from CRDs, so a kind that only static_config.go knows about would be left off the list.
        without_crd = sorted(set(self.static) - set(self.crd))
        if without_crd:
            print("[WARN] kinds in %s without a CRD are not on the list: %s"
                  % (STATIC_CONFIG_REL, ", ".join(without_crd)))
        self.registered = set()
        for root, _, names in os.walk(kcc_input_path(self.kcc_dir, DIRECT_CONTROLLERS_REL)):
            for n in names:
                if n.endswith(".go"):
                    for m in re.finditer(r"RegisterModel\((?:[a-z0-9]+\.)?(\w+?)GVK", _read_text(os.path.join(root, n))):
                        self.registered.add(m.group(1))
        # +kcc:proto annotations on <Kind>Spec / <Kind>ObservedState give exact proto -> kind matches.
        self.proto_to_kinds, self.annotated_kinds = defaultdict(set), set()
        self.kind_to_proto_families = defaultdict(set)
        for root, _, names in os.walk(kcc_input_path(self.kcc_dir, APIS_REL)):
            for n in names:
                if not n.endswith("_types.go"):
                    continue
                pending = None
                for ln in _read_text(os.path.join(root, n)).splitlines():
                    s = ln.strip()
                    m = re.match(r"//\s*\+kcc:(?:spec:|observedstate:)?proto=([\w.]+)", s)
                    if m:
                        pending = m.group(1)
                        continue
                    if s.startswith("//"):
                        continue
                    t = re.match(r"type (\w+) struct", s)
                    if t and pending:
                        tn = t.group(1)
                        kind = tn[:-4] if tn.endswith("Spec") else (tn[:-13] if tn.endswith("ObservedState") else None)
                        if kind and kind in self.crd:
                            pk = self._proto_key(pending)
                            self.proto_to_kinds[pk].add(kind)
                            self.annotated_kinds.add(kind)
                            if pending.startswith("google."):
                                self.kind_to_proto_families[kind].add(_family(pending.rsplit(".", 1)[0]))
                    pending = None
        self.kcc_groups = defaultdict(list)
        for kind, c in self.crd.items():
            self.kcc_groups[c["group"].replace(".cnrm.cloud.google.com", "")].append(kind)

    @staticmethod
    def _proto_key(full_name):
        return ".".join(seg for seg in full_name.split(".") if not VERSION_SEGMENT_RE.match(seg))

    # --- links -----------------------------------------------------------------
    def kcc_link(self, rel, line=None):
        return KCC_GITHUB % (self.kcc_ref, rel) + ("#L%d" % line if line else "")

    def proto_line(self, fname, kind, name):
        key = (fname, kind, name)
        if key not in self._line_cache:
            path = os.path.join(self.proto_root, fname)
            ln = None
            if os.path.exists(path):
                rx = re.compile({"message": r"^\s*message\s+%s\s*\{", "service": r"^\s*service\s+%s\s*\{",
                                 "rpc": r"^\s*rpc\s+%s\s*\("}[kind] % re.escape(name))
                ln = next((i for i, l in enumerate(_read_text(path).splitlines(), 1) if rx.search(l)), None)
            self._line_cache[key] = ln
        return self._line_cache[key]

    def gapi_link(self, fname, kind=None, name=None):
        ln = self.proto_line(fname, kind, name) if kind else None
        return GOOGLEAPIS_GITHUB % (self.googleapis_sha, fname) + ("#L%d" % ln if ln else "")

    def first_pin(self, msg):
        """Earliest KCC googleapis pin (global first) that has msg -> (sha, users, link)."""
        for sha, users, names in self.pins:
            if msg["full"] in names:
                fname = names[msg["full"]]
                text = self.blobs.get(sha, fname) if self.blobs else None
                ln = None
                if text:
                    rx = re.compile(r"^\s*message\s+%s\s*\{" % re.escape(msg["name"]))
                    ln = next((i for i, l in enumerate(text.splitlines(), 1) if rx.search(l)), None)
                return sha, users, GOOGLEAPIS_GITHUB % (sha, fname) + ("#L%d" % ln if ln else "")
        return None, None, None

    # --- controllerbuilder rule ports ----------------------------------------
    def pkg_methods(self, pkg):
        for s in self.svcs_by_pkg.get(pkg, []):
            for m in s["methods"]:
                yield s, m

    def nd_rpc_flags(self, pkg, name, patterns, collection):
        """Port of the flag computation in nonDeclarativeRPCReason."""
        cap = collection[:1].upper() + collection[1:] if collection else ""
        f = {"C": False, "U": False, "D": False, "G": False, "Cancel": False}
        bulk = []
        for _, m in self.pkg_methods(pkg):
            mn = m["name"]
            any_match = False
            for verb, path in m["http"]:
                if any(_matches_resource_pattern(path, p) for p in patterns):
                    any_match = True
                    if verb == "POST" and ":" not in path and mn.startswith("Create"):
                        f["C"] = True
                    elif verb in ("PATCH", "PUT") and mn.startswith("Update"):
                        f["U"] = True
                    elif verb == "DELETE" and mn.startswith("Delete"):
                        f["D"] = True
                    elif verb == "GET" and mn.startswith("Get"):
                        f["G"] = True
            if mn == "Create" + name:
                f["C"] = True
            elif mn == "Update" + name:
                f["U"] = True
            elif mn == "Delete" + name:
                f["D"] = True
            elif mn == "Get" + name:
                f["G"] = True
            elif mn == "Cancel" + name:
                f["Cancel"] = True
            for pre in self.bulk_prefixes:
                if mn == pre + name or (cap and mn == pre + cap) or (any_match and mn.startswith(pre)):
                    bulk.append(mn)
        return f, sorted(set(bulk))

    def nd_pattern_reason(self, patterns):
        """Port of nonDeclarativePatternReason: (rule_kind, segment, category, line, pattern) or None."""
        for p in patterns:
            lits = _pattern_literals(p)
            if not lits:
                continue
            for seg in lits:
                if seg in self.ephemeral:
                    return "ephemeral", seg, self.ephemeral[seg][0], self.ephemeral[seg][1], p
            if lits[-1] in self.leaf:
                return "data-plane", lits[-1], self.leaf[lits[-1]][0], self.leaf[lits[-1]][1], p
        return None

    def method_manages(self, m, msg):
        """Port of methodManagesResource in deprecated.go."""
        name = msg["name"]
        if m["name"] in ("Create" + name, "Get" + name, "Update" + name, "Delete" + name):
            return True
        if msg["full"] in (m["input"], m["output"]):
            return True
        inp = self.msgs.get(m["input"])
        return bool(inp) and any(f[1] == PB_TYPE_MESSAGE and f[2] == msg["full"] for f in inp["fields"])

    @staticmethod
    def svc_deprecated(s):
        return s["deprecated"] or (len(s["methods"]) > 0 and all(m["deprecated"] for m in s["methods"]))

    def deprecated_reason(self, msg):
        """Port of deprecatedResourceReason -> (text, link) or None."""
        pkg = msg["pkg"]
        if pkg in self.known_deprecated:
            txt, ln = self.known_deprecated[pkg]
            return txt, self.kcc_link(DEP_REL, ln)
        if msg["deprecated"]:
            return ("message %s is marked deprecated in proto" % msg["full"][1:],
                    self.gapi_link(msg["file"], "message", msg["name"]))
        services = [s for s in self.svcs_by_pkg.get(pkg, []) if any(self.method_manages(m, msg) for m in s["methods"])]
        if not services:
            services = list(self.svcs_by_file.get(msg["file"], []))
        if services and all(self.svc_deprecated(s) for s in services):
            s = services[0]
            return "service %s is marked deprecated in proto" % s["full"][1:], self.gapi_link(s["file"], "service", s["name"])
        matched = [(s, m) for s in self.svcs_by_pkg.get(pkg, []) for m in s["methods"] if self.method_manages(m, msg)]
        if matched and all(s["deprecated"] or m["deprecated"] for s, m in matched):
            s, m = matched[0]
            return ("all %d RPCs managing %s in %s are marked deprecated in proto" % (len(matched), msg["name"], pkg),
                    self.gapi_link(s["file"], "rpc", m["name"]))
        return None

    def server_generated(self, pkg, names):
        """Port of isServerGeneratedCreateInput on Create<R>/Insert<R>; None when there is no such RPC."""
        found = None
        for _, m in self.pkg_methods(pkg):
            if m["name"] in names and m["input"] in self.msgs:
                fields = self.msgs[m["input"]]["fields"]
                res = any(f[0] == "parent" for f in fields) and not any(
                    f[0] != "request_id" and f[0].endswith("_id") and f[1] == PB_TYPE_STRING for f in fields)
                found = res if found is None else (found or res)
        return found

    @staticmethod
    def _is_foreign_attachment_action(mn, http_list):
        """Returns True when Set<Name>/Remove<Name> is a sub-action suffix targeting a holder resource path."""
        low = mn.lower()
        return bool(http_list) and all(p.lower().endswith(("/" + low, ":" + low)) for _, p in http_list)

    def ops_for(self, pkg, name, patterns, collection, plural, synth_services, rpc_nouns=None, rpc_svcs=None, rtype=""):
        """Rubric op detection over non-deprecated RPCs in pkg."""
        cap = collection[:1].upper() + collection[1:] if collection else ""
        def _plurals_for(n):
            ps = {n + "s", n + "es"}
            if n.endswith("Series"):
                ps.add(n)
            if n.endswith("y"):
                ps.add(n[:-1] + "ies")
            return ps
        plurals = {cap} | _plurals_for(name)
        if plural:
            plurals.add(plural[:1].upper() + plural[1:])
        plurals.discard("")
        ops = {k: [] for k in ("C", "Calias", "Ccustom", "R", "Ralias", "U", "Ualias", "Ucustom",
                               "D", "Dtag", "Dalias", "L")}
        deprecated = []

        def _targets_for_svc(s):
            if rpc_nouns:
                targets = list(rpc_nouns) if (not rpc_svcs or s["name"] in rpc_svcs) else []
                tp = {cap} if cap else set()
                for tn in targets:
                    tp |= _plurals_for(tn)
                return targets, tp
            return [name], set(plurals)

        for s, m in self.pkg_methods(pkg):
            mn = m["name"]
            hit = []
            if synth_services is not None and s["name"] in synth_services:
                hit += {"Insert": ["C"], "Create": ["C"], "Get": ["R"], "Patch": ["U"], "Update": ["U"],
                        "Delete": ["D"], "Cancel": ["Dalias"], "List": ["L"], "AggregatedList": ["L"]}.get(mn, [])
            for verb, path in m["http"]:
                if patterns and any(_matches_resource_pattern(path, rp) for rp in patterns):
                    if verb == "POST" and ":" not in path and mn.startswith("Create"):
                        hit.append("C")
                    elif verb in ("PATCH", "PUT") and mn.startswith("Update"):
                        hit.append("U")
                    elif verb == "DELETE" and mn.startswith("Delete"):
                        hit.append("D")
                    elif verb == "GET" and mn.startswith("Get"):
                        hit.append("R")
                    elif verb == "GET" and mn.startswith("List"):
                        hit.append("L")
            targets, target_plurals = _targets_for_svc(s)
            for tn in targets:
                if mn in ("Create" + tn, "Insert" + tn, "Submit" + tn):
                    hit.append("C")
                if mn in ("BatchCreate" + tn, "BatchCreate" + cap, "Upload" + tn, "Upsert" + tn) or (
                        mn == "Set" + tn and not self._is_foreign_attachment_action(mn, m["http"])):
                    hit.append("Calias")
                if mn == "Get" + tn:
                    hit.append("R")
                if mn in ("BatchGet" + cap, "BatchGet" + tn, "Describe" + tn, "Read" + tn):
                    hit.append("Ralias")
                if mn in ("Update" + tn, "Patch" + tn):
                    hit.append("U")
                if mn in ("BatchUpdate" + cap, "BatchUpdate" + tn, "Upsert" + tn) or (
                        mn == "Set" + tn and not self._is_foreign_attachment_action(mn, m["http"])):
                    hit.append("Ualias")
                if mn == "Delete" + tn:
                    hit.append("D")
                if mn in ("Destroy" + tn, "Disable" + tn, "Deactivate" + tn) or (
                        mn == "Remove" + tn and not self._is_foreign_attachment_action(mn, m["http"])):
                    hit.append("Dtag")
                if mn in ("Cancel" + tn, "Abort" + tn, "Finish" + tn, "Terminate" + tn):
                    hit.append("Dalias")
            if mn in {"List" + p for p in target_plurals} or mn in {"AggregatedList" + p for p in target_plurals}:
                hit.append("L")
            if not hit:
                continue
            if s["deprecated"] or m["deprecated"]:
                deprecated.append(mn)
                continue
            for h in set(hit):
                ops[h].append(mn)

        # Second wave: extend verb search only when wave 1 found no create/create-alias nor update/update-alias.
        if not (ops["C"] or ops["Calias"] or ops["U"] or ops["Ualias"]):
            special_creates = set(SECOND_WAVE_CREATE_RPCS.get(rtype, ()))
            for s, m in self.pkg_methods(pkg):
                mn = m["name"]
                hit = []
                targets, _ = _targets_for_svc(s)
                if mn in special_creates:
                    hit.append("Ccustom")
                for tn in targets:
                    if any(mn == p + tn for p in SECOND_WAVE_CREATE_PREFIXES):
                        hit.append("Ccustom")
                    if any(mn == p + tn for p in SECOND_WAVE_UPDATE_PREFIXES):
                        hit.append("Ucustom")
                    if any(mn == p + tn for p in SECOND_WAVE_DELETE_PREFIXES):
                        hit.append("Dtag")
                if not hit:
                    continue
                if s["deprecated"] or m["deprecated"]:
                    deprecated.append(mn)
                    continue
                for h in set(hit):
                    ops[h].append(mn)

        return {k: sorted(set(v)) for k, v in ops.items()}, sorted(set(deprecated))

    @staticmethod
    def layer(patterns):
        best = None
        for p in patterns:
            lits = [s for s in p.split("/") if s and not s.startswith("{")]
            depth = len([s for s in lits[:-1] if s not in LAYER_SKIP_PARENTS])
            best = depth if best is None else min(best, depth)
        if best is None:
            return ""
        return ["Easy (Leaf)", "Next Layer (1 Parent)", "Next Next Layer (2 Parents)"][best] if best < 3 else "Deeply Nested"

    def kind_controller(self, kind):
        st = self.static.get(kind)
        if kind in self.registered or (st is not None and "Direct" in st[1]):
            return "direct"
        if st is not None:
            return st[0].lower()  # terraform / dcl
        c = self.crd.get(kind, {})
        return "tf" if c.get("tf") else ("dcl" if c.get("dcl") else "none")

    def kind_label(self, kind):
        """A kind as shown in kcc_kinds, with the versions it serves and its controller: SQLUser(v1beta1,terraform)."""
        return "%s(%s,%s)" % (kind, "/".join(sorted(self.crd[kind]["versions"])), self.kind_controller(kind))

    def kcc_support(self, kinds):
        """Returns (kcc_status, kcc_stability, the kinds they describe) for the KCC kinds of one resource.

        A kind is stable when it serves a version that isn't alpha (v1beta1). When a resource has stable kinds,
        only they count: a stable TF kind next to an alpha direct kind is stable brownfield, not direct.
        """
        stable = sorted(k for k in kinds if any("alpha" not in v for v in self.crd[k]["versions"]))
        described = stable or sorted(kinds)
        controllers = {self.kind_controller(k) for k in described}
        if "direct" in controllers:
            status = STATUS_DIRECT
        elif controllers - {"terraform", "dcl", "tf", "none"}:
            status = STATUS_OTHER  # a controller of its own, like the IAM policy kinds
        elif controllers - {"none"}:
            status = STATUS_BROWNFIELD
        else:
            status = STATUS_TYPES_ONLY
        return status, STABILITY_STABLE if stable else STABILITY_ALPHA, described

    def heuristic_kinds(self, service, name, pkg):
        variants = {service, service + "s"}
        if _family(pkg).startswith("google.cloud.dialogflow.cx"):
            variants = {"dialogflowcx"}
        if service.endswith("s"):
            variants.add(service[:-1])
        for canon, aliases in MATCH_SERVICE_ALIASES.items():
            if service in [canon] + aliases:
                variants.update([canon] + aliases)
        names = {_norm(name), _norm(_canonical_for_matching(name))}
        prefixes = [_norm(v) for v in variants] + ["gcp", "google", "cloud", "bigquery", "api", "vertexai"]
        predicted = _norm(self._predicted_kind(service, pkg, _canonical_for_matching(name)))
        out = set()
        for g in (v for v in variants if v in self.kcc_groups):
            for kind in self.kcc_groups[g]:
                if kind in KCC_ONLY_KINDS:
                    continue
                kn = _norm(kind)
                if kn in names or kn == predicted or any(kn.startswith(p) and kn[len(p):] in names for p in prefixes):
                    out.add(kind)
        return out

    # --- universe ----------------------------------------------------------------
    def universe(self):
        by_type = defaultdict(list)  # (type, package family): Dialogflow CX and ES share type strings
        for m in self.msgs.values():
            r = m["resource"]
            if r and r["patterns"] and "/" in r["type"]:
                by_type[(r["type"], _family(m["pkg"]))].append(m)
        families = defaultdict(set)
        for (t, fam) in by_type:
            families[t].add(fam)
        resources = []
        for (rtype, fam), msgs in sorted(by_type.items()):
            ga = sorted((m for m in msgs if not _is_non_ga(m["pkg"])), key=lambda m: (-_major_version(m["pkg"]), m["pkg"]))
            msg = ga[0] if ga else sorted(msgs, key=lambda m: (-_major_version(m["pkg"]), m["pkg"]))[0]
            resources.append({"type": rtype, "id": rtype if len(families[rtype]) == 1 else "%s [%s]" % (rtype, fam),
                              "msg": msg, "is_ga": bool(ga), "patterns": list(dict.fromkeys(msg["resource"]["patterns"])),
                              "plural": msg["resource"]["plural"], "synthesized": None,
                              "other_pkgs": sorted({m["pkg"] for m in msgs if m is not msg})})
        # APIs without google.api.resource annotations (Compute, SQL Admin, BigQuery v2, ServiceManagement, Monitoring, Dataflow, ...).
        annotated = {m["full"] for ms in by_type.values() for m in ms}
        annotated_tf = set(by_type.keys())
        family_hosts = {}
        for pkg, svcs in self.svcs_by_pkg.items():
            for s in svcs:
                if s["default_host"]:
                    family_hosts.setdefault(_family(pkg), s["default_host"])

        def _resolve_host(svc_host, pkg):
            if svc_host:
                return svc_host
            if _family(pkg) in family_hosts:
                return family_hosts[_family(pkg)]
            parts = [seg for seg in _family(pkg).split(".")
                     if seg not in ("google", "cloud", "api", "devtools", "partner")]
            return (parts[-1] + ".googleapis.com") if parts else "unknown"

        def _unwrap_get_msg(out_full):
            out = self.msgs.get(out_full)
            if out and out["name"].endswith("GetResponse"):
                for f in out["fields"]:
                    if f[0] == "resource" and f[1] == PB_TYPE_MESSAGE and f[2] in self.msgs:
                        return self.msgs[f[2]]
            return out

        def _unwrap_list_msg(out_full):
            lm = self.msgs.get(out_full)
            if not lm:
                return None
            for f in lm["fields"]:
                if f[1] == PB_TYPE_MESSAGE and f[0] != "unreachable":
                    target = self.msgs.get(f[2])
                    if target and target["name"] not in ("Status", "Operation"):
                        return target
            return None

        CRUD_RPC_RE = re.compile(r"^(Create|Insert|Submit|Get|Update|Patch|Delete|List|AggregatedList)([A-Z]\w*)$")
        SKIP_SYNTH_NAMES = frozenset(["Operation", "HttpBody", "Location", "Empty"])

        def _is_entity_msg(m):
            return (bool(m) and m["full"] not in annotated
                    and not m["full"].startswith(".google.protobuf.")
                    and not m["name"].endswith(("Response", "View", "Result"))
                    and m["name"] not in SKIP_SYNTH_NAMES)

        synth_by_tf = defaultdict(list)  # (rtype, fam) -> candidates
        for pkg, svcs in sorted(self.svcs_by_pkg.items()):
            if pkg in SYNTH_SKIP_EXACT_PACKAGES or pkg.startswith(SYNTH_SKIP_PACKAGE_PREFIXES):
                continue
            fam = _family(pkg)
            is_ga = not _is_non_ga(pkg)
            # Loop A: bare-verb services: service Addresses { rpc Get / Insert / Patch / List / ... }
            bare_hits = {}
            for s in svcs:
                names = {m["name"]: m for m in s["methods"]}
                if "Get" not in names:
                    continue
                out_m = _unwrap_get_msg(names["Get"]["output"])
                if not _is_entity_msg(out_m):
                    continue
                host = _resolve_host(s["default_host"], pkg)
                rtype = "%s/%s" % (host, out_m["name"])
                if (rtype, fam) in annotated_tf:
                    continue
                e = bare_hits.setdefault(rtype, {"rtype": rtype, "fam": fam, "pkg": pkg, "svc_pkg": pkg,
                                                 "is_ga": is_ga, "msg": out_m, "patterns": [],
                                                 "services": set(), "rpc_nouns": set(), "rpc_svcs": set()})
                e["services"].add(s["name"])
                for _, path in names["Get"]["http"]:
                    p = _http_to_pattern(path)
                    if p and p not in e["patterns"]:
                        e["patterns"].append(p)
            for e in bare_hits.values():
                synth_by_tf[(e["rtype"], fam)].append(e)

            # Loop B: <Verb><Noun> pairs (Get or List as Read + write/delete verb or Get+List together).
            by_noun = defaultdict(list)
            for s in svcs:
                for m in s["methods"]:
                    mm = CRUD_RPC_RE.match(m["name"])
                    if not mm:
                        continue
                    verb, noun = mm.group(1), mm.group(2)
                    if verb in ("List", "AggregatedList"):
                        noun = singularize_name(noun)
                    by_noun[noun].append((s, m, verb))
            verb_hits = {}
            for noun, hits in sorted(by_noun.items()):
                if any(k[1] == fam and k[0].endswith("/" + noun) for k in annotated_tf):
                    continue
                verbs = {v for _, _, v in hits}
                has_read = bool(verbs & {"Get", "List", "AggregatedList"})
                has_write = bool(verbs & {"Create", "Insert", "Submit", "Update", "Patch", "Delete"})
                has_get_and_list = "Get" in verbs and bool(verbs & {"List", "AggregatedList"})
                if not (has_read and (has_write or has_get_and_list)):
                    continue
                out_m = None
                for _, m, v in hits:
                    if v == "Get":
                        cand = _unwrap_get_msg(m["output"])
                        if _is_entity_msg(cand):
                            out_m = cand
                            break
                if not out_m:
                    for _, m, v in hits:
                        if v in ("List", "AggregatedList"):
                            cand = _unwrap_list_msg(m["output"])
                            if _is_entity_msg(cand):
                                out_m = cand
                                break
                if not out_m:
                    continue
                host = _resolve_host(hits[0][0]["default_host"], pkg)
                rtype = "%s/%s" % (host, out_m["name"])
                if (rtype, fam) in annotated_tf:
                    continue
                e = verb_hits.setdefault(rtype, {"rtype": rtype, "fam": fam, "pkg": pkg, "svc_pkg": pkg,
                                                 "is_ga": is_ga, "msg": out_m, "patterns": [],
                                                 "services": set(), "rpc_nouns": set(), "rpc_svcs": set()})
                e["rpc_nouns"].add(noun)
                for s, m, v in hits:
                    e["rpc_svcs"].add(s["name"])
                    if v in ("Get", "List", "AggregatedList"):
                        for _, path in m["http"]:
                            p = _http_to_pattern(path)
                            if p and p not in e["patterns"]:
                                e["patterns"].append(p)
            for e in verb_hits.values():
                if e["rtype"] not in bare_hits:
                    synth_by_tf[(e["rtype"], fam)].append(e)

        synth_families = defaultdict(set)
        for (rtype, fam) in synth_by_tf:
            if rtype not in families:
                synth_families[rtype].add(fam)
        for (rtype, fam), entries in sorted(synth_by_tf.items()):
            if rtype in families or rtype in SYNTH_SKIP_TYPES:
                continue
            ga_e = sorted((e for e in entries if e["is_ga"]),
                          key=lambda e: (-_major_version(e["pkg"]), e["pkg"]))
            chosen = ga_e[0] if ga_e else sorted(entries,
                                                 key=lambda e: (-_major_version(e["pkg"]), e["pkg"]))[0]
            other_pkgs = sorted({e["pkg"] for e in entries if e["pkg"] != chosen["pkg"]})
            rid = rtype if len(synth_families[rtype]) == 1 else "%s [%s]" % (rtype, fam)
            resources.append({"type": rtype, "id": rid, "msg": chosen["msg"], "is_ga": bool(ga_e),
                              "patterns": chosen["patterns"], "plural": "",
                              "synthesized": chosen["services"] or set(), "other_pkgs": other_pkgs,
                              "svc_pkg": chosen["svc_pkg"] if chosen["svc_pkg"] != chosen["msg"]["pkg"] else "",
                              "rpc_nouns": sorted(chosen["rpc_nouns"]),
                              "rpc_svcs": sorted(chosen["rpc_svcs"])})
        return resources

    # --- classification -----------------------------------------------------------
    @staticmethod
    def _norm_resource_pattern(pattern):
        """Normalizes a resource pattern to comparable literal/wildcard segments."""
        segs = [s.strip() for s in pattern.strip().split("/") if s.strip()]
        if segs and VERSION_SEGMENT_RE.match(segs[0]):
            segs = segs[1:]
        return tuple("*" if s.startswith("{") or s == "*" else s for s in segs)

    _PLATFORM_ROOT_PATTERNS = frozenset([
        ("projects", "*"),
        ("organizations", "*"),
        ("folders", "*"),
        ("billingAccounts", "*"),
        ("projects", "*", "locations", "*"),
        ("projects", "*", "regions", "*"),
        ("projects", "*", "zones", "*"),
        ("organizations", "*", "locations", "*"),
        ("folders", "*", "locations", "*"),
        ("billingAccounts", "*", "locations", "*"),
    ])

    # Pre-existing or auto-provisioned container parents dropped on their own (e.g. read-only) whose valid
    # children remain In-Scope:
    # - Collection: Engine/Assistant use built-in default_collection; DataConnector creates/deletes it via
    #   SetUpDataConnector/DeleteCollection.
    # - SiteSearchEngine: auto-provisioned singleton sub-path per DataStore; TargetSite parents under DataStore.
    _PARENT_DROPPED_EXEMPT_PARENTS = frozenset([
        "discoveryengine.googleapis.com/Collection",
        "discoveryengine.googleapis.com/SiteSearchEngine",
    ])

    # Resources matched by versions/backups/snapshots leaf patterns that neither hold inline plain-text/binary
    # payloads nor grow to high-cardinality dataset scale, so they stay In-Scope with a clarifying flag.
    _DATA_PLANE_PATTERN_EXEMPTIONS = frozenset([
        "apihub.googleapis.com/Version",
        "alloydb.googleapis.com/Backup",
        "bigtableadmin.googleapis.com/Backup",
        "file.googleapis.com/Backup",
        "gkebackup.googleapis.com/Backup",
        "memorystore.googleapis.com/Backup",
        "metastore.googleapis.com/Backup",
        "netapp.googleapis.com/Backup",
        "redis.googleapis.com/Backup",
        "secretmanager.googleapis.com/Backup",
        "spanner.googleapis.com/Backup",
        "sqladmin.googleapis.com/Backup",
        "bigtableadmin.googleapis.com/Snapshot",
        "compute.googleapis.com/Snapshot",
        "file.googleapis.com/Snapshot",
        "netapp.googleapis.com/Snapshot",
        "pubsub.googleapis.com/Snapshot",
    ])

    # General suffix rule for data-plane artifacts and records, paired with an exemption list for any
    # declarative config resources sharing those suffixes.
    _DATA_PLANE_NAME_SUFFIXES = ("Object", "File", "Report", "Record")
    _DATA_PLANE_SUFFIX_EXEMPTIONS = {}

    def _decision_for_drop(self, rec, is_unreleased):
        """Classifies a drop-rule hit into Dropped (unreleased), Legacy Exception (stable), or Needs Review (alpha)."""
        if is_unreleased:
            return DECISION_DROPPED
        if rec["kcc_stability"] == STABILITY_STABLE:
            return DECISION_LEGACY_EXCEPTION
        return DECISION_NEEDS_REVIEW

    def _apply_parent_dropped(self, records, patterns_by_idx, is_unreleased_by_idx):
        """Drops resources whose every resource pattern has a non-exempt ancestor hitting a drop rule (fixed-point)."""
        pat_index = defaultdict(list)
        for i, rec in enumerate(records):
            for pat in patterns_by_idx[i]:
                np = self._norm_resource_pattern(pat)
                if len(np) >= 2:
                    pat_index[(rec["api_group"], rec["service"], np)].append(rec)

        while True:
            changed = []
            for i, rec in enumerate(records):
                if rec["drop_reason"]:
                    continue
                norm_pats = [self._norm_resource_pattern(p) for p in patterns_by_idx[i] if p.strip()]
                if not norm_pats:
                    continue
                pat_hits = []
                for np in norm_pats:
                    hit = None
                    for k in range(len(np) - 1, 1, -1):
                        anc = np[:k]
                        if anc in self._PLATFORM_ROOT_PATTERNS:
                            continue
                        cands = pat_index.get((rec["api_group"], rec["service"], anc), [])
                        if cands and all(bool(c["drop_reason"]) for c in cands):
                            if all(c["resource_type"] in self._PARENT_DROPPED_EXEMPT_PARENTS for c in cands):
                                continue
                            hit = cands[0]
                            break
                    pat_hits.append(hit)
                if all(h is not None for h in pat_hits):
                    changed.append((rec, is_unreleased_by_idx[i], pat_hits[0]))
            if not changed:
                break
            for rec, is_unreleased, parent_rec in changed:
                rec["flags"] = "; ".join(f for f in rec["flags"].split("; ")
                                          if f and not f.startswith(("pattern-exempt:", "suffix-exempt:")))
                rec["decision"] = self._decision_for_drop(rec, is_unreleased)
                rec["drop_reason"] = "parent-dropped"
                rec["drop_detail"] = "parent resource %s is dropped (%s)" % (
                    parent_rec["id"], parent_rec["drop_reason"])
                rec["drop_link"] = parent_rec["drop_link"] or parent_rec["proto_link"]
                rec["all_drop_reasons"] = "parent-dropped"

    def classify(self):
        records = []
        patterns_by_idx = []
        is_unreleased_by_idx = []
        self.matched_kinds = set()
        global_pin = self.pins[0][0] if self.pins else None
        for R in self.universe():
            rec, is_unreleased = self._classify_one(R, global_pin)
            records.append(rec)
            patterns_by_idx.append(list(R["patterns"]))
            is_unreleased_by_idx.append(is_unreleased)
        self._apply_parent_dropped(records, patterns_by_idx, is_unreleased_by_idx)
        # Every KCC kind is on the list: the ones no googleapis resource maps to get a row of their own. They are
        # sub-objects of another resource, kinds of APIs that publish no protos, kinds that only exist in KCC
        # (KCC_ONLY_KINDS), and resources that the protos don't declare as one.
        for kind, c in sorted(self.crd.items()):
            if kind in self.matched_kinds:
                continue
            status, stability, _ = self.kcc_support([kind])
            flags = (["brownfield"] if status == STATUS_BROWNFIELD else []) + ["not-in-googleapis"]
            rec = {col: "" for col in MANAGEABILITY_COLUMNS}
            rec.update(id="(no googleapis resource) " + kind, service=c["group"].split(".")[0], predicted_kind=kind,
                       kind=kind, kcc_kinds=self.kind_label(kind), kcc_status=status, kcc_stability=stability,
                       decision=DECISION_NO_GOOGLEAPIS, kcc_link=self.kcc_link(c["file"]), api_group=API_GROUP_CLOUD,
                       ga=None, flags="; ".join(flags))
            records.append(rec)
        return records

    def _first_pattern_match(self, patterns, resource_type):
        for rx, why, rel, ln in patterns:
            if rx.match(resource_type):
                return why, self.kcc_link(rel, ln)
        return None

    def _resolve_kcc_kinds(self, R, service, pkg, name, prefix, prefix_status, predicted):
        """Matches KCC CRDs for one resource and returns (rec_updates, is_unreleased, flags)."""
        msg = R["msg"]
        flags = []
        kinds = set(self.proto_to_kinds.get(self._proto_key(msg["full"][1:]), set()))
        match = "proto" if kinds else ""
        extra = {k for k in self.heuristic_kinds(service, name, pkg) if k not in self.annotated_kinds}
        extra |= {k for k in MANUAL_KIND_ALIASES.get(R["type"], []) if k in self.crd}
        if not kinds:
            # Allow heuristic fallback to annotated kinds only when their +kcc:proto annotation isn't
            # in a different google.* package family (e.g. Dialogflow ES v2 must not match a CX-backed kind).
            fam = _family(pkg)
            extra |= {
                k for k in self.heuristic_kinds(service, name, pkg)
                if not self.kind_to_proto_families[k] or fam in self.kind_to_proto_families[k]
            }
        if extra - kinds:
            match = (match + "+heuristic") if match else "heuristic"
            kinds |= extra
        if R["type"] in MANUAL_KIND_OVERRIDES:
            kinds = {k for k in MANUAL_KIND_OVERRIDES[R["type"]] if k in self.crd}
            match = "manual"
        self.matched_kinds |= kinds

        updates = {
            "kcc_kinds": ";".join(sorted(self.kind_label(k) for k in kinds)),
            "kcc_match": match,
        }
        if not kinds:
            updates.update(kcc_status=STATUS_NET_NEW, kcc_stability="", kind=predicted, kcc_link="")
            is_unreleased = True
            # The Kind is only a suggestion here: say when it can't be used as it is.
            if prefix_status != "approved":
                flags.append("kind-prefix:" + prefix_status)
            once = self._kind_without_repeat(prefix, name)
            if once:
                flags.append("kind-name:repeats-prefix(%s)" % once)
        else:
            # What KCC has is recorded here along with is_unreleased for decision classification.
            status, stability, described = self.kcc_support(kinds)
            updates.update(
                kcc_status=status,
                kcc_stability=stability,
                kind=described[0],
                kcc_link=self.kcc_link(self.crd[described[0]]["file"]),
            )
            is_unreleased = (status == STATUS_TYPES_ONLY or
                             (stability != STABILITY_STABLE and
                              all(k.lower() in self.blocked_kinds for k in described
                                  if self.kind_controller(k) != "none")))

        updates["in_cp_list"] = "yes" if (
            ("res", ("%s/%s" % (service, singularize_name(name))).lower()) in self.cp_keys
            or ("kind", _norm(updates["kind"])) in self.cp_keys
        ) else ""
        return updates, is_unreleased, flags

    def _collect_static_drops(self, R, msg, pkg, service, kind, predicted, proto_link):
        """Evaluates non-RPC static drop reasons (deprecated, non-GA, empty proto, skip-list, non-GCP env)."""
        drops = []
        # D1 deprecated
        dep = self.deprecated_reason(msg)
        if dep:
            drops.append(("deprecated", dep[0], dep[1]))
        for k in (kind, predicted):
            hit = self.deprecated_kinds.get((service, k.lower()))
            if hit:
                drops.append(("deprecated", "%s: %s" % (hit[0], hit[1]),
                              self.kcc_link("%s/deprecated_services.json" % GREENFIELD_REL, hit[2])))
                break
        # D2 non-GA only
        if not R["is_ga"]:
            drops.append(("non-ga-only", "only defined in non-GA package %s (generate-types rejects without "
                                         "--allow-non-ga-proto)" % pkg, proto_link))
        # D3 no-public-proto (public proto message contains no fields / empty proto)
        if not msg["fields"]:
            drops.append(("no-public-proto", "public proto message %s has no fields (empty proto)" % msg["full"][1:],
                          proto_link))
        # D4 skip list and example APIs (legacy manageability mode only; skipped under --gcp-only) / non-GCP envs
        if not self.gcp_only:
            skip_hit = self._first_pattern_match(self.skips, R["type"])
            if skip_hit:
                drops.append(("skip-list", skip_hit[0], skip_hit[1]))
            if pkg.startswith("google.example."):
                drops.append(("example-api", "googleapis sample API (%s), not a real service" % pkg, proto_link))
        for env_prefix, desc in NON_GCP_ENV_PACKAGES:
            if pkg.startswith(env_prefix):
                drops.append(("non-gcp-env", desc % pkg, proto_link))
                return drops
        if R["type"] in NON_GCP_ENV_RESOURCE_TYPES:
            drops.append(("non-gcp-env", NON_GCP_ENV_RESOURCE_TYPES[R["type"]], proto_link))
        return drops

    @staticmethod
    def _root_family(pkg):
        shared = {"common", "type", "types", "shared", "resources"}
        return ".".join(seg for seg in pkg.split(".") if not VERSION_SEGMENT_RE.match(seg) and seg not in shared)

    def _sibling_pkgs(self, R, base_pkg):
        """Returns (ga_siblings, nonga_siblings) sharing the same service root or other_pkgs."""
        root = self._root_family(base_pkg)
        cands = set(R["other_pkgs"])
        for sp in self.svcs_by_pkg:
            if sp != base_pkg and root and self._root_family(sp) == root:
                cands.add(sp)
        cands.discard(base_pkg)
        ga = sorted((sp for sp in cands if not _is_non_ga(sp)), key=lambda sp: (-_major_version(sp), sp))
        nonga = sorted((sp for sp in cands if _is_non_ga(sp)), key=lambda sp: (-_major_version(sp), sp))
        return ga, nonga

    def _resolve_ops_and_read(self, R, pkg, name, patterns, collection, proto_link):
        """Resolves CRUDL operations (with sibling fallback), RPC flags, and READ viability."""
        rpc_nouns, rpc_svcs = R.get("rpc_nouns"), R.get("rpc_svcs")
        ops_pkg = pkg
        ops, deprecated_rpcs = self.ops_for(ops_pkg, name, patterns, collection, R["plural"], R["synthesized"],
                                            rpc_nouns, rpc_svcs, R["type"])
        sibling_flag = ""
        dep_ga_hit = None
        nonga_sibling = ""

        def _crud_flags(o):
            return (bool(o["C"] or o["Calias"] or o["Ccustom"]), bool(o["U"] or o["Ualias"] or o["Ucustom"]),
                    bool(o["D"] or o["Dtag"] or o["Dalias"]), bool(o["R"] or o["Ralias"]), bool(o["L"]))

        C, U, D, G, L = _crud_flags(ops)
        if not (C or U or D or G or L):
            if deprecated_rpcs:
                dep_ga_hit = (ops_pkg, deprecated_rpcs)
            ga_sibs, nonga_sibs = self._sibling_pkgs(R, ops_pkg)
            for sp in ga_sibs:
                s_ops, s_dep = self.ops_for(sp, name, patterns, collection, R["plural"], R["synthesized"],
                                            rpc_nouns, rpc_svcs, R["type"])
                sc, su, sd, sg_op, sl = _crud_flags(s_ops)
                if sc or su or sd or sg_op or sl:
                    ops_pkg, ops, deprecated_rpcs = sp, s_ops, s_dep
                    C, U, D, G, L = sc, su, sd, sg_op, sl
                    sibling_flag = "sibling-pkg:" + sp
                    dep_ga_hit = None
                    break
                if s_dep and not dep_ga_hit:
                    dep_ga_hit = (sp, s_dep)
            if not (C or U or D or G or L) and not dep_ga_hit and R["is_ga"]:
                for sp in nonga_sibs:
                    s_ops, _ = self.ops_for(sp, name, patterns, collection, R["plural"], R["synthesized"],
                                            rpc_nouns, rpc_svcs, R["type"])
                    if any(_crud_flags(s_ops)):
                        nonga_sibling = sp
                        break

        flags, drops = [], []
        if sibling_flag:
            flags.append(sibling_flag)
        if dep_ga_hit:
            dep_pkg, dep_list = dep_ga_hit
            drops.append(("deprecated", "all matching GA RPCs (%s) in %s are marked deprecated in proto"
                          % (",".join(dep_list), dep_pkg), proto_link))
        elif nonga_sibling:
            drops.append(("non-ga-only", "RPCs only exist in non-GA sibling package %s" % nonga_sibling, proto_link))
        if deprecated_rpcs:
            flags.append("deprecated-rpc:" + ",".join(deprecated_rpcs))

        # TODO: Clean up flags (e.g., unify delete-via:* under alias:*, drop unused suffix-exempt:* if
        # _DATA_PLANE_SUFFIX_EXEMPTIONS stays empty, and clarify when alias:* vs canonical verbs apply).
        for key, flag in (("Calias", "alias:bulk/upsert"), ("Ualias", "alias:bulk/upsert"),
                          ("Ccustom", "alias:custom-create"), ("Ucustom", "alias:custom-update"),
                          ("Ralias", "alias:read"), ("Dalias", "alias:one-shot")):
            if ops[key]:
                flags.append("%s(%s)" % (flag, ",".join(ops[key])))
        if ops["Dtag"] and not ops["D"]:
            flags.append("delete-via:" + ",".join(ops["Dtag"]))

        sg = self.server_generated(ops_pkg, ops["C"] or ["Create" + name, "Insert" + name])
        read_ok, review = G, ""
        if not G:
            if L:
                read_ok = True
                flags.append("read-via-list")
            else:
                drops.append(("nondeclarative:no-actual-state",
                              "neither Get nor List RPC (no actual state to reconcile)",
                              proto_link))

        op_updates = {
            "ops": " ".join(x for x, b in (("C", C), ("R", G), ("U", U), ("D", D), ("L", L)) if b),
            "rpcs": "; ".join("%s=%s" % (k, ",".join(v)) for k, v in ops.items() if v),
            "server_generated_id": {True: "yes", False: "no", None: "unknown (no Create RPC)"}[sg],
        }
        return ops_pkg, ops, (C, U, D, G, L), read_ok, review, op_updates, flags, drops

    def _evaluate_nondeclarative(self, R, pkg, name, patterns, collection, ops, C, U):
        """Mirrors nondeclarative.go checks for tool parity, ephemeral/data-plane rules, and one-shot jobs."""
        nd = ""
        pr = self.nd_pattern_reason(patterns)
        is_one_shot = False
        has_cancel = any(d.startswith("Cancel") for d in ops["Dalias"])
        flags, drops = [], []
        if R["synthesized"] is None:
            f, bulk = self.nd_rpc_flags(pkg, name, patterns, collection)
            has_cancel = has_cancel or f["Cancel"]
            has_single_cud = (
                f["C"] or f["U"] or f["D"]
                or bool(ops["C"] or ops["Ccustom"] or ops["U"] or ops["Ucustom"] or ops["D"] or ops["Dtag"])
            )
            bulk_only = bool(bulk) and not has_single_cud
            one_shot_tool = f["C"] and not f["U"] and (not f["D"] or f["Cancel"])
            if pr:
                nd = "pattern %r has %s collection %r" % (pr[4], pr[2], pr[1])
            elif not f["C"] and not f["U"] and (f["G"] or f["D"]):
                nd = "1.1 read-only/discovered"
            elif one_shot_tool:
                nd = "1.2 one-shot (delete=%s, cancel=%s)" % (f["D"], f["Cancel"])
            elif bulk_only:
                nd = "3.1 bulk-only RPCs %s" % ",".join(bulk)
            is_one_shot = one_shot_tool or (C and not U and not (ops["D"] or ops["Dtag"]))
            if bulk_only:
                drops.append(("nondeclarative:bulk-rpc",
                              "bulk/purge RPCs %s without single-resource C/U/D (Criterion 3.1)" % ",".join(bulk),
                              self.kcc_link(ND_REL, self.nd_rule_lines.get("3.1"))))
        elif C and not U and (not (ops["D"] or ops["Dtag"]) or bool(ops["Dalias"])):
            is_one_shot = True

        if is_one_shot:
            flags.append("nondeclarative:one-shot")
            if name == "Job" or name.endswith("Job") or has_cancel:
                drops.append(("nondeclarative:ephemeral",
                              "one-shot %s (ephemeral state; Criterion 1.2)" % (
                                  "job" if (name == "Job" or name.endswith("Job")) else "execution with Cancel RPC"),
                              self.kcc_link(ND_REL, self.nd_rule_lines.get("1.2"))))
        if pr:
            if R["type"] in self._DATA_PLANE_PATTERN_EXEMPTIONS:
                flags.append("pattern-exempt:%s (neither holds inline data payload nor high-cardinality dataset entries)" % pr[1])
            else:
                drop_reason = "nondeclarative:" + pr[0]
                criterion = "Criterion 2" if pr[0] == "ephemeral" else "Criterion 3"
                drops.append((drop_reason, "%s collection %r (%s)" % (pr[2], pr[1], criterion),
                              self.kcc_link(ND_REL, pr[3])))
        for lookup, drop_reason, criterion in (
            (self.ephemeral_types, "nondeclarative:ephemeral", "Criterion 2"),
            (self.data_plane_types, "nondeclarative:data-plane", "Criterion 3"),
            (self.cross_resource_types, "nondeclarative:cross-resource-side-effects", "Criterion 3"),
        ):
            hit = lookup.get(R["type"])
            if hit:
                drops.append((drop_reason, "%s (%s)" % (hit[0], criterion), self.kcc_link(ND_REL, hit[1])))
                if not nd:
                    nd = "resource type %r is %s" % (R["type"], hit[0])
        res_name = R["type"].split("/")[-1]
        for suffix in self._DATA_PLANE_NAME_SUFFIXES:
            if res_name.endswith(suffix):
                if R["type"] in self._DATA_PLANE_SUFFIX_EXEMPTIONS:
                    flags.append("suffix-exempt:%s (%s)" % (suffix, self._DATA_PLANE_SUFFIX_EXEMPTIONS[R["type"]]))
                else:
                    drops.append(("nondeclarative:data-plane",
                                  "resource name ends with %r (data-plane artifact/record/request; Criterion 3)" % suffix,
                                  self.kcc_link(ND_REL, self.nd_rule_lines.get("3.1"))))
                    if not nd:
                        nd = "resource name %r ends with %r" % (res_name, suffix)
                break
        return nd, flags, drops

    def _finalize_decision(self, rec, R, is_unreleased, review, drops, flags):
        """Selects decision and primary drop reason (preserved for Legacy Exception / Needs Review subsections)."""
        drops.sort(key=lambda d: DROP_ORDER.index(d[0]) if d[0] in DROP_ORDER else len(DROP_ORDER))
        if drops:
            if is_unreleased and drops[0][0] in ("manual-setup", "blocked-on-v1beta1-feature-gap"):
                rec["decision"] = DECISION_IN_SCOPE_TIER_2
                rec["drop_reason"] = rec["drop_detail"] = rec["drop_link"] = rec["all_drop_reasons"] = ""
                flags.append("%s: %s" % (drops[0][0], drops[0][1].replace("; ", ", ")))
            else:
                flags = [f for f in flags if not f.startswith(("pattern-exempt:", "suffix-exempt:"))]
                rec["decision"] = self._decision_for_drop(rec, is_unreleased)
                rec["drop_reason"], rec["drop_detail"], rec["drop_link"] = drops[0]
                rec["all_drop_reasons"] = "; ".join(sorted({d[0] for d in drops}, key=lambda c: DROP_ORDER.index(c)
                                                           if c in DROP_ORDER else len(DROP_ORDER)))
        else:
            if is_unreleased:
                for rx, flag_name, _rel, _ln in self.non_blocking_test_reqs:
                    if rx.match(R["type"]):
                        flags.append(flag_name)
            rec["drop_reason"] = rec["drop_detail"] = rec["drop_link"] = rec["all_drop_reasons"] = ""
            if review:
                flags = [f for f in flags if not f.startswith(("pattern-exempt:", "suffix-exempt:"))]
                rec["decision"] = DECISION_NEEDS_REVIEW
                flags.append(review)
            elif is_unreleased:
                rec["decision"] = DECISION_IN_SCOPE_TIER_1
            else:
                rec["decision"] = DECISION_IN_SCOPE_RELEASED
        if rec["kcc_status"] == STATUS_BROWNFIELD:
            flags.append("brownfield")
        rec["flags"] = "; ".join(flags)

    def _classify_one(self, R, global_pin):
        msg, pkg, name = R["msg"], R["msg"]["pkg"], R["msg"]["name"]
        ctrl_pkg = R.get("svc_pkg") or pkg
        service = R["type"].split("/")[0].split(".")[0]
        patterns = R["patterns"]
        collection = (_collection_of(patterns[0]) if patterns else "") or R["plural"]
        prefix, prefix_status = self._service_prefix(service, ctrl_pkg)
        predicted = self._predicted_kind(service, ctrl_pkg, name)
        api_group, api_family = api_group_of(ctrl_pkg)
        rec = {"id": R["id"], "resource_type": R["type"], "service": service, "api_group": api_group,
               "api_family": api_family, "api_area": ".".join(ctrl_pkg.split(".")[:2]),
               "proto_message": msg["full"][1:], "proto_link": self.gapi_link(msg["file"], "message", name),
               "ga": R["is_ga"], "unannotated": "yes" if R["synthesized"] is not None else "",
               "other_packages": ";".join(R["other_pkgs"]), "patterns": " | ".join(patterns[:3]),
               "layer": self.layer(patterns), "predicted_kind": predicted}

        kcc_updates, is_unreleased, flags = self._resolve_kcc_kinds(
            R, service, ctrl_pkg, name, prefix, prefix_status, predicted)
        rec.update(kcc_updates)

        ops_pkg, ops, (C, U, D, G, L), _read_ok, review, op_updates, op_flags, op_drops = self._resolve_ops_and_read(
            R, ctrl_pkg, name, patterns, collection, rec["proto_link"])
        rec.update(op_updates)
        flags.extend(op_flags)

        drops = self._collect_static_drops(R, msg, ctrl_pkg, service, rec["kind"], predicted, rec["proto_link"])
        if self.gcp_only and api_group == API_GROUP_OTHER:
            detail = "outside Google Cloud proto package allowlist (%s)" % ctrl_pkg
            if api_family:
                detail = "%s; family: %s" % (detail, api_family)
            drops.append(("non-gcp", detail, rec["proto_link"]))
        drops.extend(op_drops)

        nd, nd_flags, nd_drops = self._evaluate_nondeclarative(R, ops_pkg, name, patterns, collection, ops, C, U)
        rec["nondeclarative_go"] = nd
        flags.extend(nd_flags)
        drops.extend(nd_drops)

        # D9 / D5
        if not (C or U or D or G or L):
            drops.append(("no-crud", "no Create/Get/Update/Delete/List RPCs in %s" % ops_pkg, rec["proto_link"]))
        elif not C and not U:
            drops.append(("read-only", "neither CREATE nor UPDATE (nondeclarative.go Criterion 1.1)",
                          self.kcc_link(ND_REL, self.nd_rule_lines.get("1.1"))))

        # Unreleased-only Tier 2 / drops and legacy policy exclusions
        if is_unreleased:
            for pattern_list, reason in ((self.saas_exclusions, "saas"),
                                         (self.manual_setup, "manual-setup"),
                                         (self.blocked_on_v1beta1_feature_gap, "blocked-on-v1beta1-feature-gap")):
                hit = self._first_pattern_match(pattern_list, R["type"])
                if hit:
                    drops.append((reason, hit[0], hit[1]))
        if not self.gcp_only:
            hit = self._first_pattern_match(self.policy, R["type"])
            if hit:
                drops.append(("policy:" + hit[0], "excluded by policy review: %s" % hit[0], hit[1]))

        # Earliest KCC googleapis pin with this message.
        sha, _users, link = self.first_pin(msg)
        rec["in_local_googleapis"] = sha[:8] if sha else "master only"
        rec["first_googleapis_sha"] = sha or self.googleapis_sha
        rec["first_googleapis_link"] = link or rec["proto_link"]
        if sha != global_pin:
            flags.append("not-in-kcc-pinned-googleapis")

        self._finalize_decision(rec, R, is_unreleased, review, drops, flags)
        return rec, is_unreleased


GCP_UNSUPPORTED_COLUMNS = ["resource_type", "kind", "service", "kcc_status", "decision"]
GCP_UNSUPPORTED_STATUSES = frozenset([STATUS_NET_NEW, STATUS_TYPES_ONLY])


def _sorted_rows(records):
    """Total, deterministic order (api group, decision, KCC status, id) with a fixed column order."""
    rows = sorted(records, key=lambda r: (API_GROUP_ORDER.index(r["api_group"]), DECISION_ORDER.index(r["decision"]),
                                          STATUS_ORDER.index(r["kcc_status"]), r["id"]))
    return [{col: r.get(col, "") for col in MANAGEABILITY_COLUMNS} for r in rows]


def manageability_counts(rows, stable_only=False, api_groups=API_GROUP_ORDER):
    """Rows per API group, decision and KCC status. stable_only counts the rows that a stable KCC kind serves."""
    counts = {}
    for group in api_groups:
        c = Counter((r["decision"], r["kcc_status"]) for r in rows if r["api_group"] == group
                    and (not stable_only or r["kcc_stability"] == STABILITY_STABLE))
        counts[group] = {d: {s: c[(d, s)] for s in STATUS_ORDER if c[(d, s)]}
                         for d in DECISION_ORDER if any(c[(d, s)] for s in STATUS_ORDER)}
    return counts


def _pattern_literal_sets(patterns_str):
    return {tuple(_pattern_literals(p.strip())) for p in patterns_str.split("|") if p.strip()}


def scope_gcp_resources(records):
    """Scopes classified rows to GCP resources from googleapis only, stripping dirty duplicate declarations.

    Excludes Other Google APIs and synthetic KCC-only "No googleapis resource" rows. When multiple googleapis
    packages declare the same resource_type, strips:
      - cross-service no-crud re-declarations when a GA row with ops exists for that resource_type;
      - old renamed non-ga-only beta packages whose URL patterns overlap a GA row for that resource_type.
    Genuinely distinct APIs sharing a service domain (e.g. Dialogflow ES vs CX, BigLake Hive/Iceberg) are kept.
    """
    gcp_raw = [r for r in records if r["api_group"] == API_GROUP_CLOUD and r["decision"] != DECISION_NO_GOOGLEAPIS]
    by_rt = defaultdict(list)
    for r in gcp_raw:
        by_rt[r["resource_type"]].append(r)

    removed = []
    removed_ids = set()
    for rt, group in sorted(by_rt.items()):
        if len(group) <= 1:
            continue
        ga_with_ops = [r for r in group if r["ga"] and r["drop_reason"] != "no-crud"]
        if not ga_with_ops:
            continue
        ga_patterns = set().union(*(_pattern_literal_sets(r["patterns"]) for r in ga_with_ops))
        for r in group:
            dup_kind = None
            if r["drop_reason"] == "no-crud":
                dup_kind = "duplicate:foreign-no-crud"
            elif r["drop_reason"] == "non-ga-only" and (_pattern_literal_sets(r["patterns"]) & ga_patterns):
                dup_kind = "duplicate:superseded-non-ga"
            if dup_kind:
                removed_ids.add(r["id"])
                removed.append({
                    "id": r["id"],
                    "resource_type": rt,
                    "proto_message": r["proto_message"],
                    "drop_reason": r["drop_reason"],
                    "reason": dup_kind,
                })

    kept = []
    remaining_per_rt = Counter(r["resource_type"] for r in gcp_raw if r["id"] not in removed_ids)
    for r in gcp_raw:
        if r["id"] in removed_ids:
            continue
        rec = dict(r)
        # Drop the "[pkg_family]" suffix once dirty duplicates are gone and only one row remains for this resource_type.
        if remaining_per_rt[rec["resource_type"]] == 1:
            rec["id"] = rec["resource_type"]
        kept.append(rec)

    removed.sort(key=lambda d: (d["resource_type"], d["proto_message"]))
    return kept, removed


def _reason_counts(rows):
    return dict(sorted(Counter(r["drop_reason"] for r in rows if r["drop_reason"]).items(),
                       key=lambda kv: (-kv[1], kv[0])))


def gcp_resource_summary(records, removed_duplicates):
    """GCP-resource-only counts (no KCC-kind summary, no Other Google APIs)."""
    in_scope = [r for r in records if r["decision"] in IN_SCOPE_DECISIONS]
    in_scope_released = [r for r in records if r["decision"] == DECISION_IN_SCOPE_RELEASED]
    in_scope_tier_1 = [r for r in records if r["decision"] == DECISION_IN_SCOPE_TIER_1]
    in_scope_tier_2 = [r for r in records if r["decision"] == DECISION_IN_SCOPE_TIER_2]
    legacy_exception = [r for r in records if r["decision"] == DECISION_LEGACY_EXCEPTION]
    needs_review = [r for r in records if r["decision"] == DECISION_NEEDS_REVIEW]
    dropped = [r for r in records if r["decision"] == DECISION_DROPPED]
    supported = [r for r in in_scope if r["kcc_status"] not in GCP_UNSUPPORTED_STATUSES]
    types_only = [r for r in in_scope if r["kcc_status"] == STATUS_TYPES_ONLY]
    net_new = [r for r in in_scope if r["kcc_status"] == STATUS_NET_NEW]
    return {
        "total": len(records),
        "in_scope": len(in_scope),
        "in_scope_released": len(in_scope_released),
        "in_scope_tier_1": len(in_scope_tier_1),
        "in_scope_tier_2": len(in_scope_tier_2),
        "in_scope_legacy_exception": len(legacy_exception),
        "in_scope_legacy_exception_reasons": _reason_counts(legacy_exception),
        "in_scope_needs_review": len(needs_review),
        "in_scope_needs_review_reasons": _reason_counts(needs_review),
        "in_scope_supported": len(supported),
        "in_scope_types_only": len(types_only),
        "in_scope_net_new": len(net_new),
        "in_scope_unsupported": len(types_only) + len(net_new),
        "dropped": len(dropped),
        "drop_reasons": _reason_counts(dropped),
        "removed_duplicates": len(removed_duplicates),
        "removed_duplicate_rows": removed_duplicates,
    }


CANDIDATE_DECISION_ORDER = {DECISION_IN_SCOPE_TIER_1: 0, DECISION_IN_SCOPE_TIER_2: 1}
CANDIDATE_LAYER_ORDER = {"Easy (Leaf)": 0, "Next Layer (1 Parent)": 1, "Next Next Layer (2 Parents)": 2, "Deeply Nested": 3}


def _write_json(path, payload):
    with open(path, "w", newline="\n") as f:
        json.dump(payload, f, indent=1)
        f.write("\n")


def _write_csv(path, fieldnames, rows):
    with open(path, "w", newline="") as f:
        w = csv.DictWriter(f, fieldnames=fieldnames, lineterminator="\n")
        w.writeheader()
        w.writerows(rows)


def write_manageability_outputs(records, out_dir, meta):
    """Writes manageability_list.json/.csv. Both are byte-for-byte reproducible for the same SHA inputs."""
    os.makedirs(out_dir, exist_ok=True)
    rows = _sorted_rows(records)
    doc = {"meta": dict(meta, counts=manageability_counts(rows), stable_counts=manageability_counts(rows, True)),
           "resources": rows}
    json_path = os.path.join(out_dir, "manageability_list.json")
    csv_path = os.path.join(out_dir, "manageability_list.csv")
    _write_json(json_path, doc)
    _write_csv(csv_path, MANAGEABILITY_COLUMNS, rows)
    return json_path, csv_path


def write_gcp_only_outputs(records, removed_duplicates, out_dir, meta):
    """Writes gcp_resources_all.{json,csv} and compact gcp_resources_unsupported.{csv,json}."""
    os.makedirs(out_dir, exist_ok=True)
    rows = _sorted_rows(records)
    summary = gcp_resource_summary(rows, removed_duplicates)
    all_meta = dict(
        meta,
        gcp_resources=summary,
        counts=manageability_counts(rows, api_groups=(API_GROUP_CLOUD,)),
        stable_counts=manageability_counts(rows, True, api_groups=(API_GROUP_CLOUD,)),
    )
    all_json = os.path.join(out_dir, "gcp_resources_all.json")
    all_csv = os.path.join(out_dir, "gcp_resources_all.csv")
    _write_json(all_json, {"meta": all_meta, "resources": rows})
    _write_csv(all_csv, MANAGEABILITY_COLUMNS, rows)

    unsupported_src = [r for r in rows if r["decision"] in (DECISION_IN_SCOPE_TIER_1, DECISION_IN_SCOPE_TIER_2)]
    unsupported_src.sort(key=lambda r: (r["service"], r["resource_type"], r["kind"]))
    unsupported_rows = [{
        "resource_type": r.get("resource_type", ""),
        "kind": r.get("kind", ""),
        "service": r.get("service", ""),
        "kcc_status": STATUS_NET_NEW if r.get("kcc_status") == STATUS_NET_NEW else "in progress",
        "decision": r.get("decision", ""),
    } for r in unsupported_src]

    unsup_csv = os.path.join(out_dir, "gcp_resources_unsupported.csv")
    unsup_json = os.path.join(out_dir, "gcp_resources_unsupported.json")
    _write_csv(unsup_csv, GCP_UNSUPPORTED_COLUMNS, unsupported_rows)

    unsup_meta = {
        "schema_version": meta["schema_version"],
        "googleapis_sha": meta["googleapis_sha"],
        "kcc_ref": meta["kcc_ref"],
        "count": len(unsupported_rows),
        "by_kcc_status": {s: sum(1 for r in unsupported_rows if r["kcc_status"] == s)
                          for s in ("net-new", "in progress")
                          if any(r["kcc_status"] == s for r in unsupported_rows)},
        "by_decision": {d: sum(1 for r in unsupported_rows if r["decision"] == d)
                        for d in (DECISION_IN_SCOPE_TIER_1, DECISION_IN_SCOPE_TIER_2)
                        if any(r["decision"] == d for r in unsupported_rows)},
    }
    _write_json(unsup_json, {"meta": unsup_meta, "resources": unsupported_rows})
    return all_json, all_csv, unsup_csv, unsup_json


GCP_TRACKER_COLUMNS = ["service", "kind", "category", "released date", "change log"]
TRACKER_BASELINE_DECISIONS = frozenset([
    DECISION_IN_SCOPE_TIER_1,
    DECISION_IN_SCOPE_TIER_2,
    DECISION_DROPPED,
])
TRACKER_GENERATED_JSONS = frozenset([
    "gcp_resources_all.json",
    "gcp_resources_unsupported.json",
    "googleapis_resources_all.json",
    "manageability_list.json",
    "resources_list.json",
    "gcp_resources_tracker.json",
])
TRACKER_SCRIPT_PREFIXES = (
    "%s/calculate_coverage.py" % GREENFIELD_REL,
    ND_REL,
    DEP_REL,
    SERVICE_PREFIXES_REL,
)


def _is_tracker_rule_path(path):
    if path in TRACKER_SCRIPT_PREFIXES or path.startswith(SERVICE_PREFIXES_REL + "/"):
        return True
    if path.startswith(GREENFIELD_REL + "/") and path.endswith(".json"):
        return os.path.basename(path) not in TRACKER_GENERATED_JSONS
    return False


def _tracker_category(rec):
    dec = rec.get("decision", "")
    if dec == DECISION_IN_SCOPE_TIER_1:
        return "tier 1"
    if dec == DECISION_IN_SCOPE_TIER_2:
        return "tier 2"
    if dec in (DECISION_DROPPED, DECISION_LEGACY_EXCEPTION, DECISION_NEEDS_REVIEW):
        reason = rec.get("drop_reason", "")
        return "dropped (%s)" % reason if reason else "dropped"
    return dec.lower()


def _tracker_tier2_reason(rec):
    for flag in rec.get("flags", "").split("; "):
        for prefix in ("manual-setup: ", "blocked-on-v1beta1-feature-gap: ", "blocked-on-brownfield: "):
            if flag.startswith(prefix):
                return flag[len(prefix):].strip()
    return ""


def _tracker_change_reason(new_rec, new_cat, commit_subject):
    if new_cat.startswith("dropped"):
        detail = (new_rec.get("drop_detail") or "").strip()
        return detail or commit_subject
    if new_cat == "tier 2":
        detail = _tracker_tier2_reason(new_rec)
        return detail or commit_subject
    return commit_subject or "classification rule update"


def _format_tracker_change(date_str, old_cat, new_cat, reason):
    if reason:
        return "%s: changed from %s to %s because %s" % (date_str, old_cat, new_cat, reason)
    return "%s: changed from %s to %s" % (date_str, old_cat, new_cat)


def _tracker_commit_info(kcc_repo, sha):
    if sha.upper() == "LOCAL":
        return "LOCAL", datetime.now(timezone.utc).strftime("%Y-%m-%d"), "local working tree changes"
    raw = git_output(kcc_repo, "log", "-1", "--format=%H%n%as%n%s", sha)
    lines = raw.splitlines() if raw else []
    if len(lines) < 3:
        sys.exit("KCC commit %s not found in %s" % (sha, kcc_repo))
    return lines[0], lines[1], lines[2]


def _git_script_rule_files(kcc_repo, sha):
    raw = git_output(
        kcc_repo, "ls-tree", "-r", "--name-only", sha, "--",
        GREENFIELD_REL, ND_REL, DEP_REL, SERVICE_PREFIXES_REL,
    )
    return [p for p in raw.splitlines() if _is_tracker_rule_path(p)]


def _commit_supports_gcp_only(kcc_repo, sha):
    content = git_output(kcc_repo, "show", "%s:%s/calculate_coverage.py" % (sha, GREENFIELD_REL))
    return "--gcp-only" in content


def _extract_commit_paths(kcc_repo, sha, paths, dest_dir):
    if not paths:
        return
    proc = subprocess.Popen(["git", "-C", kcc_repo, "archive", sha, "--"] + list(paths), stdout=subprocess.PIPE)
    try:
        with tarfile.open(fileobj=proc.stdout, mode="r|") as tar:
            try:
                tar.extractall(dest_dir, filter="data")
            except TypeError:  # Python < 3.12
                tar.extractall(dest_dir)
    except Exception:
        proc.kill()
        proc.wait()
        raise
    if proc.wait() != 0:
        sys.exit("failed to extract %d path(s) from %s" % (len(paths), sha))


def _merge_rule_delta_file(kcc_repo, script_full, rel_path, target_path):
    """Applies script_full^ -> script_full changes for rel_path onto target_path without clobbering runner rules."""
    parent_raw = git_output(kcc_repo, "show", "%s^:%s" % (script_full, rel_path))
    commit_raw = git_output(kcc_repo, "show", "%s:%s" % (script_full, rel_path))
    if not commit_raw:
        return
    if not os.path.exists(target_path) or not parent_raw:
        os.makedirs(os.path.dirname(target_path), exist_ok=True)
        with open(target_path, "w", encoding="utf-8") as f:
            f.write(commit_raw)
        return

    runner_raw = _read_text(target_path)
    if rel_path.endswith(".json"):
        p_obj = json.loads(parent_raw)
        c_obj = json.loads(commit_raw)
        r_obj = json.loads(runner_raw)
        if isinstance(p_obj, list) and isinstance(c_obj, list) and isinstance(r_obj, list):
            p_keys = {json.dumps(x, sort_keys=True) for x in p_obj}
            r_keys = {json.dumps(x, sort_keys=True) for x in r_obj}
            for item in c_obj:
                k = json.dumps(item, sort_keys=True)
                if k not in p_keys and k not in r_keys:
                    r_obj.append(item)
            with open(target_path, "w", encoding="utf-8") as f:
                json.dump(r_obj, f, indent=2)
                f.write("\n")
            return
        if isinstance(p_obj, dict) and isinstance(c_obj, dict) and isinstance(r_obj, dict):
            for list_key in ("exclusions", "flags", "skips"):
                if isinstance(c_obj.get(list_key), list):
                    p_list = p_obj.get(list_key, [])
                    r_list = r_obj.setdefault(list_key, [])
                    p_keys = {json.dumps(x, sort_keys=True) for x in p_list}
                    r_keys = {json.dumps(x, sort_keys=True) for x in r_list}
                    for item in c_obj[list_key]:
                        k = json.dumps(item, sort_keys=True)
                        if k not in p_keys and k not in r_keys:
                            r_list.append(item)
            with open(target_path, "w", encoding="utf-8") as f:
                json.dump(r_obj, f, indent=2)
                f.write("\n")
            return

    import tempfile
    with tempfile.TemporaryDirectory() as td:
        p_file = os.path.join(td, "parent")
        c_file = os.path.join(td, "commit")
        r_file = os.path.join(td, "runner")
        for fp, content in ((p_file, parent_raw), (c_file, commit_raw), (r_file, runner_raw)):
            with open(fp, "w", encoding="utf-8") as f:
                f.write(content)
        merged = subprocess.run(["git", "merge-file", "--union", "-p", r_file, p_file, c_file],
                                capture_output=True, text=True)
        if merged.returncode >= 0:
            with open(target_path, "w", encoding="utf-8") as f:
                f.write(merged.stdout)


def _ensure_symlink(link_path, target_path):
    if os.path.lexists(link_path):
        return
    os.makedirs(os.path.dirname(link_path), exist_ok=True)
    os.symlink(target_path, link_path)


def _build_tracker_eval_dir(kcc_repo, data_full, script_full, fallback_script_full, temp_dir):
    supports_gcp_only = _commit_supports_gcp_only(kcc_repo, script_full)
    runner_sha = script_full if supports_gcp_only else fallback_script_full
    if not runner_sha:
        sys.exit("historical script commit %s does not support --gcp-only and has no fallback runner" % script_full)
    key = "v2-%s-%s-%s" % (data_full[:12], script_full[:12], runner_sha[:12])
    dest = os.path.join(temp_dir, "tracker-eval", key)
    if os.path.isdir(dest):
        return dest

    data_tree, _ = export_kcc_archive(kcc_repo, data_full, temp_dir)
    if not data_tree:
        sys.exit("KCC data commit %s not found in %s" % (data_full, kcc_repo))

    tmp = dest + ".partial"
    shutil.rmtree(tmp, ignore_errors=True)
    os.makedirs(tmp, exist_ok=True)
    try:
        for rel in (APIS_REL, "config", "pkg", "dev/tasks"):
            src = os.path.join(data_tree, rel)
            if os.path.exists(src):
                _ensure_symlink(os.path.join(tmp, rel), src)

        if supports_gcp_only:
            _extract_commit_paths(kcc_repo, script_full, _git_script_rule_files(kcc_repo, script_full), tmp)
        else:
            # Rule-only commit (e.g. a master commit before --gcp-only landed): start from runner_sha's
            # script+rules and 3-way merge only the rule files modified in script_full.
            _extract_commit_paths(kcc_repo, runner_sha, _git_script_rule_files(kcc_repo, runner_sha), tmp)
            changed = git_output(kcc_repo, "diff-tree", "--no-commit-id", "--name-only", "-r", script_full).splitlines()
            rule_deltas = [p for p in changed if _is_tracker_rule_path(p) and not p.endswith("/calculate_coverage.py")]
            for rel_path in rule_deltas:
                _merge_rule_delta_file(kcc_repo, script_full, rel_path, os.path.join(tmp, rel_path))

        os.makedirs(os.path.dirname(dest), exist_ok=True)
        os.rename(tmp, dest)
    except Exception:
        shutil.rmtree(tmp, ignore_errors=True)
        raise
    return dest


def _evaluate_gcp_at_state(googleapis_repo, full_googleapis_sha, kcc_repo, data_sha, script_sha,
                           temp_dir, files, pins, fallback_script_full=None):
    """Returns ({id: rec}, full_data_sha, full_script_sha) for a (data_sha, script_sha) pair."""
    if data_sha.upper() == "LOCAL":
        data_dir, data_full = kcc_repo, "LOCAL"
    else:
        data_dir, data_full = export_kcc_archive(kcc_repo, data_sha, temp_dir)
        if not data_dir:
            sys.exit("KCC data commit %s not found in %s" % (data_sha, kcc_repo))

    if script_sha.upper() == "LOCAL":
        script_dir = os.path.dirname(os.path.abspath(__file__))
        kcc_ref = kcc_input_commit(kcc_repo)[0] if data_full == "LOCAL" else data_full
        classifier = ManageabilityClassifier(
            files, full_googleapis_sha,
            os.path.join(temp_dir, "googleapis-" + full_googleapis_sha),
            data_dir, kcc_ref or "master", script_dir, pins,
            GitBlobReader(googleapis_repo), gcp_only=True, use_local_rules=True,
        )
        gcp_records, _ = scope_gcp_resources(classifier.classify())
        return {r["id"]: r for r in gcp_records}, data_full, "LOCAL"

    script_full = resolve_commit(kcc_repo, script_sha)
    if not script_full:
        sys.exit("KCC script commit %s not found in %s" % (script_sha, kcc_repo))
    runner_tag = script_full[:12] if _commit_supports_gcp_only(kcc_repo, script_full) else (fallback_script_full or "")[:12]
    if data_full != "LOCAL":
        cache_dir = os.path.join(temp_dir, "tracker-cache")
        os.makedirs(cache_dir, exist_ok=True)
        cache_path = os.path.join(cache_dir, "v2-%s-%s-%s-%s.json" % (
            full_googleapis_sha[:12], data_full[:12], script_full[:12], runner_tag))
        if os.path.exists(cache_path):
            with open(cache_path, encoding="utf-8") as f:
                return {r["id"]: r for r in json.load(f)["resources"]}, data_full, script_full

    eval_dir = _build_tracker_eval_dir(kcc_repo, data_full, script_full, fallback_script_full, temp_dir)
    step_out = os.path.join(temp_dir, "tracker-out-%s-%s" % (data_full[:12], script_full[:12]))
    shutil.rmtree(step_out, ignore_errors=True)
    os.makedirs(step_out, exist_ok=True)
    env = dict(os.environ)
    env["TMPDIR"] = os.path.dirname(temp_dir)
    script_path = os.path.join(eval_dir, GREENFIELD_REL, "calculate_coverage.py")
    cmd = [
        sys.executable, script_path, full_googleapis_sha, "LOCAL", "1",
        "--gcp-only", "--googleapis-repo", googleapis_repo, "--output-dir", step_out, "--no-fetch-pins",
    ]
    res = subprocess.run(cmd, cwd=eval_dir, env=env, capture_output=True, text=True)
    if res.returncode != 0:
        sys.exit("failed evaluating (data=%s, script=%s):\n%s\n%s" % (
            data_full[:10], script_full[:10], res.stdout[-1500:], res.stderr[-1500:]))

    all_json_path = os.path.join(step_out, "gcp_resources_all.json")
    with open(all_json_path, encoding="utf-8") as f:
        payload = json.load(f)
    if data_full != "LOCAL":
        shutil.copyfile(all_json_path, cache_path)
    shutil.rmtree(step_out, ignore_errors=True)
    return {r["id"]: r for r in payload["resources"]}, data_full, script_full


def _git_script_commits_in_range(kcc_repo, rev_range):
    raw = git_output(
        kcc_repo, "log", "--reverse", "--format=%H", rev_range, "--",
        "%s/calculate_coverage.py" % GREENFIELD_REL,
        "%s/*.json" % GREENFIELD_REL,
        ND_REL, DEP_REL, SERVICE_PREFIXES_REL,
    )
    out = []
    for sha in raw.splitlines():
        changed = git_output(kcc_repo, "diff-tree", "--no-commit-id", "--name-only", "-r", sha).splitlines()
        if any(_is_tracker_rule_path(p) for p in changed):
            out.append(sha)
    return out


def _discover_historical_script_shas(kcc_repo, baseline_script_full, target_kcc_sha):
    head = resolve_commit(kcc_repo, "HEAD")
    is_anc = subprocess.run(
        ["git", "-C", kcc_repo, "merge-base", "--is-ancestor", baseline_script_full, head],
        capture_output=True,
    ).returncode == 0
    if is_anc:
        shas = _git_script_commits_in_range(kcc_repo, "%s..%s" % (baseline_script_full, head))
    else:
        # Handle rebased baselines (e.g. a557c66637 rebased onto master as f4bf7f3113): include
        # intermediate master rule commits plus commits after the rebased baseline commit.
        mb = git_output(kcc_repo, "merge-base", baseline_script_full, head)
        master_ref = resolve_commit(kcc_repo, "master") or resolve_commit(kcc_repo, "origin/master")
        master_mb = git_output(kcc_repo, "merge-base", master_ref, head) if master_ref else ""
        master_commits = _git_script_commits_in_range(kcc_repo, "%s..%s" % (mb, master_mb)) if mb and master_mb else []
        subj = " ".join(git_output(kcc_repo, "log", "-1", "--format=%s", baseline_script_full).split())
        rebased_base = ""
        if mb:
            for c in git_output(kcc_repo, "log", "--reverse", "--format=%H\t%s", "%s..%s" % (mb, head)).splitlines():
                h, s = c.split("\t", 1)
                if " ".join(s.split()) == subj:
                    rebased_base = h
                    break
        branch_start = rebased_base or mb or head
        branch_commits = _git_script_commits_in_range(kcc_repo, "%s..%s" % (branch_start, head))
        seen = set()
        shas = []
        for s in master_commits + branch_commits:
            if s not in seen:
                seen.add(s)
                shas.append(s)

    if target_kcc_sha.upper() == "LOCAL":
        shas.append("LOCAL")
    return shas


def _parse_historical_script_shas(kcc_repo, raw_arg, baseline_script_full, target_kcc_sha):
    if raw_arg is None or raw_arg.strip().lower() == "auto":
        return _discover_historical_script_shas(kcc_repo, baseline_script_full, target_kcc_sha)
    tokens = [t.strip() for t in re.split(r"[,\s]+", raw_arg.strip()) if t.strip()]
    out = []
    for tok in tokens:
        if tok.upper() == "LOCAL":
            out.append("LOCAL")
        else:
            full = resolve_commit(kcc_repo, tok)
            if not full:
                sys.exit("historical script commit %s not found in %s" % (tok, kcc_repo))
            out.append(full)
    if target_kcc_sha.upper() == "LOCAL" and (not out or out[-1] != "LOCAL"):
        out.append("LOCAL")
    return out


def _collect_release_dates_between(kcc_repo, from_data_sha, target_kcc_sha):
    """Returns (blocked_removed_dates, crd_added_dates, static_added_dates) keyed by lowercase kind / CRD basename."""
    is_local = target_kcc_sha.upper() == "LOCAL"
    after_ref = resolve_commit(kcc_repo, "HEAD") if is_local else resolve_commit(kcc_repo, target_kcc_sha)
    blocked_removed = {}
    crd_added = {}
    static_added = {}
    if from_data_sha.upper() != "LOCAL":
        rev_range = "%s..%s" % (from_data_sha, after_ref)
        raw_bundle = git_output(
            kcc_repo, "log", "--first-parent", "-m", "--reverse", "-p", "--format=COMMIT:%H|%as|%s",
            rev_range, "--", BUILD_RELEASE_BUNDLE_REL,
        )
        cur_date = ""
        in_blocked = False
        added_in_hunk = set()
        removed_in_hunk = []
        for ln in raw_bundle.splitlines():
            if ln.startswith("COMMIT:"):
                for k in removed_in_hunk:
                    if k not in added_in_hunk:
                        blocked_removed[k] = cur_date
                added_in_hunk, removed_in_hunk = set(), []
                cur_date = ln.split("|", 2)[1]
                in_blocked = False
            elif ln.startswith("@@"):
                in_blocked = "BLOCKED_KINDS" in ln
            elif ln.startswith("+++") or ln.startswith("---"):
                continue
            elif ln.startswith(" ") or ln.startswith("+") or ln.startswith("-"):
                body = ln[1:]
                if "BLOCKED_KINDS=(" in body:
                    in_blocked = True
                    continue
                if in_blocked and body.strip() == ")":
                    in_blocked = False
                    continue
                if not in_blocked:
                    continue
                val = body.split("#")[0].strip().strip('"').strip("'").lower()
                if not val:
                    continue
                if ln.startswith("-"):
                    removed_in_hunk.append(val)
                elif ln.startswith("+"):
                    added_in_hunk.add(val)
        for k in removed_in_hunk:
            if k not in added_in_hunk:
                blocked_removed[k] = cur_date

        raw_crds = git_output(
            kcc_repo, "log", "--first-parent", "-m", "--reverse", "--diff-filter=A", "--name-only",
            "--format=COMMIT:%H|%as|%s", rev_range, "--", CRD_REL,
        )
        cur_date = ""
        for ln in raw_crds.splitlines():
            if ln.startswith("COMMIT:"):
                cur_date = ln.split("|", 2)[1]
            elif ln.strip():
                crd_added.setdefault(os.path.basename(ln.strip()), cur_date)

        raw_static = git_output(
            kcc_repo, "log", "--first-parent", "-m", "--reverse", "-p", "--format=COMMIT:%H|%as|%s",
            rev_range, "--", STATIC_CONFIG_REL,
        )
        cur_date = ""
        for ln in raw_static.splitlines():
            if ln.startswith("COMMIT:"):
                cur_date = ln.split("|", 2)[1]
            elif ln.startswith("+") and not ln.startswith("+++"):
                m = re.search(r'Kind:\s*"([A-Za-z0-9]+)"', ln)
                if m:
                    static_added.setdefault(m.group(1).lower(), cur_date)

    if is_local:
        today = datetime.now(timezone.utc).strftime("%Y-%m-%d")
        diff_bundle = git_output(kcc_repo, "diff", "HEAD", "--", BUILD_RELEASE_BUNDLE_REL)
        in_b = False
        for ln in diff_bundle.splitlines():
            if ln.startswith("@@"):
                in_b = "BLOCKED_KINDS" in ln
            elif ln.startswith("-") and not ln.startswith("---") and in_b:
                val = ln[1:].split("#")[0].strip().strip('"').strip("'").lower()
                if val:
                    blocked_removed[val] = today
        untracked = git_output(kcc_repo, "ls-files", "--others", "--exclude-standard", "--", CRD_REL).splitlines()
        for p in untracked:
            crd_added.setdefault(os.path.basename(p.strip()), today)
        diff_static = git_output(kcc_repo, "diff", "HEAD", "--", STATIC_CONFIG_REL)
        for ln in diff_static.splitlines():
            if ln.startswith("+") and not ln.startswith("+++"):
                m = re.search(r'Kind:\s*"([A-Za-z0-9]+)"', ln)
                if m:
                    static_added[m.group(1).lower()] = today

    return blocked_removed, crd_added, static_added


def _release_date_for_record(rec, release_maps, fallback_kind=""):
    if rec.get("decision") in (DECISION_IN_SCOPE_TIER_1, DECISION_IN_SCOPE_TIER_2, DECISION_DROPPED):
        return "N/A"
    blocked_removed, crd_added, static_added = release_maps
    candidates = []
    if rec.get("kind"):
        candidates.append(rec["kind"])
    for item in rec.get("kcc_kinds", "").split(";"):
        k = item.split("(")[0].strip()
        if k:
            candidates.append(k)
    if fallback_kind:
        candidates.append(fallback_kind)
    for k in candidates:
        if k.lower() in blocked_removed:
            return blocked_removed[k.lower()]
    for k in candidates:
        if k.lower() in static_added:
            return static_added[k.lower()]
    kcc_link = rec.get("kcc_link", "")
    if kcc_link:
        base = kcc_link.rsplit("/", 1)[-1]
        if base in crd_added:
            return crd_added[base]
    return "N/A"


def _apply_tracker_step(tracked, step_map, prev_step_map, step_date, step_subj, default_old_cat="dropped"):
    """Updates tracked rows for one evaluation step and promotes any newly baseline-eligible rows."""
    for rid, row in tracked.items():
        rec = step_map.get(rid)
        if not rec:
            new_cat = "non-resource"
            if new_cat != row["category"]:
                detail = SYNTH_SKIP_TYPES.get(row["resource_type"], step_subj or "")
                reason = "%s is not a valid GCP resource" % row["kind"]
                if detail:
                    reason = "%s (%s)" % (reason, detail.rstrip("."))
                entry = _format_tracker_change(step_date, row["category"], new_cat, reason)
                row["change log"] = "%s\n%s" % (row["change log"], entry) if row["change log"] else entry
                row["category"] = new_cat
            continue
        new_cat = _tracker_category(rec)
        if new_cat != row["category"]:
            reason = _tracker_change_reason(rec, new_cat, step_subj)
            entry = _format_tracker_change(step_date, row["category"], new_cat, reason)
            row["change log"] = "%s\n%s" % (row["change log"], entry) if row["change log"] else entry
            row["category"] = new_cat

    for rid, rec in sorted(step_map.items()):
        if rid not in tracked and rec["decision"] in TRACKER_BASELINE_DECISIONS:
            old_rec = prev_step_map.get(rid) if prev_step_map else None
            if old_rec and old_rec["decision"] not in TRACKER_BASELINE_DECISIONS:
                continue
            old_cat = _tracker_category(old_rec) if old_rec else default_old_cat
            new_cat = _tracker_category(rec)
            reason = _tracker_change_reason(rec, new_cat, step_subj)
            tracked[rid] = {
                "id": rid,
                "resource_type": rec["resource_type"],
                "service": rec["service"],
                "kind": rec["kind"],
                "category": new_cat,
                "released date": "N/A",
                "change log": _format_tracker_change(step_date, old_cat, new_cat, reason),
                "_baseline_kind": old_rec["kind"] if old_rec else rec["kind"],
            }


def _load_existing_tracker(kcc_repo, out_dir):
    script_dir = os.path.dirname(os.path.abspath(__file__))
    local_json = os.path.join(out_dir, "gcp_resources_tracker.json")
    if os.path.realpath(out_dir) != os.path.realpath(script_dir) and os.path.exists(local_json):
        with open(local_json, encoding="utf-8") as f:
            return json.load(f), local_json
    head_raw = git_output(kcc_repo, "show", "HEAD:%s/gcp_resources_tracker.json" % GREENFIELD_REL)
    if head_raw:
        return json.loads(head_raw), "HEAD"
    if os.path.exists(local_json):
        with open(local_json, encoding="utf-8") as f:
            return json.load(f), local_json
    return None, None


def run_tracker(googleapis_sha, proto_root, googleapis_repo, kcc_repo, kcc_dir, kcc_sha, temp_dir, out_dir,
                baseline_data_sha=None, baseline_script_sha=None, historical_script_shas=None, fetch_pins=True):
    """Generates or updates gcp_resources_tracker.{csv,json} tracking cohort categorization and releases."""
    full_googleapis_sha = resolve_commit(googleapis_repo, googleapis_sha) or googleapis_sha
    pb = compile_descriptor_set(proto_root, os.path.join(temp_dir, "googleapis-%s.pb" % full_googleapis_sha))
    files = decode_descriptor_set(pb)

    pins = []
    for sha, users in collect_googleapis_pins(kcc_dir):
        if fetch_pins and not resolve_commit(googleapis_repo, sha):
            run_shell("git fetch --depth 1 origin %s" % sha, cwd=googleapis_repo)
        pin_root, pin_full = export_googleapis_protos(googleapis_repo, sha, temp_dir)
        if not pin_root:
            continue
        pin_pb = compile_descriptor_set(pin_root, os.path.join(temp_dir, "googleapis-%s.pb" % pin_full))
        names = {m["full"]: fd["name"] for fd in decode_descriptor_set(pin_pb) for m in fd["messages"]}
        when = git_output(googleapis_repo, "log", "-1", "--format=%ct", sha) or "0"
        pins.append((sha, users, names, int(when)))
    if pins and "global (apis/git.versions)" in pins[0][1]:
        ordered = [pins[0]] + sorted(pins[1:], key=lambda p: (p[3], p[0]))
    else:
        ordered = sorted(pins, key=lambda p: (p[3], p[0]))
    pins = [(sha, users, names) for sha, users, names, _ in ordered]

    target_script_sha = "LOCAL" if kcc_sha.upper() == "LOCAL" else resolve_commit(kcc_repo, kcc_sha)
    if not target_script_sha:
        sys.exit("KCC commit %s not found in %s" % (kcc_sha, kcc_repo))

    if baseline_data_sha:
        base_data_full = resolve_commit(kcc_repo, baseline_data_sha)
        if not base_data_full:
            sys.exit("baseline data commit %s not found in %s" % (baseline_data_sha, kcc_repo))
        base_script_input = baseline_script_sha or baseline_data_sha
        base_script_full = resolve_commit(kcc_repo, base_script_input)
        if not base_script_full:
            sys.exit("baseline script commit %s not found in %s" % (base_script_input, kcc_repo))

        hist_shas = _parse_historical_script_shas(kcc_repo, historical_script_shas, base_script_full, kcc_sha)
        base_map, _, _ = _evaluate_gcp_at_state(
            googleapis_repo, full_googleapis_sha, kcc_repo, base_data_full, base_script_full,
            temp_dir, files, pins,
        )

        tracked = {}
        for rid, rec in sorted(base_map.items()):
            if rec["decision"] in TRACKER_BASELINE_DECISIONS:
                tracked[rid] = {
                    "id": rid,
                    "resource_type": rec["resource_type"],
                    "service": rec["service"],
                    "kind": rec["kind"],
                    "category": _tracker_category(rec),
                    "released date": "N/A",
                    "change log": "",
                    "_baseline_kind": rec["kind"],
                }

        prev_step_map = base_map
        fallback_runner = base_script_full if _commit_supports_gcp_only(kcc_repo, base_script_full) else None
        replayed_shas = []
        for s_sha in hist_shas:
            step_map, _, resolved_s = _evaluate_gcp_at_state(
                googleapis_repo, full_googleapis_sha, kcc_repo, base_data_full, s_sha,
                temp_dir, files, pins, fallback_script_full=fallback_runner,
            )
            if resolved_s != "LOCAL" and _commit_supports_gcp_only(kcc_repo, resolved_s):
                fallback_runner = resolved_s
            _, step_date, step_subj = _tracker_commit_info(kcc_repo, resolved_s)
            replayed_shas.append(resolved_s)
            _apply_tracker_step(tracked, step_map, prev_step_map, step_date, step_subj, default_old_cat="untracked")
            prev_step_map = step_map

        target_map, target_data_full, target_script_resolved = _evaluate_gcp_at_state(
            googleapis_repo, full_googleapis_sha, kcc_repo, kcc_sha, target_script_sha,
            temp_dir, files, pins,
        )
        blocked_removed, crd_added, static_added = _collect_release_dates_between(kcc_repo, base_data_full, kcc_sha)
        release_maps = (blocked_removed, crd_added, static_added)
        prev_data_ref = base_data_full
        prev_non_res = []
    else:
        prev_doc, prev_src = _load_existing_tracker(kcc_repo, out_dir)
        if not prev_doc:
            sys.exit("no existing gcp_resources_tracker.json found in HEAD or %s; pass --baseline-data-sha" % out_dir)
        prev_meta = prev_doc["meta"]
        base_data_full = prev_meta["baseline_data_sha"]
        base_script_full = prev_meta["baseline_script_sha"]
        replayed_shas = list(prev_meta.get("historical_script_shas", []))
        prev_non_res = list(prev_meta.get("non_resource_drops", prev_meta.get("pruned_non_resources", [])))
        prev_data_ref = prev_meta.get("data_sha") or base_data_full
        if prev_data_ref.upper() == "LOCAL":
            prev_data_ref = resolve_commit(kcc_repo, "HEAD") if prev_src == "HEAD" else base_data_full

        if target_script_sha != "LOCAL":
            replayed_shas.append(target_script_sha)

        base_latest_map, _, _ = _evaluate_gcp_at_state(
            googleapis_repo, full_googleapis_sha, kcc_repo, base_data_full, target_script_sha,
            temp_dir, files, pins,
        )
        target_map, target_data_full, target_script_resolved = _evaluate_gcp_at_state(
            googleapis_repo, full_googleapis_sha, kcc_repo, kcc_sha, target_script_sha,
            temp_dir, files, pins,
        )
        _, step_date, step_subj = _tracker_commit_info(kcc_repo, target_script_resolved)
        release_maps = _collect_release_dates_between(kcc_repo, prev_data_ref, kcc_sha)

        tracked = {}
        for prev_row in prev_doc["resources"]:
            rid = prev_row.get("id") or prev_row["resource_type"]
            tracked[rid] = dict(prev_row, id=rid, _baseline_kind=prev_row["kind"])
        _apply_tracker_step(tracked, base_latest_map, None, step_date, step_subj, default_old_cat="dropped")

    final_resources = []
    non_resource_drops = []
    all_release_maps = None
    for rid, row in sorted(tracked.items()):
        t_rec = target_map.get(rid)
        if not t_rec:
            non_resource_drops.append(rid)
            final_resources.append({
                "id": rid,
                "resource_type": row["resource_type"],
                "service": row["service"],
                "kind": row["kind"],
                "category": row["category"],
                "released date": "N/A",
                "change log": row["change log"],
            })
            continue
        rel_date = row.get("released date", "N/A")
        if t_rec["decision"] in (DECISION_IN_SCOPE_TIER_1, DECISION_IN_SCOPE_TIER_2, DECISION_DROPPED):
            rel_date = "N/A"
        elif rel_date == "N/A":
            rel_date = _release_date_for_record(t_rec, release_maps, row.get("_baseline_kind", ""))
            if rel_date == "N/A" and prev_data_ref != base_data_full:
                if all_release_maps is None:
                    all_release_maps = _collect_release_dates_between(kcc_repo, base_data_full, kcc_sha)
                rel_date = _release_date_for_record(t_rec, all_release_maps, row.get("_baseline_kind", ""))
        final_resources.append({
            "id": rid,
            "resource_type": t_rec["resource_type"],
            "service": t_rec["service"],
            "kind": t_rec["kind"],
            "category": row["category"],
            "released date": rel_date,
            "change log": row["change log"],
        })

    final_resources.sort(key=lambda r: (r["service"], r["kind"], r["resource_type"]))
    csv_rows = [{col: r[col] for col in GCP_TRACKER_COLUMNS} for r in final_resources]

    os.makedirs(out_dir, exist_ok=True)
    csv_path = os.path.join(out_dir, "gcp_resources_tracker.csv")
    json_path = os.path.join(out_dir, "gcp_resources_tracker.json")
    _write_csv(csv_path, GCP_TRACKER_COLUMNS, csv_rows)

    all_non_resource_drops = list(dict.fromkeys(prev_non_res + non_resource_drops))
    tracker_meta = {
        "schema_version": 1,
        "googleapis_sha": full_googleapis_sha,
        "baseline_data_sha": base_data_full,
        "baseline_script_sha": base_script_full,
        "historical_script_shas": replayed_shas,
        "data_sha": target_data_full,
        "script_sha": target_script_resolved,
        "count": len(final_resources),
        "non_resource_drops": all_non_resource_drops,
        "by_category": dict(sorted(Counter(r["category"] for r in final_resources).items())),
        "released_count": sum(1 for r in final_resources if r["released date"] != "N/A"),
    }
    _write_json(json_path, {"meta": tracker_meta, "resources": final_resources})
    return csv_path, json_path, tracker_meta


def _print_decision_matrices(sections):
    """Prints one or more (title, rows) decision x KCC-status tables using a shared column width."""
    width = max(len(d) for d in DECISION_ORDER)
    header = "%-*s %s  total" % (width, "decision", " ".join("%11s" % STATUS_SHORT[s] for s in STATUS_ORDER))
    for title, part in sections:
        if not part:
            continue
        counts = Counter((r["decision"], r["kcc_status"]) for r in part)
        print("\n--- %s ---" % title)
        print(header)
        for d in DECISION_ORDER:
            vals = [counts.get((d, s), 0) for s in STATUS_ORDER]
            if sum(vals):
                print("%-*s %s  %5d" % (width, d, " ".join("%11s" % (v or "") for v in vals), sum(vals)))


def _print_top_candidates(title, candidates, k, include_status=False):
    print("\n--- %s (%d total) ---" % (title, len(candidates)))
    for r in candidates[:k]:
        suffix = " [%s]" % r["kcc_status"] if include_status else ""
        print("  - %s (%s)%s" % (r["kind"], r["resource_type"], suffix))
        print("    Decision: %s | Layer: %s | Ops: %s" % (r["decision"], r["layer"] or "?", r["ops"]))
        flags = [f for f in r["flags"].split("; ") if f]
        if flags:
            print("    Flags:    %s" % ", ".join(flags))


def print_manageability_summary(records, k, kcc_kinds):
    sections = []
    for group in API_GROUP_ORDER:
        rows = [r for r in records if r["api_group"] == group]
        stable = [r for r in rows if r["kcc_stability"] == STABILITY_STABLE]
        sections.append(("%s (decision x KCC status)" % group, rows))
        sections.append(("%s: of those, the rows a stable (v1beta1) KCC kind serves" % group, stable))
    _print_decision_matrices(sections)
    print("\nKCC kinds: all %d are on the list, %d on a googleapis resource and %d under \"%s\"." % (
        kcc_kinds["total"], kcc_kinds["with_googleapis_resource"], kcc_kinds["without_googleapis_resource"],
        DECISION_NO_GOOGLEAPIS))
    for dec in (DECISION_LEGACY_EXCEPTION, DECISION_NEEDS_REVIEW, DECISION_DROPPED):
        sub = [r for r in records if r["decision"] == dec and r["drop_reason"]]
        if not sub:
            continue
        print("\n--- %s subsections (Google Cloud / Other Google APIs) ---" % dec)
        for reason, n in Counter(r["drop_reason"] for r in sub).most_common():
            cloud = sum(1 for r in sub if r["drop_reason"] == reason and r["api_group"] == API_GROUP_CLOUD)
            print("  %5d %5d  %s" % (cloud, n - cloud, reason))
    new = [r for r in records if r["kcc_status"] == STATUS_NET_NEW and r["decision"] in CANDIDATE_DECISION_ORDER]
    cloud_new = sorted(
        (r for r in new if r["api_group"] == API_GROUP_CLOUD),
        key=lambda r: (CANDIDATE_DECISION_ORDER[r["decision"]], CANDIDATE_LAYER_ORDER.get(r["layer"], 4), r["id"]),
    )
    other_new = Counter(r["api_family"] for r in new if r["api_group"] == API_GROUP_OTHER)
    _print_top_candidates("Top %d net-new Google Cloud candidates" % k, cloud_new, k)
    print("\nOther Google APIs: %d net-new candidates (%s)" % (
        sum(other_new.values()), ", ".join("%s %d" % kv for kv in sorted(other_new.items()))))


def _print_reason_subsection(title, reasons):
    print("\n--- %s ---" % title)
    for reason, n in reasons.items():
        print("  %5d  %s" % (n, reason))


def print_gcp_only_summary(records, removed_duplicates, k):
    summary = gcp_resource_summary(records, removed_duplicates)
    stable = [r for r in records if r["kcc_stability"] == STABILITY_STABLE]
    _print_decision_matrices((
        ("Google Cloud googleapis resources (decision x KCC status)", records),
        ("Google Cloud: of those, the rows a stable (v1beta1) KCC kind serves", stable),
    ))
    in_scope = summary["in_scope"]
    pct = (100.0 * summary["in_scope_supported"] / in_scope) if in_scope else 0.0
    print("\nGCP resources (googleapis, deduplicated): %d total = %d in-scope "
          "(%d released, %d tier 1, %d tier 2, %d legacy exception, %d needs review) + %d dropped "
          "(%d dirty duplicate declarations stripped)." % (
              summary["total"], in_scope, summary["in_scope_released"], summary["in_scope_tier_1"],
              summary["in_scope_tier_2"], summary["in_scope_legacy_exception"], summary["in_scope_needs_review"],
              summary["dropped"], summary["removed_duplicates"]))
    print("In-scope parity: %d/%d (%.1f%%) supported by a controller; %d unsupported (%d net-new, %d types-only)." % (
        summary["in_scope_supported"], in_scope, pct, summary["in_scope_unsupported"],
        summary["in_scope_net_new"], summary["in_scope_types_only"]))
    if summary["in_scope_legacy_exception_reasons"]:
        _print_reason_subsection("In-Scope (Legacy Exception) subsections (Google Cloud)",
                                 summary["in_scope_legacy_exception_reasons"])
    if summary["in_scope_needs_review_reasons"]:
        _print_reason_subsection("In-Scope (Needs Review) subsections (Google Cloud)",
                                 summary["in_scope_needs_review_reasons"])
    _print_reason_subsection("Drop reasons (Google Cloud)", summary["drop_reasons"])
    unsupported = sorted(
        (r for r in records if r["decision"] in CANDIDATE_DECISION_ORDER and r["kcc_status"] in GCP_UNSUPPORTED_STATUSES),
        key=lambda r: (CANDIDATE_DECISION_ORDER[r["decision"]], CANDIDATE_LAYER_ORDER.get(r["layer"], 4), r["id"]),
    )
    _print_top_candidates("Top %d unsupported Google Cloud candidates" % k, unsupported, k, include_status=True)


def run_manageability(googleapis_sha, proto_root, googleapis_repo, kcc_dir, kcc_sha, temp_dir, out_dir, k,
                      fetch_pins=True, write_manageability=False, write_googleapis=False, write_gcp_only=False,
                      use_local_rules=False):
    full_sha = resolve_commit(googleapis_repo, googleapis_sha) or googleapis_sha
    pb = compile_descriptor_set(proto_root, os.path.join(temp_dir, "googleapis-%s.pb" % full_sha))
    files = decode_descriptor_set(pb)

    # Descriptor sets for KCC's googleapis pins, compiled from the full upstream tree at each pin (not the
    # curated subset that generate-proto.sh builds into .build/), so "pinned" means "googleapis@pin has it".
    pins = []
    skipped = []
    for sha, users in collect_googleapis_pins(kcc_dir):
        if fetch_pins and not resolve_commit(googleapis_repo, sha):
            run_shell("git fetch --depth 1 origin %s" % sha, cwd=googleapis_repo)
        pin_root, pin_full = export_googleapis_protos(googleapis_repo, sha, temp_dir)
        if not pin_root:
            skipped.append(sha)
            continue
        pin_pb = compile_descriptor_set(pin_root, os.path.join(temp_dir, "googleapis-%s.pb" % pin_full))
        names = {m["full"]: fd["name"] for fd in decode_descriptor_set(pin_pb) for m in fd["messages"]}
        when = git_output(googleapis_repo, "log", "-1", "--format=%ct", sha) or "0"
        pins.append((sha, users, names, int(when)))
    if skipped:
        print("[WARN] googleapis pins not available in %s were skipped; the pin columns are incomplete until they "
              "can be fetched (needs network; don't pass --no-fetch-pins): %s"
              % (googleapis_repo, ", ".join(s[:8] for s in skipped)))
    if pins and "global (apis/git.versions)" in pins[0][1]:
        ordered = [pins[0]] + sorted(pins[1:], key=lambda p: (p[3], p[0]))
    else:
        ordered = sorted(pins, key=lambda p: (p[3], p[0]))
    pins = [(sha, users, names) for sha, users, names, _ in ordered]

    # Only trust git when kcc_dir is the root of its own checkout (not a snapshot nested in another repo).
    top = git_output(kcc_dir, "rev-parse", "--show-toplevel")
    is_root = bool(top) and os.path.realpath(top) == os.path.realpath(kcc_dir)
    kcc_ref, uncommitted = kcc_input_commit(kcc_dir) if is_root else ("", [])
    kcc_ref = kcc_ref or (kcc_sha if kcc_sha.upper() != "LOCAL" else "master")
    if uncommitted:
        print("[WARN] %d input file(s) have uncommitted changes (%s%s). Links into them may show other lines, and the "
              "list will change once they are committed: commit them, then run this again."
              % (len(uncommitted), ", ".join(uncommitted[:5]), ", ..." if len(uncommitted) > 5 else ""))
    script_dir = os.path.dirname(os.path.abspath(__file__))
    # All three modes (--manageability, --googleapis, --googleapis-gcp-only) use the modern rule set
    # (no legacy skip-list, example-api, or policy_exclusions).
    classifier = ManageabilityClassifier(files, full_sha, proto_root, kcc_dir, kcc_ref, script_dir, pins,
                                         GitBlobReader(googleapis_repo), gcp_only=True,
                                         use_local_rules=use_local_rules)
    records = classifier.classify()
    # No timestamps or local paths: the JSON only depends on the inputs it records here.
    base_meta = {"schema_version": 3, "googleapis_sha": full_sha, "kcc_ref": kcc_ref,
                 "kcc_uncommitted_inputs": uncommitted,
                 "googleapis_pins": [{"sha": sha, "used_by": users} for sha, users, _ in pins],
                 "skipped_googleapis_pins": skipped, "config_fallbacks": sorted(set(classifier.config_fallbacks)),
                 "rules_source": "local" if use_local_rules else "kcc",
                 "kind_naming": classifier.kind_naming}
    gcp_records, removed_dups = scope_gcp_resources(records)
    other_records = [r for r in records
                     if r["api_group"] == API_GROUP_OTHER and r["decision"] != DECISION_NO_GOOGLEAPIS]
    kcc_only_records = [r for r in records if r["decision"] == DECISION_NO_GOOGLEAPIS]
    matched = len(classifier.matched_kinds)
    kcc_kinds = {"total": len(classifier.crd), "with_googleapis_resource": matched,
                 "without_googleapis_resource": len(classifier.crd) - matched}

    if write_gcp_only:
        all_json, all_csv, unsup_csv, unsup_json = write_gcp_only_outputs(gcp_records, removed_dups, out_dir, base_meta)
        print_gcp_only_summary(gcp_records, removed_dups, k)
        print("\n[SAVED] Full GCP resources written to %s and %s" % (all_json, all_csv))
        print("[SAVED] Unsupported GCP resources written to %s and %s" % (unsup_csv, unsup_json))

    if write_googleapis:
        googleapis_records = gcp_records + other_records
        meta = dict(base_meta, kcc_kinds=kcc_kinds, removed_duplicate_rows=len(removed_dups),
                    non_gcp_resources=len(other_records))
        os.makedirs(out_dir, exist_ok=True)
        rows = _sorted_rows(googleapis_records)
        doc = {"meta": dict(meta, counts=manageability_counts(rows), stable_counts=manageability_counts(rows, True)),
               "resources": rows}
        json_path = os.path.join(out_dir, "googleapis_resources_all.json")
        csv_path = os.path.join(out_dir, "googleapis_resources_all.csv")
        _write_json(json_path, doc)
        _write_csv(csv_path, MANAGEABILITY_COLUMNS, rows)
        if not write_manageability:
            print_manageability_summary(googleapis_records, k, kcc_kinds)
        print("\n[SAVED] All googleapis resources written to %s and %s" % (json_path, csv_path))

    if write_manageability:
        all_records = gcp_records + other_records + kcc_only_records
        meta = dict(base_meta, kcc_kinds=kcc_kinds, removed_duplicate_rows=len(removed_dups),
                    non_gcp_resources=len(other_records))
        json_path, csv_path = write_manageability_outputs(all_records, out_dir, meta)
        print_manageability_summary(all_records, k, kcc_kinds)
        print("\n[SAVED] Manageability list written to %s and %s" % (json_path, csv_path))


def main():
    parser = argparse.ArgumentParser(
        description="Calculate KCC coverage of googleapis resources.",
        epilog="Example: python3 hack/tools/greenfield/calculate_coverage.py master LOCAL 20 --manageability "
               "--googleapis-repo .build/third_party/googleapis")
    parser.add_argument("googleapis_sha", help="git SHA, branch or tag of googleapis/googleapis")
    parser.add_argument("kcc_sha", help="git SHA of k8s-config-connector, or LOCAL for the current directory")
    parser.add_argument("k", nargs="?", type=int, default=10, help="number of top candidates to print (default 10)")
    parser.add_argument("--update-gap", action="store_true", help="write the gap_analysis.txt snapshot (legacy analysis)")
    parser.add_argument("--resources-list", action="store_true", help="write resources_list.json (legacy analysis)")
    parser.add_argument("--manageability", action="store_true",
                        help="classify all real googleapis resources (deduplicated GCP + Other Google APIs dropped "
                             "as 'non-gcp') plus other KCC-only GCP resources, and write "
                             "manageability_list.json/.csv; requires protoc")
    parser.add_argument("--googleapis", action="store_true",
                        help="classify all real googleapis resources using the modern rule set (deduplicated GCP "
                             "resources + Other Google APIs dropped with drop_reason='non-gcp', excluding KCC-only "
                             "non-googleapis rows) and write googleapis_resources_all.{json,csv}")
    parser.add_argument("--googleapis-gcp-only", "--gcp-only", dest="gcp_only", action="store_true",
                        help="run protoc-based decision classification scoped strictly to GCP resources from "
                             "googleapis (excludes Other Google APIs, KCC-only rows, and dirty duplicate declarations) "
                             "and write gcp_resources_all.{json,csv} and compact gcp_resources_unsupported.{csv,json} "
                             "without touching manageability_list.{json,csv}")
    parser.add_argument("--tracker", action="store_true",
                        help="generate or update gcp_resources_tracker.{csv,json} tracking cohort categorization, "
                             "release dates, and historical script change logs")
    parser.add_argument("--baseline-data-sha",
                        help="baseline KCC data SHA whose unsupported (Tier 1/Tier 2) resources seed --tracker")
    parser.add_argument("--baseline-script-sha",
                        help="baseline KCC script+rules SHA paired with --baseline-data-sha (defaults to --baseline-data-sha)")
    parser.add_argument("--historical-script-shas",
                        help="comma/space-separated historical script+rules SHAs (or 'auto') to replay for --tracker")
    parser.add_argument("--googleapis-repo",
                        help="use this local googleapis git clone (e.g. .build/third_party/googleapis) instead of "
                             "cloning; protos are exported with `git archive`, so its checkout is not modified")
    parser.add_argument("--kcc-repo",
                        help="use this local k8s-config-connector git clone (e.g. .) when kcc_sha is not LOCAL; "
                             "exports the commit with `git archive`, so its checkout and .git directory are not modified")
    parser.add_argument("--use-local-rules", action="store_true",
                        help="read rule JSONs, controllerbuilder nondeclarative.go/deprecated.go, and serviceprefixes "
                             "from this script's local checkout instead of the analyzed KCC tree (useful when evaluating "
                             "an older KCC SHA against current local rules)")
    parser.add_argument("--output-dir", help="directory for manageability_list.json/.csv (default: this script's dir)")
    parser.add_argument("--no-fetch-pins", action="store_true",
                        help="don't fetch missing googleapis pin commits (apis/git.versions, apis/*/generate.sh); "
                             "skipped pins are listed in the JSON meta and make the pin columns incomplete")
    args = parser.parse_args()

    temp_dir = os.path.join(os.environ.get("TMPDIR", "/tmp"), "kcc_coverage")
    os.makedirs(temp_dir, exist_ok=True)

    if args.googleapis_repo:
        googleapis_repo = os.path.abspath(args.googleapis_repo)
        googleapis_dir, _ = export_googleapis_protos(googleapis_repo, args.googleapis_sha, temp_dir)
        if not googleapis_dir:
            sys.exit("googleapis commit %s not found in %s (git fetch it first)" % (args.googleapis_sha, googleapis_repo))
    else:
        googleapis_dir = os.path.join(temp_dir, "googleapis")
        prepare_repo("https://github.com/googleapis/googleapis.git", googleapis_dir, args.googleapis_sha)
        googleapis_repo = googleapis_dir

    kcc_repo = os.path.abspath(args.kcc_repo or ".")
    kcc_sha_for_meta = args.kcc_sha
    if args.kcc_sha.upper() == "LOCAL":
        kcc_dir = "."
    elif args.kcc_repo:
        kcc_dir, kcc_full = export_kcc_archive(kcc_repo, args.kcc_sha, temp_dir)
        if not kcc_dir:
            sys.exit("KCC commit %s not found in %s (git fetch it first)" % (args.kcc_sha, kcc_repo))
        kcc_sha_for_meta = kcc_full
    else:
        kcc_dir = os.path.join(temp_dir, "kcc")
        prepare_repo("https://github.com/GoogleCloudPlatform/k8s-config-connector.git", kcc_dir, args.kcc_sha)
        kcc_repo = kcc_dir

    if args.manageability or args.googleapis or args.gcp_only or args.tracker:
        out_dir = args.output_dir or os.path.dirname(os.path.abspath(__file__))
        if args.manageability or args.googleapis or args.gcp_only:
            run_manageability(args.googleapis_sha, googleapis_dir, googleapis_repo, kcc_dir, kcc_sha_for_meta, temp_dir,
                              out_dir, args.k, fetch_pins=not args.no_fetch_pins,
                              write_manageability=args.manageability,
                              write_googleapis=args.googleapis,
                              write_gcp_only=args.gcp_only,
                              use_local_rules=args.use_local_rules)
        if args.tracker:
            csv_path, json_path, t_meta = run_tracker(
                args.googleapis_sha, googleapis_dir, googleapis_repo, kcc_repo, kcc_dir, kcc_sha_for_meta,
                temp_dir, out_dir, baseline_data_sha=args.baseline_data_sha,
                baseline_script_sha=args.baseline_script_sha,
                historical_script_shas=args.historical_script_shas,
                fetch_pins=not args.no_fetch_pins,
            )
            print("\n[SAVED] Tracker written to %s and %s (%d resources, %d released)" % (
                csv_path, json_path, t_meta["count"], t_meta["released_count"]))
        if not (args.update_gap or args.resources_list):
            return

    run_gap_analysis(args.googleapis_sha, args.kcc_sha, args.k, args.update_gap, args.resources_list,
                     googleapis_dir, kcc_dir)


if __name__ == "__main__":
    main()
