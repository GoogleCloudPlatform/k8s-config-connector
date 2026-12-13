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

"""Seeds a GCP project's Retail default_catalog with synthetic products and
backdated UserEvents so RetailModel real-GCP E2E tests (recommended-for-you and
frequently-bought-together) can pass CreateModel's historical data validation.

Usage:
    python3 pkg/test/resourcefixture/testdata/basic/retail/v1alpha1/retailmodel/seed_retail_data.py \\
      --project <your-gcp-project-id>

Notes:
- Uses Retail v2 inline bulk import APIs (products:import and userEvents:import),
  so no GCS bucket or extra IAM setup is required.
- Retail's CreateModel data-readiness check reads aggregated stats produced by
  GCP's daily event-stats pipeline. After running this one-shot backfill, allow
  up to ~24 hours (the next daily stats pipeline run) for the backfilled events
  to be reflected before running `./hack/record-gcp` for RetailModel fixtures.
"""

import argparse
import datetime
import json
import os
import random
import subprocess
import sys
import time
import urllib.error
import urllib.request

RETAIL_API_BASE = "https://retail.googleapis.com/v2"


def get_access_token() -> str:
  token = os.environ.get("GOOGLE_OAUTH_ACCESS_TOKEN", "").strip()
  if token:
    return token
  for cmd in (
      ["gcloud", "auth", "application-default", "print-access-token", "--quiet"],
      ["gcloud", "auth", "print-access-token", "--quiet"],
  ):
    try:
      out = subprocess.check_output(cmd, text=True, stderr=subprocess.PIPE).strip()
      if out:
        return out
    except subprocess.CalledProcessError:
      continue
  raise RuntimeError(
      "Could not obtain access token via gcloud ADC or GOOGLE_OAUTH_ACCESS_TOKEN."
  )


def api_request(method: str, url: str, token: str, project: str, payload=None):
  data = json.dumps(payload).encode("utf-8") if payload is not None else None
  headers = {
      "Authorization": f"Bearer {token}",
      "x-goog-user-project": project,
      "Content-Type": "application/json",
  }
  req = urllib.request.Request(url, data=data, headers=headers, method=method)
  try:
    with urllib.request.urlopen(req, timeout=120) as resp:
      return json.loads(resp.read().decode("utf-8"))
  except urllib.error.HTTPError as e:
    body = e.read().decode("utf-8", errors="replace")
    raise RuntimeError(f"HTTP {e.code} calling {method} {url}: {body}") from e


def wait_lro(op: dict, token: str, project: str, label: str) -> dict:
  op_name = op["name"]
  url = f"{RETAIL_API_BASE}/{op_name}"
  deadline = time.time() + 600
  while not op.get("done"):
    if time.time() > deadline:
      raise TimeoutError(f"Timed out waiting for LRO {label} ({op_name})")
    time.sleep(2)
    op = api_request("GET", url, token, project)
  if "error" in op:
    raise RuntimeError(f"LRO {label} failed: {json.dumps(op['error'])}")
  meta = op.get("metadata", {})
  resp = op.get("response", {})
  success = meta.get("successCount", "?")
  failure = meta.get("failureCount", "0")
  samples = resp.get("errorSamples", [])
  print(f"  [{label}] done: successCount={success}, failureCount={failure}")
  if str(failure) not in ("0", "") or samples:
    raise RuntimeError(
        f"LRO {label} reported import failures (failureCount={failure}): "
        f"{json.dumps(samples[:3])}"
    )
  return op


def build_products(num_products: int) -> list[dict]:
  products = []
  for i in range(num_products):
    pid = f"kcc-seed-prod-{i:03d}"
    products.append({
        "id": pid,
        "type": "PRIMARY",
        "title": f"KCC Test Product {i:03d}",
        "categories": ["Electronics > Accessories"],
        "priceInfo": {
            "currencyCode": "USD",
            "price": 19.99,
            "originalPrice": 24.99,
        },
        "availability": "IN_STOCK",
    })
  return products


