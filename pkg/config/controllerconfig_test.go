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

package config

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/oauth2"
	"google.golang.org/api/option"
	ghttptransport "google.golang.org/api/transport/http"
	"google.golang.org/grpc"
)

func extractQuotaProject(opts []option.ClientOption) string {
	for _, opt := range opts {
		if strings.Contains(reflect.TypeOf(opt).String(), "withQuotaProject") {
			return reflect.ValueOf(opt).String()
		}
	}
	return ""
}

func extractUserAgent(opts []option.ClientOption) string {
	for _, opt := range opts {
		if strings.Contains(reflect.TypeOf(opt).String(), "withUA") {
			return reflect.ValueOf(opt).String()
		}
	}
	return ""
}

func hasTokenSource(opts []option.ClientOption) bool {
	for _, opt := range opts {
		if strings.Contains(reflect.TypeOf(opt).String(), "withTokenSource") {
			return true
		}
	}
	return false
}

func hasGRPCDialOption(opts []option.ClientOption) bool {
	for _, opt := range opts {
		if strings.Contains(reflect.TypeOf(opt).String(), "withGRPCDialOption") {
			return true
		}
	}
	return false
}

func TestResolveQuotaProject(t *testing.T) {
	tests := []struct {
		name             string
		config           ControllerConfig
		options          []ClientOption
		wantQuotaProject string
	}{
		// 1. SERVICE_ACCOUNT_PROJECT (UserProjectOverride = false)
		{
			name: "requestProjectPolicy: SERVICE_ACCOUNT_PROJECT (no options)",
			config: ControllerConfig{
				UserProjectOverride: false,
			},
			wantQuotaProject: "",
		},
		{
			name: "requestProjectPolicy: SERVICE_ACCOUNT_PROJECT with WithResourceProject",
			config: ControllerConfig{
				UserProjectOverride: false,
			},
			options: []ClientOption{
				WithResourceProject("tenant-project-a"),
			},
			wantQuotaProject: "",
		},
		{
			name: "requestProjectPolicy: SERVICE_ACCOUNT_PROJECT with WithDefaultQuotaProject",
			config: ControllerConfig{
				UserProjectOverride: false,
			},
			options: []ClientOption{
				WithDefaultQuotaProject("default-proj"),
			},
			wantQuotaProject: "",
		},
		{
			name: "requestProjectPolicy: SERVICE_ACCOUNT_PROJECT with both options",
			config: ControllerConfig{
				UserProjectOverride: false,
			},
			options: []ClientOption{
				WithResourceProject("tenant-project-a"),
				WithDefaultQuotaProject("default-proj"),
			},
			wantQuotaProject: "",
		},
		{
			name: "requestProjectPolicy: SERVICE_ACCOUNT_PROJECT ignores BillingProject when override is false",
			config: ControllerConfig{
				UserProjectOverride: false,
				BillingProject:      "static-billing-project",
			},
			options: []ClientOption{
				WithResourceProject("tenant-project-a"),
			},
			wantQuotaProject: "",
		},

		// 2. BILLING_PROJECT (UserProjectOverride = true, BillingProject != "")
		{
			name: "requestProjectPolicy: BILLING_PROJECT (no options)",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "static-billing-project",
			},
			wantQuotaProject: "static-billing-project",
		},
		{
			name: "requestProjectPolicy: BILLING_PROJECT with WithResourceProject",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "static-billing-project",
			},
			options: []ClientOption{
				WithResourceProject("tenant-project-a"),
			},
			wantQuotaProject: "static-billing-project",
		},
		{
			name: "requestProjectPolicy: BILLING_PROJECT with WithDefaultQuotaProject",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "static-billing-project",
			},
			options: []ClientOption{
				WithDefaultQuotaProject("default-proj"),
			},
			wantQuotaProject: "static-billing-project",
		},
		{
			name: "requestProjectPolicy: BILLING_PROJECT with both options",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "static-billing-project",
			},
			options: []ClientOption{
				WithResourceProject("tenant-project-a"),
				WithDefaultQuotaProject("default-proj"),
			},
			wantQuotaProject: "static-billing-project",
		},

		// 3. RESOURCE_PROJECT (UserProjectOverride = true, BillingProject = "")
		{
			name: "requestProjectPolicy: RESOURCE_PROJECT (no options)",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "",
			},
			wantQuotaProject: "",
		},
		{
			name: "requestProjectPolicy: RESOURCE_PROJECT with WithResourceProject",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "",
			},
			options: []ClientOption{
				WithResourceProject("tenant-project-a"),
			},
			wantQuotaProject: "tenant-project-a",
		},
		{
			name: "requestProjectPolicy: RESOURCE_PROJECT with WithDefaultQuotaProject",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "",
			},
			options: []ClientOption{
				WithDefaultQuotaProject("default-proj"),
			},
			wantQuotaProject: "default-proj",
		},
		{
			name: "requestProjectPolicy: RESOURCE_PROJECT with both (resource project takes precedence)",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "",
			},
			options: []ClientOption{
				WithResourceProject("tenant-project-a"),
				WithDefaultQuotaProject("default-proj"),
			},
			wantQuotaProject: "tenant-project-a",
		},
		{
			name: "requestProjectPolicy: RESOURCE_PROJECT with empty resource project falls back to default quota project",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "",
			},
			options: []ClientOption{
				WithResourceProject(""),
				WithDefaultQuotaProject("default-proj"),
			},
			wantQuotaProject: "default-proj",
		},
		{
			name: "requestProjectPolicy: RESOURCE_PROJECT with empty resource project and empty default quota project",
			config: ControllerConfig{
				UserProjectOverride: true,
				BillingProject:      "",
			},
			options: []ClientOption{
				WithResourceProject(""),
			},
			wantQuotaProject: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var opts clientOptions
			for _, opt := range tc.options {
				opt(&opts)
			}
			got := tc.config.ResolveQuotaProject(opts)
			if got != tc.wantQuotaProject {
				t.Errorf("ResolveQuotaProject() = %q, want %q", got, tc.wantQuotaProject)
			}
		})
	}
}

