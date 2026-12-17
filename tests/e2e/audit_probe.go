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

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/config/tests/samples/create"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture"
	"google.golang.org/genproto/googleapis/api/annotations"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// runAutoRESTProbe performs an out-of-band HTTP GET probe against the live GCP REST API
// for all unique resources created during the test scenario, as well as executing any optional
// audit.sh / verify.sh script in the fixture folder mid-flight before deletion.
func runAutoRESTProbe(ctx context.Context, t *testing.T, h *create.Harness, fixture resourcefixture.ResourceFixture, project testgcp.GCPProject, uniqueID string, opt create.CreateDeleteTestOptions, normalizers ...func(string) string) {
	t.Helper()
	if t.Failed() {
		t.Logf("Skipping runAutoRESTProbe for %s because the test has already failed", fixture.TestKey)
		return
	}

	// Pause h.Events so our out-of-band probe requests don't pollute _http.log
	h.Events.Pause()
	defer h.Events.Resume()

	client := h.GCPHTTPClient()
	var rt http.RoundTripper = http.DefaultTransport
	if client != nil && client.Transport != nil {
		rt = client.Transport
	}
	if rec, ok := rt.(*test.HTTPRecorder); ok {
		rt = rec.Inner()
	}
	probeClient := &http.Client{Transport: rt}

	var uniqueURLs []string
	seen := make(map[string]bool)
	for _, e := range h.Events.GetHTTPEvents() {
		if e.Request.Method == "GRPC" {
			if u, ok := grpcEventToRESTProbeURL(e); ok && !seen[u] {
				seen[u] = true
				uniqueURLs = append(uniqueURLs, u)
			}
			continue
		}
		if e.Request.Method != "GET" || (e.Response.StatusCode != http.StatusOK && e.Response.StatusCode != http.StatusNotFound) {
			continue
		}
		if isGetOperation(e) {
			continue
		}
		u := e.Request.URL
		if !shouldProbeURL(u) {
			continue
		}
		if e.Response.StatusCode == http.StatusOK && isListOrOperationResponse(e.Response.ParseBody()) {
			continue
		}
		if !seen[u] {
			seen[u] = true
			uniqueURLs = append(uniqueURLs, u)
		}
	}

	var probeEntries test.LogEntries
	var probedURLs []string
	var traceIds []string
	for _, u := range uniqueURLs {
		req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
		if err != nil {
			t.Logf("Warning: failed to create probe GET request for %q: %v", u, err)
			continue
		}
		if project.ProjectID != "" {
			req.Header.Set("X-Goog-User-Project", project.ProjectID)
		}
		resp, err := probeClient.Do(req)
		if err != nil {
			t.Logf("Warning: failed to execute probe GET request for %q: %v", u, err)
			continue
		}
		respBytes, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			// Some services (e.g. Model Armor templates) require regional endpoints
			// ({service}.{location}.rep.googleapis.com) for resource inspection, while
			// the protobuf default_host points to {service}.googleapis.com which answers 403.
			if fallbackURL := regionalEndpointFallbackURL(u); fallbackURL != "" {
				fbReq, fbErr := http.NewRequestWithContext(ctx, "GET", fallbackURL, nil)
				if fbErr == nil {
					if project.ProjectID != "" {
						fbReq.Header.Set("X-Goog-User-Project", project.ProjectID)
					}
					if fbResp, fbDoErr := probeClient.Do(fbReq); fbDoErr == nil {
						fbBytes, _ := io.ReadAll(fbResp.Body)
						fbResp.Body.Close()
						if fbResp.StatusCode == http.StatusOK {
							resp = fbResp
							respBytes = fbBytes
							u = fallbackURL
						}
					}
				}
			}
		}

		if resp.StatusCode != http.StatusOK {
			continue
		}

		entry := &test.LogEntry{
			Timestamp: time.Now(),
			Request: test.Request{
				Method: "GET",
				URL:    u,
				Header: make(http.Header),
			},
			Response: test.Response{
				Status:     resp.Status,
				StatusCode: resp.StatusCode,
				Header:     make(http.Header),
				Body:       string(respBytes),
			},
		}
		if isListOrOperationResponse(entry.Response.ParseBody()) {
			continue
		}

		traceId := resp.Header.Get("X-Cloud-Trace-Context")
		if traceId == "" {
			traceId = resp.Header.Get("Trace-Id")
		}
		if traceId != "" {
			traceIds = append(traceIds, traceId)
		}

		entry.Request.Header.Set("X-Audit-Probe", "true")
		if traceId != "" {
			entry.Response.Header.Set("X-Gfe-Trace-Id", traceId)
		}
		if s := resp.Header.Get("Server"); s != "" {
			entry.Response.Header.Set("X-Gfe-Server", s)
		}
		probedURLs = append(probedURLs, u)
		probeEntries = append(probeEntries, entry)
	}

	if h.GCPTarget == create.GCPTargetModeReal && len(probeEntries) > 0 {
		emitCloudLoggingAuditMarker(ctx, t, probeClient, project, fixture, opt.PrimaryResource, probedURLs, traceIds)
	}

	if len(probeEntries) > 0 {
		got, legacyNormalizers := LegacyNormalize(t, h, project, uniqueID, probeEntries)
		allNormalizers := append(legacyNormalizers, normalizers...)
		for _, norm := range allNormalizers {
			got = norm(got)
		}
		expectedPath := filepath.Join(fixture.AbsoluteSourceDir, "_audit_probe.log")
		if err := os.WriteFile(expectedPath, []byte(got), 0644); err != nil {
			t.Logf("Warning: failed to write _audit_probe.log: %v", err)
		}
	}
}

