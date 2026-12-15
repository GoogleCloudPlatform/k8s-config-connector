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

package geminidataanalytics

import (
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
)

func TestEndpointForLocation(t *testing.T) {
	tests := []struct {
		location string
		want     string
	}{
		{
			location: "",
			want:     "",
		},
		{
			location: "global",
			want:     "",
		},
		{
			location: "us",
			want:     "https://geminidataanalytics.us.rep.googleapis.com",
		},
		{
			location: "eu",
			want:     "https://geminidataanalytics.eu.rep.googleapis.com",
		},
		{
			location: "us-central1",
			want:     "https://geminidataanalytics.us-central1.rep.googleapis.com",
		},
		{
			location: "australia-southeast1",
			want:     "https://geminidataanalytics.australia-southeast1.rep.googleapis.com",
		},
	}

	for _, tc := range tests {
		t.Run(tc.location, func(t *testing.T) {
			got := EndpointForLocation(tc.location)
			if got != tc.want {
				t.Errorf("EndpointForLocation(%q) = %q, want %q", tc.location, got, tc.want)
			}
		})
	}
}

func TestRestClientOptions(t *testing.T) {
	cfg := &config.ControllerConfig{}

	for _, loc := range []string{"", "global", "us", "us-central1"} {
		t.Run("location="+loc, func(t *testing.T) {
			opts, err := restClientOptions(cfg, loc)
			if err != nil {
				t.Fatalf("restClientOptions(cfg, %q) returned error: %v", loc, err)
			}
			if loc != "" && loc != "global" {
				if len(opts) == 0 {
					t.Fatalf("restClientOptions(cfg, %q) returned empty opts, expected endpoint option", loc)
				}
			}
		})
	}
}
