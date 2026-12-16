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

package networkservices

import (
	"testing"

	krmnetworkservicesv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/networkservices/v1beta1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func TestNormalizeGCPResourceName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "bare bucket name",
			input:    "my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "gs scheme",
			input:    "gs://my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "storage API URL with storage/v1/b",
			input:    "https://storage.googleapis.com/storage/v1/b/my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "www storage API URL",
			input:    "https://www.googleapis.com/storage/v1/b/my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "storage URL without path prefix",
			input:    "https://storage.googleapis.com/my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "compute backend service URL",
			input:    "https://compute.googleapis.com/compute/v1/projects/my-project/global/backendServices/my-backend",
			expected: "projects/my-project/global/backendServices/my-backend",
		},
		{
			name:     "networkservices URL",
			input:    "https://networkservices.googleapis.com/v1/projects/my-project/locations/global/gateways/my-gateway",
			expected: "projects/my-project/locations/global/gateways/my-gateway",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeGCPResourceName(tc.input)
			if got != tc.expected {
				t.Errorf("normalizeGCPResourceName(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestNormalizeStorageBucketName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "bare bucket name",
			input:    "my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "gs prefix",
			input:    "gs://my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "projects path format",
			input:    "projects/my-project/buckets/my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "full storage API URL",
			input:    "https://www.googleapis.com/storage/v1/b/my-bucket",
			expected: "my-bucket",
		},
		{
			name:     "storage host URL",
			input:    "https://storage.googleapis.com/my-bucket",
			expected: "my-bucket",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := normalizeStorageBucketName(tc.input)
			if got != tc.expected {
				t.Errorf("normalizeStorageBucketName(%q) = %q, want %q", tc.input, got, tc.expected)
			}
		})
	}
}

func TestHttprouteDestinations_ToProto(t *testing.T) {
	mapCtx := &direct.MapContext{}

	tests := []struct {
		name        string
		input       *krmnetworkservicesv1beta1.HttprouteDestinations
		wantService string
	}{
		{
			name: "serviceRef",
			input: &krmnetworkservicesv1beta1.HttprouteDestinations{
				ServiceRef: &krmnetworkservicesv1beta1.BackendServiceRef{
					External: "projects/my-project/global/backendServices/my-service",
				},
			},
			wantService: "projects/my-project/global/backendServices/my-service",
		},
		{
			name: "storageBucketRef with projects path",
			input: &krmnetworkservicesv1beta1.HttprouteDestinations{
				StorageBucketRef: &storagev1beta1.StorageBucketRef{
					External: "projects/my-project/buckets/my-bucket",
				},
			},
			wantService: "my-bucket",
		},
		{
			name: "storageBucketRef with bare name",
			input: &krmnetworkservicesv1beta1.HttprouteDestinations{
				StorageBucketRef: &storagev1beta1.StorageBucketRef{
					External: "my-bucket",
				},
			},
			wantService: "my-bucket",
		},
		{
			name: "storageBucketRef with gs scheme",
			input: &krmnetworkservicesv1beta1.HttprouteDestinations{
				StorageBucketRef: &storagev1beta1.StorageBucketRef{
					External: "gs://my-bucket",
				},
			},
			wantService: "my-bucket",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pbDest := HttprouteDestinations_ToProto(mapCtx, tc.input)
			if pbDest == nil {
				t.Fatalf("HttprouteDestinations_ToProto returned nil")
			}
			if pbDest.GetServiceName() != tc.wantService {
				t.Errorf("GetServiceName() = %q, want %q", pbDest.GetServiceName(), tc.wantService)
			}
		})
	}
}

func TestHttprouteDestination_ToProto(t *testing.T) {
	mapCtx := &direct.MapContext{}

	input := &krmnetworkservicesv1beta1.HttprouteDestination{
		ServiceRef: &krmnetworkservicesv1beta1.BackendServiceRef{
			External: "projects/my-project/global/backendServices/my-service",
		},
	}
	pbDest := HttprouteDestination_ToProto(mapCtx, input)
	if pbDest == nil {
		t.Fatalf("HttprouteDestination_ToProto returned nil")
	}
	want := "projects/my-project/global/backendServices/my-service"
	if pbDest.GetServiceName() != want {
		t.Errorf("GetServiceName() = %q, want %q", pbDest.GetServiceName(), want)
	}
}