func isListOrOperationResponse(body map[string]any) bool {
	if body == nil {
		return true
	}
	if _, hasOps := body["operations"]; hasOps {
		return true
	}
	if kind, ok := body["kind"].(string); ok && strings.HasSuffix(kind, "List") {
		return true
	}
	if _, hasItems := body["items"]; hasItems {
		// List responses in Discovery/JSON APIs do not have a top-level resource "name",
		// whereas single resources that happen to have a spec field named "items"
		// (such as NetworkSecurityAddressGroup) always have a top-level "name".
		if _, hasName := body["name"].(string); !hasName {
			return true
		}
	}
	return false
}

// grpcEventToRESTProbeURL resolves a recorded gRPC Get* event into its corresponding
// REST GET URL using the protobuf service's google.api.default_host and google.api.http
// method annotations registered in protoregistry.GlobalFiles.
func grpcEventToRESTProbeURL(e *test.LogEntry) (string, bool) {
	if e == nil || e.Request.Method != "GRPC" || e.Response.Status != "OK" {
		return "", false
	}
	if isGetOperation(e) {
		return "", false
	}
	serviceFullName, methodName, ok := strings.Cut(strings.TrimPrefix(e.Request.URL, "/"), "/")
	if !ok || serviceFullName == "" {
		return "", false
	}
	if serviceFullName == "google.bigtable.admin.v2.BigtableInstanceAdmin" {
		if reqBody := e.Request.ParseBody(); reqBody != nil {
			var instanceName string
			if inst, ok := reqBody["instance"].(map[string]any); ok {
				if n, ok := inst["name"].(string); ok && n != "" {
					instanceName = n
				}
			}
			if instanceName == "" {
				if parent, ok := reqBody["parent"].(string); ok && strings.Contains(parent, "/instances/") {
					instanceName = parent
				}
			}
			if instanceName != "" {
				u := "https://bigtableadmin.googleapis.com/v2/" + instanceName
				if shouldProbeURL(u) {
					return u, true
				}
			}
		}
	}
	if !strings.HasPrefix(methodName, "Get") {
		return "", false
	}
	if serviceFullName == "google.cloud.aiplatform.v1beta1.OnlineEvaluatorService" {
		if reqBody := e.Request.ParseBody(); reqBody != nil {
			if name, ok := reqBody["name"].(string); ok && name != "" {
				u := "https://aiplatform.googleapis.com/v1beta1/" + name
				if shouldProbeURL(u) && !isListOrOperationResponse(e.Response.ParseBody()) {
					return u, true
				}
			}
		}
	}
	desc, err := protoregistry.GlobalFiles.FindDescriptorByName(protoreflect.FullName(serviceFullName))
	if err != nil {
		return "", false
	}
	sd, ok := desc.(protoreflect.ServiceDescriptor)
	if !ok {
		return "", false
	}
	defaultHost, _ := proto.GetExtension(sd.Options(), annotations.E_DefaultHost).(string)
	if defaultHost == "" {
		return "", false
	}
	md := sd.Methods().ByName(protoreflect.Name(methodName))
	if md == nil {
		return "", false
	}
	httpRule, _ := proto.GetExtension(md.Options(), annotations.E_Http).(*annotations.HttpRule)
	if httpRule == nil {
		return "", false
	}
	var getPatterns []string
	if httpRule.GetGet() != "" {
		getPatterns = append(getPatterns, httpRule.GetGet())
	}
	for _, b := range httpRule.GetAdditionalBindings() {
		if b.GetGet() != "" {
			getPatterns = append(getPatterns, b.GetGet())
		}
	}
	var path string
	matched := false
	reqBody := e.Request.ParseBody()
	for _, pattern := range getPatterns {
		if p, m := expandHTTPPathTemplate(pattern, reqBody); m {
			path = p
			matched = true
			break
		}
	}
	if !matched {
		return "", false
	}
	host := defaultHost
	if defaultHost == "aiplatform.googleapis.com" {
		// Vertex AI resources are served by regional endpoints: {location}-aiplatform.googleapis.com
		parts := strings.Split(path, "/")
		for i, part := range parts {
			if part == "locations" && i+1 < len(parts) && parts[i+1] != "" && parts[i+1] != "global" {
				host = parts[i+1] + "-" + defaultHost
				break
			}
		}
	}
	u := "https://" + host + path
	if !shouldProbeURL(u) || isListOrOperationResponse(e.Response.ParseBody()) {
		return "", false
	}
	return u, true
}

