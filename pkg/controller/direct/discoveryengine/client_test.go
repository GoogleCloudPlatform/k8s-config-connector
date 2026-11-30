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

package discoveryengine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	"google.golang.org/api/option"
)

func TestEndpointForLocation(t *testing.T) {
	tests := []struct {
		location string
		want     string
	}{
		{location: "", want: ""},
		{location: "global", want: ""},
		{location: "us", want: "https://discoveryengine.us.rep.googleapis.com"},
		{location: "eu", want: "https://discoveryengine.eu.rep.googleapis.com"},
	}

	for _, tc := range tests {
		got := EndpointForLocation(tc.location)
		if got != tc.want {
			t.Errorf("EndpointForLocation(%q) = %q, want %q", tc.location, got, tc.want)
		}
	}
}

func extractEndpoint(opts []option.ClientOption) string {
	for _, opt := range opts {
		val := reflect.ValueOf(opt)
		if strings.Contains(reflect.TypeOf(opt).String(), "withEndpoint") {
			return val.String()
		}
	}
	return ""
}

func TestRestClientOptions(t *testing.T) {
	tests := []struct {
		name         string
		projectID    string
		location     string
		wantEndpoint string
	}{
		{
			name:         "empty location defaults to global without endpoint option",
			projectID:    "test-project",
			location:     "",
			wantEndpoint: "",
		},
		{
			name:         "global location uses default endpoint without endpoint option",
			projectID:    "test-project",
			location:     "global",
			wantEndpoint: "",
		},
		{
			name:         "us location configures regional endpoint",
			projectID:    "test-project",
			location:     "us",
			wantEndpoint: "https://discoveryengine.us.rep.googleapis.com",
		},
		{
			name:         "eu location configures regional endpoint",
			projectID:    "test-project",
			location:     "eu",
			wantEndpoint: "https://discoveryengine.eu.rep.googleapis.com",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.ControllerConfig{}
			opts, err := restClientOptions(cfg, tc.projectID, tc.location)
			if err != nil {
				t.Fatalf("restClientOptions failed: %v", err)
			}
			gotEndpoint := extractEndpoint(opts)
			if gotEndpoint != tc.wantEndpoint {
				t.Errorf("extractEndpoint() = %q, want %q", gotEndpoint, tc.wantEndpoint)
			}
		})
	}
}
