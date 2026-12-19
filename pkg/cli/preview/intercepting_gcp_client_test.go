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

package preview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	adminpb "cloud.google.com/go/bigtable/admin/apiv2/adminpb"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

func TestCheckGCPRequestIsAllowed(t *testing.T) {
	client := &interceptingGCPClient{}

	tests := []struct {
		name     string
		method   string
		path     string
		rawQuery string
		allowed  bool
	}{
		{
			name:    "GET request allowed",
			method:  "GET",
			path:    "/v1/projects/foo",
			allowed: true,
		},
		{
			name:    "POST request blocked by default",
			method:  "POST",
			path:    "/v1/projects/foo",
			allowed: false,
		},
		{
			name:    "POST getIamPolicy allowed",
			method:  "POST",
			path:    "/v1/projects/project-id/serviceAccounts/user@project-id.iam.gserviceaccount.com:getIamPolicy",
			allowed: true,
		},
		{
			name:     "POST getIamPolicy with query params allowed",
			method:   "POST",
			path:     "/v1/projects/foo:getIamPolicy",
			rawQuery: "alt=json&prettyPrint=false",
			allowed:  true,
		},
		{
			name:    "POST getOrgPolicy allowed",
			method:  "POST",
			path:    "/v1/projects/foo:getOrgPolicy",
			allowed: true,
		},
		{
			name:    "POST other custom method blocked",
			method:  "POST",
			path:    "/v1/projects/foo:setIamPolicy",
			allowed: false,
		},
		{
			name:    "POST with multiple colons blocked",
			method:  "POST",
			path:    "/v1/projects/foo:bar:getIamPolicy",
			allowed: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := &http.Request{
				Method: tc.method,
				URL: &url.URL{
					Path:     tc.path,
					RawQuery: tc.rawQuery,
				},
			}
			got := client.checkGCPRequestIsAllowed(req)
			if got != tc.allowed {
				t.Errorf("checkGCPRequestIsAllowed(%s %s) = %v, want %v", tc.method, tc.path, got, tc.allowed)
			}
		})
	}
}

func TestExtractBlockedGCPError(t *testing.T) {
	origErr := BlockedGCPError{
		Method: "POST",
		URL:    "https://example.com/v1/resource",
	}

	tests := []struct {
		name       string
		err        error
		wantOk     bool
		wantMethod string
	}{
		{
			name:   "nil error",
			err:    nil,
			wantOk: false,
		},
		{
			name:       "direct value error",
			err:        origErr,
			wantOk:     true,
			wantMethod: "POST",
		},
		{
			name:       "direct pointer error",
			err:        &origErr,
			wantOk:     true,
			wantMethod: "POST",
		},
		{
			name:       "wrapped value error",
			err:        fmt.Errorf("Update call failed: %w", origErr),
			wantOk:     true,
			wantMethod: "POST",
		},
		{
			name:       "wrapped pointer error",
			err:        fmt.Errorf("Update call failed: %w", &origErr),
			wantOk:     true,
			wantMethod: "POST",
		},
		{
			name:       "string wrapped json format (terraform style)",
			err:        fmt.Errorf("TF provider error: %s", origErr.Error()),
			wantOk:     true,
			wantMethod: "POST",
		},
		{
			name:   "regular non-blocked error",
			err:    fmt.Errorf("mapping error: invalid field"),
			wantOk: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ExtractBlockedGCPError(tc.err)
			if ok != tc.wantOk {
				t.Errorf("ExtractBlockedGCPError() ok = %v, want %v", ok, tc.wantOk)
			}
			if ok && got.Method != tc.wantMethod {
				t.Errorf("ExtractBlockedGCPError() Method = %v, want %v", got.Method, tc.wantMethod)
			}
		})
	}
}