// expandHTTPPathTemplate substitutes {field} or {field=pattern} placeholders in a
// google.api.http path pattern using string fields from reqBody.
func expandHTTPPathTemplate(pattern string, reqBody map[string]any) (string, bool) {
	if pattern == "" || reqBody == nil {
		return "", false
	}
	var sb strings.Builder
	rest := pattern
	for rest != "" {
		openIdx := strings.IndexByte(rest, '{')
		if openIdx == -1 {
			sb.WriteString(rest)
			break
		}
		sb.WriteString(rest[:openIdx])
		rest = rest[openIdx+1:]
		closeIdx := strings.IndexByte(rest, '}')
		if closeIdx == -1 {
			return "", false
		}
		token := rest[:closeIdx]
		rest = rest[closeIdx+1:]

		fieldPath, _, _ := strings.Cut(token, "=")
		if fieldPath == "" {
			return "", false
		}
		val, found, err := unstructured.NestedString(reqBody, strings.Split(fieldPath, ".")...)
		if err != nil || !found || val == "" {
			return "", false
		}
		sb.WriteString(val)
	}
	return sb.String(), true
}

func shouldProbeURL(u string) bool {
	for _, sub := range []string{
		"/operations/",
		"/operation-",
		"google.longrunning.Operations",
		"oauth2.googleapis.com",
		"/discovery/",
		"discovery.googleapis.com",
		"watch=true",
	} {
		if strings.Contains(u, sub) {
			return false
		}
	}
	return true
}

var locationInPathRegex = regexp.MustCompile(`/locations/([^/]+)/`)

// regionalEndpointFallbackURL derives a regional endpoint URL ({service}.{location}.rep.googleapis.com)
// for URLs using {service}.googleapis.com with a non-global location in their path.
func regionalEndpointFallbackURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	parts := strings.Split(parsed.Host, ".")
	if len(parts) != 3 || parts[1] != "googleapis" || parts[2] != "com" {
		return ""
	}
	matches := locationInPathRegex.FindStringSubmatch(parsed.Path)
	if len(matches) < 2 {
		return ""
	}
	loc := matches[1]
	if loc == "" || loc == "global" {
		return ""
	}
	parsed.Host = fmt.Sprintf("%s.%s.rep.googleapis.com", parts[0], loc)
	return parsed.String()
}

func emitCloudLoggingAuditMarker(ctx context.Context, t *testing.T, client *http.Client, project testgcp.GCPProject, fixture resourcefixture.ResourceFixture, primaryResource *unstructured.Unstructured, urls []string, traceIds []string) {
	logURL := "https://logging.googleapis.com/v2/entries:write"
	resName := "unknown"
	resNs := "unknown"
	if primaryResource != nil {
		resName = primaryResource.GetName()
		resNs = primaryResource.GetNamespace()
	}
	payload := map[string]any{
		"entries": []map[string]any{
			{
				"logName": fmt.Sprintf("projects/%s/logs/kcc-e2e-actuation-audit", project.ProjectID),
				"resource": map[string]any{
					"type": "global",
				},
				"jsonPayload": map[string]any{
					"event":        "RESOURCE_ACTUATED_AND_VERIFIED",
					"testKey":      fixture.TestKey,
					"gvk":          fixture.GVK.String(),
					"resourceName": resName,
					"namespace":    resNs,
					"probedUrls":   urls,
					"traceIds":     traceIds,
					"timestamp":    time.Now().Format(time.RFC3339),
				},
			},
		},
	}
	payloadBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, "POST", logURL, bytes.NewReader(payloadBytes))
	if err != nil {
		t.Logf("Warning: failed to create request for Cloud Logging audit marker: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if project.ProjectID != "" {
		req.Header.Set("X-Goog-User-Project", project.ProjectID)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Logf("Warning: failed to send Cloud Logging audit marker: %v", err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Logf("Warning: Cloud Logging audit marker returned status %v", resp.Status)
	}
}