def build_user_events(
    num_products: int,
    num_visitors: int,
    events_per_type: int,
    span_days: int,
    seed: int = 42,
) -> list[dict]:
  rng = random.Random(seed)
  now_utc = datetime.datetime.now(datetime.timezone.utc)
  product_ids = [f"kcc-seed-prod-{i:03d}" for i in range(num_products)]
  visitor_ids = [f"kcc-visitor-{i:03d}" for i in range(num_visitors)]

  def event_time(idx: int) -> str:
    # Spread deterministically across trailing [1, span_days] days in UTC
    # (never in the future, so the event-stats pipeline counts every day).
    day_offset = (idx % span_days) + 1
    dt = now_utc - datetime.timedelta(
        days=day_offset,
        hours=rng.randint(1, 22),
        minutes=rng.randint(0, 59),
        seconds=rng.randint(0, 59),
    )
    return dt.strftime("%Y-%m-%dT%H:%M:%SZ")

  events: list[dict] = []

  # 1. detail-page-view (used by recommended-for-you, others-you-may-like, etc.)
  for i in range(events_per_type):
    pid = product_ids[i % num_products]
    vid = visitor_ids[i % num_visitors]
    events.append({
        "eventType": "detail-page-view",
        "visitorId": vid,
        "eventTime": event_time(i),
        "productDetails": [{"product": {"id": pid}}],
    })

  # 2. home-page-view (required for recommended-for-you)
  for i in range(events_per_type):
    vid = visitor_ids[i % num_visitors]
    events.append({
        "eventType": "home-page-view",
        "visitorId": vid,
        "eventTime": event_time(i),
    })

  # 3. add-to-cart (required for cvr / revenue-per-session objectives)
  for i in range(events_per_type):
    pid = product_ids[i % num_products]
    vid = visitor_ids[i % num_visitors]
    events.append({
        "eventType": "add-to-cart",
        "visitorId": vid,
        "eventTime": event_time(i),
        "productDetails": [{"product": {"id": pid}, "quantity": 1}],
    })

  # 4. purchase-complete with 2 co-purchased items (required for frequently-bought-together)
  for i in range(events_per_type):
    pid1 = product_ids[i % num_products]
    pid2 = product_ids[(i + 1 + (i // num_products) % 5) % num_products]
    vid = visitor_ids[i % num_visitors]
    events.append({
        "eventType": "purchase-complete",
        "visitorId": vid,
        "eventTime": event_time(i),
        "productDetails": [
            {"product": {"id": pid1}, "quantity": 1},
            {"product": {"id": pid2}, "quantity": 1},
        ],
        "purchaseTransaction": {
            "id": f"kcc-txn-{i:06d}",
            "revenue": 39.98,
            "currencyCode": "USD",
        },
    })

  return events


def main() -> int:
  parser = argparse.ArgumentParser(
      description="Seed GCP Retail default_catalog for KCC RetailModel E2E tests."
  )
  parser.add_argument("--project", required=True, help="GCP project ID")
  parser.add_argument("--catalog", default="default_catalog", help="Retail catalog ID")
  parser.add_argument("--branch", default="default_branch", help="Retail branch ID")
  parser.add_argument("--num-products", type=int, default=150)
  parser.add_argument("--num-visitors", type=int, default=200)
  parser.add_argument("--events-per-type", type=int, default=12000)
  parser.add_argument("--span-days", type=int, default=14)
  parser.add_argument("--event-batch-size", type=int, default=4000)
  parser.add_argument("--dry-run", action="store_true")
  args = parser.parse_args()

  products = build_products(args.num_products)
  events = build_user_events(
      num_products=args.num_products,
      num_visitors=args.num_visitors,
      events_per_type=args.events_per_type,
      span_days=args.span_days,
  )
  print(
      f"Prepared {len(products)} products and {len(events)} user events "
      f"({args.events_per_type}/type across {args.span_days} trailing UTC days) "
      f"for project {args.project}/{args.catalog}."
  )
  if args.dry_run:
    print("Sample product:", json.dumps(products[0]))
    print("Sample purchase event:", json.dumps(events[-1]))
    return 0

  token = get_access_token()

  # 1. Import products in batches of 75 (recommended inline max is 100)
  branch_parent = (
      f"projects/{args.project}/locations/global/catalogs/{args.catalog}/branches/{args.branch}"
  )
  print(f"Importing {len(products)} products into {branch_parent}...")
  for start in range(0, len(products), 75):
    batch = products[start : start + 75]
    op = api_request(
        "POST",
        f"{RETAIL_API_BASE}/{branch_parent}/products:import",
        token,
        args.project,
        {
            "inputConfig": {"productInlineSource": {"products": batch}},
            "reconciliationMode": "INCREMENTAL",
        },
    )
    wait_lro(op, token, args.project, f"products[{start}:{start + len(batch)}]")

  # 2. Import user events in batches (recommended inline max is 10k)
  catalog_parent = f"projects/{args.project}/locations/global/catalogs/{args.catalog}"
  print(
      f"Importing {len(events)} user events into {catalog_parent} "
      f"in batches of {args.event_batch_size}..."
  )
  for start in range(0, len(events), args.event_batch_size):
    batch = events[start : start + args.event_batch_size]
    op = api_request(
        "POST",
        f"{RETAIL_API_BASE}/{catalog_parent}/userEvents:import",
        token,
        args.project,
        {
            "inputConfig": {"userEventInlineSource": {"userEvents": batch}},
        },
    )
    wait_lro(op, token, args.project, f"userEvents[{start}:{start + len(batch)}]")

  print(
      "Seeding complete! Allow up to ~24h (next daily event-stats pipeline run) "
      "for Retail CreateModel data-readiness stats to refresh."
  )
  return 0


if __name__ == "__main__":
  sys.exit(main())