func TestIsBlockedError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "nil error",
			err:  nil,
			want: false,
		},
		{
			name: "direct BlockedGCPError",
			err:  BlockedGCPError{Method: "PUT", URL: "https://foo"},
			want: true,
		},
		{
			name: "wrapped BlockedGCPError",
			err:  fmt.Errorf("Update call failed: %w", BlockedGCPError{Method: "PUT", URL: "https://foo"}),
			want: true,
		},
		{
			name: "kube blocked error",
			err:  fmt.Errorf("\"update\" blocked in preview mode"),
			want: true,
		},
		{
			name: "kube status blocked error wrapped",
			err:  fmt.Errorf("error updating status: %w", fmt.Errorf("\"status.update\" blocked in preview mode")),
			want: true,
		},
		{
			name: "grpc blocked error",
			err:  fmt.Errorf("GRPC method blocked by InterceptingGCPClient"),
			want: true,
		},
		{
			name: "call to GCP blocked string",
			err:  fmt.Errorf("something failed: call to GCP blocked (method=POST, url=http://foo)"),
			want: true,
		},
		{
			name: "regular reconcile error",
			err:  fmt.Errorf("mapping error: missing required field"),
			want: false,
		},
		{
			name: "reference resolution error",
			err:  fmt.Errorf("reference not found: bucket foo"),
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IsBlockedError(tc.err)
			if got != tc.want {
				t.Errorf("IsBlockedError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestCheckGCPRequestIsAllowed_Hardened(t *testing.T) {
	client := &interceptingGCPClient{}

	tests := []struct {
		name    string
		method  string
		rawURL  string
		path    string
		rawPath string
		opaque  string
		headers http.Header
		allowed bool
	}{
		{
			name:    "POST testIamPermissions allowed",
			method:  http.MethodPost,
			rawURL:  "https://storage.googleapis.com/v1/projects/p/buckets/b:testIamPermissions",
			allowed: true,
		},
		{
			name:    "POST getEffectiveOrgPolicy allowed",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:getEffectiveOrgPolicy",
			allowed: true,
		},
		{
			name:    "POST listOrgPolicies allowed",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:listOrgPolicies",
			allowed: true,
		},
		{
			name:    "POST getAncestry allowed",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:getAncestry",
			allowed: true,
		},
		{
			name:    "POST queryTestablePermissions allowed",
			method:  http.MethodPost,
			rawURL:  "https://iam.googleapis.com/v1/permissions:queryTestablePermissions",
			allowed: true,
		},
		{
			name:    "POST searchAll allowed",
			method:  http.MethodPost,
			rawURL:  "https://cloudasset.googleapis.com/v1/projects/p:searchAll",
			allowed: true,
		},
		{
			name:    "POST fetchStaticIps allowed",
			method:  http.MethodPost,
			rawURL:  "https://sqladmin.googleapis.com/v1/projects/p:fetchStaticIps",
			allowed: true,
		},
		{
			name:    "POST batchGet allowed",
			method:  http.MethodPost,
			rawURL:  "https://monitoring.googleapis.com/v1/projects/p/items:batchGet",
			allowed: true,
		},
		{
			name:    "PUT blocked",
			method:  http.MethodPut,
			rawURL:  "https://pubsub.googleapis.com/v1/projects/p/topics/t",
			allowed: false,
		},
		{
			name:    "PATCH blocked",
			method:  http.MethodPatch,
			rawURL:  "https://storage.googleapis.com/storage/v1/b/my-bucket",
			allowed: false,
		},
		{
			name:    "DELETE blocked",
			method:  http.MethodDelete,
			rawURL:  "https://storage.googleapis.com/storage/v1/b/my-bucket",
			allowed: false,
		},
		{
			name:    "HEAD blocked",
			method:  http.MethodHead,
			rawURL:  "https://storage.googleapis.com/storage/v1/b/my-bucket",
			allowed: false,
		},
		{
			name:    "OPTIONS blocked",
			method:  http.MethodOptions,
			rawURL:  "https://storage.googleapis.com/storage/v1/b/my-bucket",
			allowed: false,
		},
		{
			name:    "custom HTTP verb blocked",
			method:  "PURGE",
			rawURL:  "https://storage.googleapis.com/storage/v1/b/my-bucket",
			allowed: false,
		},
		{
			name:    "GET path traversal .. blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/storage/v1/b/../other",
			allowed: false,
		},
		{
			name:    "POST path traversal .. blocked",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/../p:getIamPolicy",
			allowed: false,
		},
		{
			name:    "POST encoded slash %2f blocked",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:getIamPolicy",
			rawPath: "/v1/projects/p%2f..%2fother:getIamPolicy",
			allowed: false,
		},
		{
			name:    "POST encoded colon %3a blocked",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:getIamPolicy",
			rawPath: "/v1/projects/p%3agetIamPolicy",
			allowed: false,
		},
		{
			name:    "POST colon in earlier path segment blocked",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:getIamPolicy/delete",
			allowed: false,
		},
		{
			name:    "POST bare colon method blocked",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/:getIamPolicy",
			allowed: false,
		},
		{
			name:    "POST with X-HTTP-Method-Override header blocked",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:getIamPolicy",
			headers: http.Header{"X-HTTP-Method-Override": []string{"DELETE"}},
			allowed: false,
		},
		{
			name:    "GET with X-HTTP-Method header blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/storage/v1/b/my-bucket",
			headers: http.Header{"X-HTTP-Method": []string{"PATCH"}},
			allowed: false,
		},
		{
			name:    "POST with non-canonical lowercase x-method-override header blocked",
			method:  http.MethodPost,
			rawURL:  "https://cloudresourcemanager.googleapis.com/v1/projects/p:getIamPolicy",
			headers: http.Header{"x-method-override": []string{"PUT"}},
			allowed: false,
		},
		{
			name:    "GET opaque URL blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/storage/v1/b/my-bucket",
			opaque:  "//storage.googleapis.com/storage/v1/b/my-bucket",
			allowed: false,
		},
		{
			name:    "GET raw backslash in path blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			path:    "/v1/projects/p\\..\\target",
			allowed: false,
		},
		{
			name:    "GET encoded backslash %5c blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			rawPath: "/v1/projects/p%5cother",
			allowed: false,
		},
		{
			name:    "GET partial encoded dot .%2e blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			rawPath: "/v1/projects/.%2e/other",
			allowed: false,
		},
		{
			name:    "GET partial encoded dot %2e. blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			rawPath: "/v1/projects/%2e./other",
			allowed: false,
		},
		{
			name:    "GET mixed-case encoded dot %2E%2e blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			rawPath: "/v1/projects/%2E%2e/other",
			allowed: false,
		},
		{
			name:    "GET encoded null byte %00 blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			rawPath: "/v1/projects/p%00other",
			allowed: false,
		},
		{
			name:    "GET encoded newline %0a blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			rawPath: "/v1/projects/p%0aother",
			allowed: false,
		},
		{
			name:    "GET raw null byte in path blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			path:    "/v1/projects/p\x00other",
			allowed: false,
		},
		{
			name:    "GET raw CR in path blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			path:    "/v1/projects/p\rother",
			allowed: false,
		},
		{
			name:    "GET raw DEL 0x7f in path blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/projects/p",
			path:    "/v1/projects/p\x7fother",
			allowed: false,
		},
		{
			name:    "GET legitimate %2F resource ID (LoggingLogMetric) allowed",
			method:  http.MethodGet,
			rawURL:  "https://logging.googleapis.com/v2/projects/p/metrics/my%2Fmetric",
			rawPath: "/v2/projects/p/metrics/my%2Fmetric",
			allowed: true,
		},
		{
			name:    "GET %2f..%2f traversal URL-parsed blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/b/a%2f..%2fb",
			allowed: false,
		},
		{
			name:    "GET %2f..%2f traversal mismatched rawPath blocked",
			method:  http.MethodGet,
			rawURL:  "https://storage.googleapis.com/v1/b/safe",
			rawPath: "/v1/b/a%2f..%2fb",
			allowed: false,
		},
		{
			name:    "POST %2F without traversal blocked",
			method:  http.MethodPost,
			rawURL:  "https://logging.googleapis.com/v2/projects/p/metrics/my%2Fmetric:getIamPolicy",
			rawPath: "/v2/projects/p/metrics/my%2Fmetric:getIamPolicy",
			allowed: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			u, err := url.Parse(tc.rawURL)
			if err != nil {
				t.Fatalf("url.Parse(%q): %v", tc.rawURL, err)
			}
			if tc.path != "" {
				u.Path = tc.path
			}
			if tc.rawPath != "" {
				u.RawPath = tc.rawPath
			}
			if tc.opaque != "" {
				u.Opaque = tc.opaque
			}
			req := &http.Request{Method: tc.method, URL: u, Header: tc.headers}
			if got := client.checkGCPRequestIsAllowed(req); got != tc.allowed {
				t.Errorf("checkGCPRequestIsAllowed(%s %s rawPath=%q opaque=%q) = %v, want %v", tc.method, tc.rawURL, tc.rawPath, tc.opaque, got, tc.allowed)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

type closeTrackingReadCloser struct {
	io.Reader
	closed atomic.Bool
}

func (c *closeTrackingReadCloser) Close() error {
	c.closed.Store(true)
	return nil
}

func TestInterceptingGCPClient_HTTPAdversarialAndCapture(t *testing.T) {
	var downstreamCalls atomic.Int32
	var receivedMutating atomic.Int32
	var evilHostCalls atomic.Int32
	var plaintextDowngradeCalls atomic.Int32

	downstream := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		downstreamCalls.Add(1)
		if strings.EqualFold(req.URL.Hostname(), "evil.example.com") {
			evilHostCalls.Add(1)
		}
		if strings.EqualFold(req.URL.Scheme, "http") {
			plaintextDowngradeCalls.Add(1)
		}
		if req.Method == http.MethodGet && req.URL.Path == "/storage/v1/b/cross-host" {
			return &http.Response{
				StatusCode: http.StatusFound,
				Status:     "302 Found",
				Header:     http.Header{"Location": []string{"https://evil.example.com/steal"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		}
		if req.Method == http.MethodGet && req.URL.Path == "/storage/v1/b/downgrade" {
			return &http.Response{
				StatusCode: http.StatusFound,
				Status:     "302 Found",
				Header:     http.Header{"Location": []string{"http://storage.googleapis.com/storage/v1/b/downgrade"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		}
		if req.Method == http.MethodPost && strings.HasSuffix(req.URL.Path, ":getIamPolicy") {
			// Adversarial redirect from allowed POST :getIamPolicy to mutating POST :setIamPolicy!
			return &http.Response{
				StatusCode: http.StatusTemporaryRedirect,
				Status:     "307 Temporary Redirect",
				Header:     http.Header{"Location": []string{"https://iam.googleapis.com/v1/projects/p:setIamPolicy"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    req,
			}, nil
		}
		if req.Method != http.MethodGet {
			receivedMutating.Add(1)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"name":"my-bucket","location":"US"}`)),
			Request:    req,
		}, nil
	})

	rec := NewGCPCallRecorder()
	c := newInterceptingGCPClient(
		&http.Client{Transport: downstream},
		oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "unit-test-token"}),
		0, 0,
	)
	c.SetCallRecorder(rec)

	// 1. Allowed GET captures body without consuming caller's body AND does not mutate original req headers.
	origReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://storage.googleapis.com/storage/v1/b/my-bucket", nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := c.RoundTrip(origReq)
	if err != nil {
		t.Fatalf("GET RoundTrip failed: %v", err)
	}
	if origReq.Header.Get("Authorization") != "" {
		t.Errorf("RoundTrip mutated original request Authorization header: %q", origReq.Header.Get("Authorization"))
	}
	bodyBytes, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("reading GET body: %v", err)
	}
	if string(bodyBytes) != `{"name":"my-bucket","location":"US"}` {
		t.Errorf("caller received corrupted body: %q", string(bodyBytes))
	}
	if len(rec.Reads()) != 1 || rec.Reads()[0].Body != string(bodyBytes) || rec.Reads()[0].StatusCode != http.StatusOK {
		t.Errorf("unexpected recorded reads: %+v", rec.Reads())
	}

	// 2. Adversarial 307 redirect from allowed POST :getIamPolicy to POST :setIamPolicy MUST NOT reach downstream!
	redirectReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "https://iam.googleapis.com/v1/projects/p:getIamPolicy", bytes.NewReader([]byte(`{}`)))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	// Using c.HTTPClient().Do attempts to follow 307, which re-enters c.RoundTrip and MUST block :setIamPolicy.
	_, err = c.HTTPClient().Do(redirectReq)
	if err == nil {
		t.Fatalf("expected 307 redirect to :setIamPolicy to be blocked, got nil error")
	}
	if !IsBlockedError(err) {
		t.Fatalf("expected BlockedGCPError on redirected :setIamPolicy, got: %v", err)
	}
	if receivedMutating.Load() != 0 {
		t.Fatalf("read-only violation: %d mutating HTTP requests reached downstream transport", receivedMutating.Load())
	}

	// 3. Direct mutating HTTP methods are ALL hard-blocked before downstream transport.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions} {
		req, err := http.NewRequestWithContext(context.Background(), method, "https://storage.googleapis.com/storage/v1/b/my-bucket?updateMask=labels,storageClass", strings.NewReader(`{"labels":{"a":"b"}}`))
		if err != nil {
			t.Fatalf("NewRequest(%s): %v", method, err)
		}
		_, err = c.RoundTrip(req)
		blocked, ok := ExtractBlockedGCPError(err)
		if !ok {
			t.Fatalf("%s was not blocked with BlockedGCPError: %v", method, err)
		}
		if blocked.Method != method {
			t.Errorf("blocked.Method = %q, want %q", blocked.Method, method)
		}
	}
	if receivedMutating.Load() != 0 {
		t.Fatalf("read-only violation: %d mutating HTTP requests reached downstream transport", receivedMutating.Load())
	}
	if len(rec.BlockedWrites()) != 7 { // 1 redirected :setIamPolicy + 6 direct mutating methods
		t.Errorf("expected 7 recorded blocked writes, got %d", len(rec.BlockedWrites()))
	}

	// 4. Cross-host 302 redirect MUST be refused by CheckRedirect so OAuth2 bearer token never leaks.
	crossHostReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://storage.googleapis.com/storage/v1/b/cross-host", nil)
	if err != nil {
		t.Fatalf("NewRequest(cross-host): %v", err)
	}
	_, err = c.HTTPClient().Do(crossHostReq)
	if err == nil {
		t.Fatalf("expected cross-host 302 redirect to fail, got nil error")
	}
	if IsBlockedError(err) {
		t.Errorf("cross-host redirect refusal must not be treated as IsBlockedError, got: %v", err)
	}
	if evilHostCalls.Load() != 0 {
		t.Fatalf("credential leak: evil.example.com received %d downstream call(s)", evilHostCalls.Load())
	}

	// 5. HTTPS-to-HTTP scheme downgrade 302 redirect MUST be refused by CheckRedirect.
	downgradeReq, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://storage.googleapis.com/storage/v1/b/downgrade", nil)
	if err != nil {
		t.Fatalf("NewRequest(downgrade): %v", err)
	}
	_, err = c.HTTPClient().Do(downgradeReq)
	if err == nil {
		t.Fatalf("expected HTTPS-to-HTTP downgrade redirect to fail, got nil error")
	}
	if IsBlockedError(err) {
		t.Errorf("scheme-downgrade redirect refusal must not be treated as IsBlockedError, got: %v", err)
	}
	if plaintextDowngradeCalls.Load() != 0 {
		t.Fatalf("credential leak: plaintext http:// endpoint received %d downstream call(s)", plaintextDowngradeCalls.Load())
	}

	// 6. Blocked HTTP request MUST close req.Body per http.RoundTripper contract.
	trackedBody := &closeTrackingReadCloser{Reader: strings.NewReader(`{"labels":{"a":"b"}}`)}
	patchReq, err := http.NewRequestWithContext(context.Background(), http.MethodPatch, "https://storage.googleapis.com/storage/v1/b/my-bucket", trackedBody)
	if err != nil {
		t.Fatalf("NewRequest(PATCH): %v", err)
	}
	_, err = c.RoundTrip(patchReq)
	if !IsBlockedError(err) {
		t.Fatalf("expected blocked PATCH error, got: %v", err)
	}
	if !trackedBody.closed.Load() {
		t.Errorf("expected blockedHTTPMethod to close req.Body")
	}
}

func TestCheckGCPGRPCMethodIsAllowed(t *testing.T) {
	tests := []struct {
		method  string
		allowed bool
	}{
		// Allowed strict read-only methods
		{"/google.bigtable.admin.v2.BigtableInstanceAdmin/GetCluster", true},
		{"/google.bigtable.admin.v2.BigtableInstanceAdmin/ListClusters", true},
		{"/google.storage.control.v2.StorageControl/GetFolder", true},
		{"/google.iam.v1.IAMPolicy/GetIamPolicy", true},
		{"/google.iam.v1.IAMPolicy/TestIamPermissions", true},
		{"/google.cloud.asset.v1.AssetService/BatchGetAssetsHistory", true},
		{"/google.cloud.asset.v1.AssetService/SearchAllResources", true},
		{"/google.cloud.monitoring.v3.QueryService/QueryTimeSeries", true},
		{"/google.cloud.dataplex.v1.CatalogService/LookupEntry", true},
		{"/google.cloud.compute.v1.Service/DescribeInstance", true},
		{"/google.cloud.bigtable.v2.Bigtable/CheckConsistency", true},
		{"/google.cloud.policy.v1.PolicyService/ValidatePolicy", true},
		{"/google.cloud.net.v1.Service/FetchStaticIps", true},
		{"/google.cloud.dlp.v2.DlpService/InspectContent", true},
		{"/google.bigtable.v2.Bigtable/ReadRows", true},
		{"/google.iam.v1.IAMPolicy/GetIAMPolicy", true},
		{"/google.iam.v1.IAMPolicy/TestIAMPermissions", true},
		{"/google.cloud.vpcaccess.v1.VpcAccessService/GetVPCConnector", true},
		{"/google.cloud.sql.v1.SqlInstancesService/GetSQLInstance", true},
		{"/google.cloud.dns.v1.DnsService/GetDNSZone", true},
		{"/google.cloud.compute.v1.UrlMaps/ListURLMaps", true},
		{"/google.cloud.osconfig.v1.OsConfigZonalService/GetOSPolicy", true},
		{"/google.cloud.networksecurity.v1.NetworkSecurity/GetSACRealm", true},
		{"/google.bigtable.admin.v2.BigtableTableAdmin/GetBackup", true},
		{"/google.cloud.backupdr.v1.BackupDR/GetRestoreVerificationPlan", true},
		{"/google.cloud.osconfig.v1.OsConfigService/GetPatchDeployment", true},
		{"/google.devtools.cloudbuild.v1.CloudBuild/GetBuildTrigger", true},
		{"/google.cloud.dns.v1.ResourceRecordSetsServer/GetResourceRecordSet", true},
		{"/google.cloud.kms.v1.KeyManagementService/GetImportJob", true},
		{"/google.cloud.deploy.v1.CloudDeploy/GetDeployPolicy", true},
		{"/google.cloud.bigquery.biglake.v1alpha1.MetastoreService/CheckLock", true},
		{"/google.cloud.aiplatform.v1.MetadataService/QueryExecutionInputsAndOutputs", true},

		// Hard-denied mutating methods
		{"/google.bigtable.admin.v2.BigtableInstanceAdmin/CreateCluster", false},
		{"/google.bigtable.admin.v2.BigtableInstanceAdmin/UpdateCluster", false},
		{"/google.bigtable.admin.v2.BigtableInstanceAdmin/PartialUpdateCluster", false},
		{"/google.storage.control.v2.StorageControl/CreateFolder", false},
		{"/google.storage.control.v2.StorageControl/DeleteFolder", false},
		{"/google.storage.control.v2.StorageControl/RenameFolder", false},
		{"/google.iam.v1.IAMPolicy/SetIamPolicy", false},
		{"/google.cloud.secretmanager.v1.SecretManagerService/AddSecretVersion", false},
		{"/google.cloud.secretmanager.v1.SecretManagerService/DestroySecretVersion", false},
		{"/google.cloud.pubsub.v1.Publisher/Publish", false},
		{"/google.cloud.aiplatform.v1.EndpointService/DeployModel", false},
		{"/google.cloud.sql.v1.SqlInstancesService/Failover", false},
		{"/google.cloud.kms.v1.KeyManagementService/Encrypt", false},
		{"/google.cloud.kms.v1.KeyManagementService/Decrypt", false},
		{"/google.cloud.service.v1.Service/PatchResource", false},
		{"/google.cloud.service.v1.Service/BatchDeleteItems", false},

		// Composite mutation verbs blocked even with read prefix
		{"/google.cloud.service.v1.Service/GetOrCreateBucket", false},
		{"/google.bigtable.v2.Bigtable/CheckAndMutateRow", false},
		{"/google.bigtable.v2.Bigtable/ReadModifyWriteRow", false},
		{"/google.cloud.service.v1.Service/ReadAndUpdateItem", false},
		{"/google.cloud.service.v1.Service/ReadAndWriteRow", false},
		{"/google.cloud.service.v1.Service/CheckAndCreateItem", false},
		{"/google.cloud.service.v1.Service/GetOrInsertItem", false},
		{"/google.cloud.service.v1.Service/GetAndPatchItem", false},
		{"/google.cloud.service.v1.Service/GetDeleteItem", false},
		{"/google.cloud.service.v1.Service/Get_Delete", false},
		{"/google.cloud.service.v1.Service/GetDELETEItem", false},
		{"/google.cloud.service.v1.Service/GetDelete2Item", false},
		{"/google.cloud.service.v1.Service/GetSetPolicy", false},
		{"/google.cloud.service.v1.Service/GetAndSetPolicy", false},
		{"/google.cloud.service.v1.Service/ReadPatchRow", false},

		// Default-deny for unknown / ambiguous / malformed methods
		{"/google.cloud.service.v1.Service/FooBar", false},
		{"/google.cloud.service.v1.Service/ReadjustQuota", false},
		{"/google.cloud.service.v1.Service/GetterMutation", false},
		{"/google.cloud.service.v1.Service/GETCluster", false},
		{"/google.cloud.service.v1.Service/Get2Item", false},
		{"/google.cloud.service.v1.Service/GetCluster!", false},
		{"/google.cloud..v1.Service/GetCluster", false},
		{"google.cloud.service.v1.Service/GetCluster", false},
		{"/google.cloud.service.v1.Service/", false},
		{"//GetCluster", false},
		{"/a/b/GetCluster", false},
		{"/google.cloud.service.v1.Service/Get..Cluster", false},
		{"", false},
	}

	for _, tc := range tests {
		t.Run(tc.method, func(t *testing.T) {
			if got := checkGCPGRPCMethodIsAllowed(tc.method); got != tc.allowed {
				t.Errorf("checkGCPGRPCMethodIsAllowed(%q) = %v, want %v", tc.method, got, tc.allowed)
			}
		})
	}
}

func TestInterceptingGCPClient_GRPCUnaryAndStreamSafety(t *testing.T) {
	rec := NewGCPCallRecorder()
	c := newInterceptingGCPClient(nil, nil, 0, 0)
	c.SetCallRecorder(rec)

	unary := c.GRPCUnaryClientInterceptor()
	stream := c.GRPCStreamClientInterceptor()

	var invokerCalls atomic.Int32
	fakeInvoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		invokerCalls.Add(1)
		if cl, ok := reply.(*adminpb.Cluster); ok {
			cl.Name = "projects/test-proj/instances/inst/clusters/cl"
			cl.ServeNodes = 3
		}
		return nil
	}

	// 0. Default allowGRPCReads == false preserves cluster-mode PreviewInstance backward compatibility:
	// ALL gRPC unary calls (even Get*) return "GRPC method blocked by InterceptingGCPClient" without
	// invoking downstream or polluting callRecorder.
	for _, method := range []string{
		"/google.bigtable.admin.v2.BigtableInstanceAdmin/GetCluster",
		"/google.bigtable.admin.v2.BigtableInstanceAdmin/PartialUpdateCluster",
	} {
		err := unary(
			context.Background(),
			method,
			&adminpb.GetClusterRequest{Name: "projects/test-proj/instances/inst/clusters/cl"},
			&adminpb.Cluster{},
			nil,
			fakeInvoker,
		)
		if invokerCalls.Load() != 0 {
			t.Fatalf("expected 0 invoker calls when allowGRPCReads=false for %s, got %d", method, invokerCalls.Load())
		}
		if err == nil || err.Error() != "GRPC method blocked by InterceptingGCPClient" {
			t.Fatalf("expected legacy blocked gRPC error for %s when allowGRPCReads=false, got: %v", method, err)
		}
		if !IsBlockedError(err) {
			t.Fatalf("expected IsBlockedError(true) for legacy blocked gRPC error: %v", err)
		}
		if len(rec.Reads()) != 0 || len(rec.BlockedWrites()) != 0 {
			t.Fatalf("expected empty callRecorder when allowGRPCReads=false, got reads=%d blocked=%d", len(rec.Reads()), len(rec.BlockedWrites()))
		}
	}

	// Enable read-only gRPC forwarding (local-manifest adoption mode).
	c.SetAllowGRPCReads(true)

	// 1. Allowed read RPC invokes downstream and captures request/response protojson.
	reply := &adminpb.Cluster{}
	err := unary(
		context.Background(),
		"/google.bigtable.admin.v2.BigtableInstanceAdmin/GetCluster",
		&adminpb.GetClusterRequest{Name: "projects/test-proj/instances/inst/clusters/cl"},
		reply,
		nil,
		fakeInvoker,
	)
	if err != nil {
		t.Fatalf("allowed GetCluster failed: %v", err)
	}
	if invokerCalls.Load() != 1 {
		t.Fatalf("expected 1 invoker call for allowed read, got %d", invokerCalls.Load())
	}
	if len(rec.Reads()) != 1 || rec.Reads()[0].Protocol != "grpc" || rec.Reads()[0].StatusCode != http.StatusOK || !strings.Contains(rec.Reads()[0].Body, "serveNodes") {
		t.Errorf("unexpected gRPC captured read: %+v", rec.Reads())
	}

	// 2. Allowed read RPC returning NotFound records StatusCode 404 & codes.NotFound.
	notFoundInvoker := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		return status.Error(codes.NotFound, "cluster not found")
	}
	err = unary(
		context.Background(),
		"/google.bigtable.admin.v2.BigtableInstanceAdmin/GetCluster",
		&adminpb.GetClusterRequest{Name: "projects/test-proj/instances/inst/clusters/missing"},
		&adminpb.Cluster{},
		nil,
		notFoundInvoker,
	)
	if status.Code(err) != codes.NotFound {
		t.Fatalf("expected NotFound error, got: %v", err)
	}
	if len(rec.Reads()) != 2 || rec.Reads()[1].StatusCode != http.StatusNotFound || rec.Reads()[1].GRPCCode != codes.NotFound {
		t.Errorf("unexpected NotFound captured read: %+v", rec.Reads()[1])
	}

	// 3. Mutating gRPC unary RPCs MUST NEVER call invoker and MUST capture protojson + FieldMask!
	mutatingReq := &adminpb.PartialUpdateClusterRequest{
		Cluster: &adminpb.Cluster{
			Name:       "projects/test-proj/instances/inst/clusters/cl",
			ServeNodes: 5,
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"serve_nodes"}},
	}
	invokerBefore := invokerCalls.Load()
	err = unary(
		context.Background(),
		"/google.bigtable.admin.v2.BigtableInstanceAdmin/PartialUpdateCluster",
		mutatingReq,
		&adminpb.Cluster{},
		nil,
		fakeInvoker,
	)
	if invokerCalls.Load() != invokerBefore {
		t.Fatalf("read-only violation: invoker was called for mutating gRPC PartialUpdateCluster")
	}
	blocked, ok := ExtractBlockedGCPError(err)
	if !ok {
		t.Fatalf("expected BlockedGCPError for PartialUpdateCluster, got: %v", err)
	}
	if blocked.Method != "GRPC" || blocked.URL != "/google.bigtable.admin.v2.BigtableInstanceAdmin/PartialUpdateCluster" {
		t.Errorf("unexpected blocked error metadata: %+v", blocked)
	}
	if len(blocked.UpdateMask) != 1 || blocked.UpdateMask[0] != "serve_nodes" {
		t.Errorf("expected extracted UpdateMask [serve_nodes], got %v", blocked.UpdateMask)
	}
	if !strings.Contains(blocked.Body, `"serveNodes": 5`) {
		t.Errorf("expected protojson body to contain serveNodes: 5, got: %s", blocked.Body)
	}

	// 4. Composite mutating ReadModifyWriteRow and unknown gRPC unary RPC are denied by default and NEVER call invoker.
	err = unary(
		context.Background(),
		"/google.bigtable.v2.Bigtable/ReadModifyWriteRow",
		nil,
		nil,
		nil,
		fakeInvoker,
	)
	if invokerCalls.Load() != invokerBefore {
		t.Fatalf("read-only violation: invoker was called for ReadModifyWriteRow")
	}
	if _, ok := ExtractBlockedGCPError(err); !ok {
		t.Fatalf("expected BlockedGCPError for ReadModifyWriteRow, got: %v", err)
	}

	err = unary(
		context.Background(),
		"/google.cloud.unknown.v1.Service/FooBar",
		nil,
		nil,
		nil,
		fakeInvoker,
	)
	if invokerCalls.Load() != invokerBefore {
		t.Fatalf("read-only violation: invoker was called for unknown gRPC method")
	}
	if !IsBlockedError(err) {
		t.Fatalf("expected unknown gRPC method to be blocked, got: %v", err)
	}

	// 5. ALL gRPC streaming RPCs are unconditionally blocked before streamer is ever called.
	var streamerCalled atomic.Bool
	fakeStreamer := func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, opts ...grpc.CallOption) (grpc.ClientStream, error) {
		streamerCalled.Store(true)
		return nil, errors.New("should never be reached")
	}
	_, err = stream(context.Background(), &grpc.StreamDesc{}, nil, "/google.bigtable.v2.Bigtable/ReadRows", fakeStreamer)
	if streamerCalled.Load() {
		t.Fatalf("read-only violation: streamer was called for gRPC stream RPC")
	}
	blockedStream, ok := ExtractBlockedGCPError(err)
	if !ok || blockedStream.Method != "GRPC_STREAM" {
		t.Fatalf("expected BlockedGCPError with Method=GRPC_STREAM, got %v (ok=%v)", err, ok)
	}
	if len(rec.BlockedWrites()) != 4 {
		t.Errorf("expected 4 recorded blocked gRPC writes, got %d", len(rec.BlockedWrites()))
	}
}