type roundTripRecorder struct {
	lastReq *http.Request
}

func (r *roundTripRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.lastReq = req
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       http.NoBody,
	}, nil
}

type dummyTokenSource struct{}

func (d *dummyTokenSource) Token() (*oauth2.Token, error) {
	return &oauth2.Token{AccessToken: "dummy-token"}, nil
}

func TestRESTClientOptions(t *testing.T) {
	t.Run("without HTTPClient attaches WithQuotaProject when quota project resolved", func(t *testing.T) {
		cfg := ControllerConfig{
			UserAgent:           "test-agent",
			UserProjectOverride: true,
			BillingProject:      "",
		}
		opts, err := cfg.RESTClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("RESTClientOptions failed: %v", err)
		}

		if got := extractQuotaProject(opts); got != "tenant-proj" {
			t.Errorf("extractQuotaProject() = %q, want %q", got, "tenant-proj")
		}
		if got := extractUserAgent(opts); got != "test-agent" {
			t.Errorf("extractUserAgent() = %q, want %q", got, "test-agent")
		}
	})

	t.Run("without HTTPClient attaches WithQuotaProject under BILLING_PROJECT", func(t *testing.T) {
		cfg := ControllerConfig{
			UserProjectOverride: true,
			BillingProject:      "billing-proj",
		}
		opts, err := cfg.RESTClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("RESTClientOptions failed: %v", err)
		}

		if got := extractQuotaProject(opts); got != "billing-proj" {
			t.Errorf("extractQuotaProject() = %q, want %q", got, "billing-proj")
		}
	})

	t.Run("without HTTPClient omits WithQuotaProject under SERVICE_ACCOUNT_PROJECT", func(t *testing.T) {
		cfg := ControllerConfig{
			UserProjectOverride: false,
		}
		opts, err := cfg.RESTClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("RESTClientOptions failed: %v", err)
		}

		if got := extractQuotaProject(opts); got != "" {
			t.Errorf("extractQuotaProject() = %q, want empty", got)
		}
	})

	t.Run("without HTTPClient attaches WithTokenSource when configured", func(t *testing.T) {
		cfg := ControllerConfig{
			GCPTokenSource: &dummyTokenSource{},
		}
		opts, err := cfg.RESTClientOptions()
		if err != nil {
			t.Fatalf("RESTClientOptions failed: %v", err)
		}
		if !hasTokenSource(opts) {
			t.Errorf("expected WithTokenSource in opts")
		}
	})

	t.Run("with HTTPClient attaches optionsRoundTripper setting X-goog-user-project", func(t *testing.T) {
		recorder := &roundTripRecorder{}
		cfg := ControllerConfig{
			UserAgent:           "test-agent",
			UserProjectOverride: true,
			BillingProject:      "",
			HTTPClient:          &http.Client{Transport: recorder},
		}
		opts, err := cfg.RESTClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("RESTClientOptions failed: %v", err)
		}

		// quotaProject option must NOT be present in opts when HTTPClient is used
		if got := extractQuotaProject(opts); got != "" {
			t.Errorf("expected no WithQuotaProject option when HTTPClient is set, got %q", got)
		}

		client, _, err := ghttptransport.NewClient(context.Background(), opts...)
		if err != nil {
			t.Fatalf("ghttptransport.NewClient failed: %v", err)
		}

		req, err := http.NewRequestWithContext(context.Background(), "GET", "https://example.com", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}

		_, err = client.Transport.RoundTrip(req)
		if err != nil {
			t.Fatalf("RoundTrip failed: %v", err)
		}

		if got := req.Header.Get("X-goog-user-project"); got != "tenant-proj" {
			t.Errorf("X-goog-user-project header = %q, want %q", got, "tenant-proj")
		}
		if got := req.Header.Get("User-Agent"); got != "test-agent" {
			t.Errorf("User-Agent header = %q, want %q", got, "test-agent")
		}
	})

	t.Run("with HTTPClient omits X-goog-user-project when quota project is empty", func(t *testing.T) {
		recorder := &roundTripRecorder{}
		cfg := ControllerConfig{
			UserProjectOverride: false,
			HTTPClient:          &http.Client{Transport: recorder},
		}
		opts, err := cfg.RESTClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("RESTClientOptions failed: %v", err)
		}

		client, _, err := ghttptransport.NewClient(context.Background(), opts...)
		if err != nil {
			t.Fatalf("ghttptransport.NewClient failed: %v", err)
		}

		req, err := http.NewRequestWithContext(context.Background(), "GET", "https://example.com", nil)
		if err != nil {
			t.Fatalf("failed to create request: %v", err)
		}

		_, err = client.Transport.RoundTrip(req)
		if err != nil {
			t.Fatalf("RoundTrip failed: %v", err)
		}

		if got := req.Header.Get("X-goog-user-project"); got != "" {
			t.Errorf("X-goog-user-project header = %q, want empty", got)
		}
	})
}

