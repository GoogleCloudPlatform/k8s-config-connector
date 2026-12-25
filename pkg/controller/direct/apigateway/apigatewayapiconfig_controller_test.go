// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package apigateway

import (
	"context"
	"net/http"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
)

func TestAPIGatewayAPIConfig_AdapterForURL(t *testing.T) {
	ctx := context.Background()
	m := &apiConfigModel{
		config: config.ControllerConfig{
			HTTPClient: &http.Client{},
		},
	}

	// Non-matching URLs must return (nil, nil) so other direct models in the registry can match.
	unrelatedURLs := []string{
		"//bigquery.googleapis.com/projects/mock-project/datasets/mydataset",
		"//securesourcemanager.googleapis.com/projects/mock-project/locations/us-central1/instances/ssminstance-sample",
		"//compute.googleapis.com/projects/mock-project/global/networks/mynetwork",
		"projects/p/locations/l/keyRings/k",
		"//pubsub.googleapis.com/projects/p/topics/t",
		"invalid-url",
		"",
	}
	for _, u := range unrelatedURLs {
		adapter, err := m.AdapterForURL(ctx, u)
		if err != nil {
			t.Errorf("AdapterForURL(%q) returned unexpected error: %v, expected (nil, nil)", u, err)
		}
		if adapter != nil {
			t.Errorf("AdapterForURL(%q) returned unexpected adapter: %v, expected nil", u, adapter)
		}
	}

	// Matching URL should parse and return an adapter
	url := "//apigateway.googleapis.com/projects/my-project/locations/global/apis/my-api/configs/my-config"
	adapter, err := m.AdapterForURL(ctx, url)
	if err != nil {
		t.Fatalf("AdapterForURL(%q) unexpected error: %v", url, err)
	}
	if adapter == nil {
		t.Fatalf("AdapterForURL(%q) expected non-nil adapter", url)
	}
	cfgAdapter, ok := adapter.(*apiConfigAdapter)
	if !ok {
		t.Fatalf("expected *apiConfigAdapter, got %T", adapter)
	}
	if cfgAdapter.id.Project != "my-project" || cfgAdapter.id.Api != "my-api" || cfgAdapter.id.Config != "my-config" {
		t.Errorf("parsed identity mismatch: got %+v", cfgAdapter.id)
	}
}