func TestGRPCClientOptions(t *testing.T) {
	t.Run("attaches WithQuotaProject under RESOURCE_PROJECT", func(t *testing.T) {
		cfg := ControllerConfig{
			UserAgent:           "test-agent",
			UserProjectOverride: true,
			BillingProject:      "",
		}
		opts, err := cfg.GRPCClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("GRPCClientOptions failed: %v", err)
		}

		if got := extractQuotaProject(opts); got != "tenant-proj" {
			t.Errorf("extractQuotaProject() = %q, want %q", got, "tenant-proj")
		}
		if got := extractUserAgent(opts); got != "test-agent" {
			t.Errorf("extractUserAgent() = %q, want %q", got, "test-agent")
		}
	})

	t.Run("attaches WithQuotaProject under BILLING_PROJECT", func(t *testing.T) {
		cfg := ControllerConfig{
			UserProjectOverride: true,
			BillingProject:      "billing-proj",
		}
		opts, err := cfg.GRPCClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("GRPCClientOptions failed: %v", err)
		}

		if got := extractQuotaProject(opts); got != "billing-proj" {
			t.Errorf("extractQuotaProject() = %q, want %q", got, "billing-proj")
		}
	})

	t.Run("omits WithQuotaProject under SERVICE_ACCOUNT_PROJECT", func(t *testing.T) {
		cfg := ControllerConfig{
			UserProjectOverride: false,
		}
		opts, err := cfg.GRPCClientOptions(WithResourceProject("tenant-proj"))
		if err != nil {
			t.Fatalf("GRPCClientOptions failed: %v", err)
		}

		if got := extractQuotaProject(opts); got != "" {
			t.Errorf("extractQuotaProject() = %q, want empty", got)
		}
	})

	t.Run("attaches WithTokenSource when configured", func(t *testing.T) {
		cfg := ControllerConfig{
			GCPTokenSource: &dummyTokenSource{},
		}
		opts, err := cfg.GRPCClientOptions()
		if err != nil {
			t.Fatalf("GRPCClientOptions failed: %v", err)
		}
		if !hasTokenSource(opts) {
			t.Errorf("expected WithTokenSource in opts")
		}
	})

	t.Run("attaches GRPC interceptor when configured", func(t *testing.T) {
		dummyInterceptor := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			return nil
		}
		cfg := ControllerConfig{
			GRPCUnaryClientInterceptor: dummyInterceptor,
		}
		opts, err := cfg.GRPCClientOptions()
		if err != nil {
			t.Fatalf("GRPCClientOptions failed: %v", err)
		}
		if !hasGRPCDialOption(opts) {
			t.Errorf("expected WithGRPCDialOption in opts")
		}
	})
}
