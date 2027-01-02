// Copyright 2024 Google LLC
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
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/version"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/klog/v2"
)

type Normalizer struct {
	uniqueID string
	project  testgcp.GCPProject

	*Replacements
}

func NewNormalizer(uniqueID string, project testgcp.GCPProject) *Normalizer {
	replacements := NewReplacements()
	return &Normalizer{
		uniqueID:     uniqueID,
		project:      project,
		Replacements: replacements,
	}
}

// RemoveExtraEvents removes events that are not as relevant to our golden logs
// In particular, we remove repeated GET requests and LRO polling operations (and things that look like LROs)
func RemoveExtraEvents(events test.LogEntries) test.LogEntries {
	// Remove repeated GET requests (after normalization)
	var previous *test.LogEntry
	// grpcGetMethodRegex matches GRPC methods that are the equivalent of an HTTP GET,
	// e.g. /google.cloud.dataplex.v1.CatalogService/GetEntryGroup or /google.longrunning.Operations/GetOperation
	var grpcGetMethodRegex = regexp.MustCompile(`^/[\w.]+/Get[A-Z]\w*$`)
	events = events.KeepIf(func(e *test.LogEntry) bool {
		// isGet checks if this is a GET request, or a GRPC equivalent
		isGet := func(r test.Request) bool {
			if r.Method == "GET" {
				return true
			}
			if r.Method == "GRPC" && grpcGetMethodRegex.MatchString(r.URL) {
				return true
			}
			return false
		}
		keep := true
		if isGet(e.Request) && previous != nil {
			// For GRPC, the URL is only the method name, so we also compare the request body
			// (which identifies the resource being fetched).
			if isGet(previous.Request) && previous.Request.URL == e.Request.URL && previous.Request.Body == e.Request.Body {
				if previous.Response.Status == e.Response.Status {
					if previous.Response.Body == e.Response.Body {
						keep = false
					}
				}
			}
		}
		previous = e
		return keep
	})

	// Remove operation polling requests (ones where the operation is not ready)
	events = events.KeepIf(func(e *test.LogEntry) bool {
		if !isGetOperation(e) {
			return true
		}
		responseBody := e.Response.ParseBody()
		if responseBody == nil {
			return true
		}
		if done, _, _ := unstructured.NestedBool(responseBody, "done"); done {
			return true
		}
		// compute operations return status==DONE
		if status, _, _ := unstructured.NestedString(responseBody, "status"); status == "DONE" {
			return true
		}
		// remove if not done - and done can be omitted when false
		return false
	})

	// Remove dataflow operation polling requests (ones where the job is PENDING or QUEUED)
	events = events.KeepIf(func(e *test.LogEntry) bool {
		if !strings.HasPrefix(e.Request.URL, "https://dataflow.googleapis.com/v1b3/") {
			return true
		}
		responseBody := e.Response.ParseBody()
		if responseBody == nil {
			return true
		}
		currentState, _, _ := unstructured.NestedString(responseBody, "currentState")
		switch currentState {
		case "JOB_STATE_PENDING", "JOB_STATE_QUEUED":
			return false
		}
		// Also handle when we're encoding enums as integers
		currentStateEnum, _, _ := unstructured.NestedInt64(responseBody, "currentState")
		switch currentStateEnum {
		case 9 /* JOB_STATE_PENDING */, 11 /* JOB_STATE_QUEUED */ :
			return false
		}
		return true
	})

	// Remove retried DeleteWorkload requests while child resources are being deleted
	events = events.KeepIf(func(e *test.LogEntry) bool {
		if e.Request.Method == "DELETE" && strings.Contains(e.Request.URL, "assuredworkloads.googleapis.com") {
			if e.Response.StatusCode == 400 && strings.Contains(e.Response.Body, "contains projects or other resources that are not deleted") {
				return false
			}
		}
		return true
	})

	return events
}

// RewriteUserAgent removes volatile values from the user agent:
// it replaces the version with ${kccVersion}.
func RewriteUserAgent(events test.LogEntries) test.LogEntries {
	// Remove operation polling requests (ones where the operation is not ready)
	for _, event := range events {
		userAgent := event.Request.Header.Get("User-Agent")
		if userAgent != "" {
			currentVersion := version.GetVersion()
			userAgent = strings.ReplaceAll(userAgent, currentVersion, "${kccVersion}")
			event.Request.Header.Set("User-Agent", userAgent)
		}
	}

	return events
}

func (x *Normalizer) Render(events test.LogEntries) string {

	// Replace any dynamic IDs that appear in URLs
	for _, event := range events {
		url := event.Request.URL
		for k, v := range x.PathIDs {
			url = strings.ReplaceAll(url, "/"+k, "/"+v)
		}
		event.Request.URL = url
	}

	events = RemoveExtraEvents(events)

	jsonMutators := []test.JSONMutator{}
	addReplacement := func(path string, newValue string) {
		tokens := strings.Split(path, ".")
		jsonMutators = append(jsonMutators, func(url string, obj map[string]any) {
			_, found, _ := unstructured.NestedString(obj, tokens...)
			if found {
				if err := unstructured.SetNestedField(obj, newValue, tokens...); err != nil {
					klog.Fatalf("error setting field: %v", err)
				}
			}
		})
	}

	addSetStringReplacement := func(path string, newValue string) {
		jsonMutators = append(jsonMutators, func(url string, obj map[string]any) {
			if err := setStringAtPath(obj, path, newValue); err != nil {
				klog.Fatalf("error from setStringAtPath(%+v): %v", obj, err)
			}
		})
	}

	addReplacement("id", "000000000000000000000")
	addReplacement("uniqueId", "111111111111111111111")
	addReplacement("oauth2ClientId", "888888888888888888888")
	addReplacement("response.oauth2ClientId", "888888888888888888888")

	addReplacement("etag", "abcdef0123A=")
	addReplacement("serviceAccount.etag", "abcdef0123A=")
	addReplacement("response.etag", "abcdef0123A=")

	addReplacement("createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("sourceSecretCreateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.sourceSecretCreateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("creationTimestamp", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.genericMetadata.createTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".monitoredProjects[].createTime", "2024-04-01T12:34:56.123456Z")

	addReplacement("lastUpdateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.genericMetadata.updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("nextRotationTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.nextRotationTime", "2024-04-01T12:34:56.123456Z")

	// Specific to GCS
	addReplacement("autoclass.toggleTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("autoclass.terminalStorageClassUpdateTime", "2024-04-01T12:34:56.123456Z")

	// Specific to datacatalog
	addReplacement("dataCatalogTimestamps.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("dataCatalogTimestamps.updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("sourceSystemTimestamps.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("sourceSystemTimestamps.updateTime", "2024-04-01T12:34:56.123456Z")

	// Specific to cloudbuild
	addReplacement("metadata.completeTime", "2024-04-01T12:34:56.123456Z")

	// Specific to apikeys
	addReplacement("keyString", "${keyString}")
	addReplacement("response.keyString", "${keyString}")

	// Specific to spanner
	addReplacement("metadata.startTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.endTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.instance.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.instance.updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.instancePartition.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("metadata.instancePartition.updateTime", "2024-04-01T12:34:56.123456Z")

	// Specific to vertexai
	addReplacement("blobStoragePathPrefix", "cloud-ai-platform-00000000-1111-2222-3333-444444444444")
	addReplacement("response.blobStoragePathPrefix", "cloud-ai-platform-00000000-1111-2222-3333-444444444444")
	addReplacement("versionCreateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("versionUpdateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.versionCreateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.versionUpdateTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".versionCreateTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".versionUpdateTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".response.versionCreateTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".response.versionUpdateTime", "2024-04-01T12:34:56.123456Z")

	// Specific to Dialogflow
	addReplacement("completeTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.completeTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("initialGenerator.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("initialGenerator.updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.initialGenerator.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.initialGenerator.updateTime", "2024-04-01T12:34:56.123456Z")

	// Specific to Sql
	addReplacement("serverCaCert.cert", "-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n")
	addReplacement("serverCaCert.commonName", "common-name")
	addReplacement("serverCaCert.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("serverCaCert.expirationTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("serverCaCert.sha1Fingerprint", "12345678")
	addReplacement("serviceAccountEmailAddress", "p${projectNumber}-abcdef@gcp-sa-cloud-sql.iam.gserviceaccount.com")
	addReplacement("settings.backupConfiguration.startTime", "12:00")
	addReplacement("settings.settingsVersion", "123")

	// Specific to Dataproc Metastore
	addReplacement("hiveMetastoreConfig.configOverrides.hive.metastore.warehouse.dir", "gs://gcs-bucket-${uniqueId}/hive-warehouse")
	addReplacement("artifactGcsUri", "gs://gcs-bucket-${uniqueId}")
	addReplacement("response.artifactGcsUri", "gs://gcs-bucket-${uniqueId}")
	addReplacement("endpointUri", "thrift://mock-endpoint:9083")
	addReplacement("response.endpointUri", "thrift://mock-endpoint:9083")
	addReplacement("serviceRevision.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("serviceRevision.updateTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.serviceRevision.createTime", "2024-04-01T12:34:56.123456Z")
	addReplacement("response.serviceRevision.updateTime", "2024-04-01T12:34:56.123456Z")

	// Specific to LicenseManager
	addSetStringReplacement(".currentBillingInfo.startTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".nextBillingInfo.startTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".response.currentBillingInfo.startTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".response.nextBillingInfo.startTime", "2024-04-01T12:34:56.123456Z")

	// Specific to Memorystore
	addSetStringReplacement(".authTokens[].createTime", "2024-04-01T12:34:56.123456Z")
	addSetStringReplacement(".authTokens[].token", "00000000-0000-0000-0000-000000000001")

	jsonMutators = append(jsonMutators, func(requestURL string, obj map[string]any) {
		if strings.Contains(requestURL, "memorystore.googleapis.com") && strings.Contains(requestURL, "/authTokens") {
			if _, found := obj["token"]; found {
				obj["token"] = "00000000-0000-0000-0000-000000000001"
			}
		}
	})

	// Replace any empty values in LROs; this is surprisingly difficult to fix in mockgcp
	//
	//     "response": {
	// 	-    "@type": "type.googleapis.com/google.protobuf.Empty"
	// 	+    "@type": "type.googleapis.com/google.protobuf.Empty",
	// 	+    "value": {}
	// 	   }
	jsonMutators = append(jsonMutators, func(requestURL string, obj map[string]any) {
		for _, field := range []string{"response", "metadata"} {
			if m, ok := obj[field].(map[string]any); ok {
				if m["@type"] == "type.googleapis.com/google.protobuf.Empty" {
					if valueMap, ok := m["value"].(map[string]any); ok && len(valueMap) == 0 {
						delete(m, "value")
					}
				}
			}
		}
	})
	jsonMutators = append(jsonMutators, func(requestURL string, obj map[string]any) {
		if !strings.Contains(requestURL, "/dnsAuthorizations") {
			return
		}
		if record, found, _ := unstructured.NestedMap(obj, "dnsResourceRecord"); found {
			if data, found, _ := unstructured.NestedString(record, "data"); found {
				if strings.HasSuffix(data, "authorize.certificatemanager.goog.") {
					record["data"] = "dns-resource-record-data-placeholder"
					if err := unstructured.SetNestedMap(obj, record, "dnsResourceRecord"); err != nil {
						klog.Warningf("failed to set dnsResourceRecord: %v", err)
					}
				}
			}
			if name, found, _ := unstructured.NestedString(record, "name"); found {
				if strings.HasPrefix(name, "_acme-challenge") {
					record["name"] = fmt.Sprintf("_acme-challenge.%s.hashicorptest.com.", x.uniqueID)
					if err := unstructured.SetNestedMap(obj, record, "dnsResourceRecord"); err != nil {
						klog.Warningf("failed to set dnsResourceRecord: %v", err)
					}
				}
			}
		}
		if response, found, _ := unstructured.NestedMap(obj, "response"); found {
			if record, found, _ := unstructured.NestedMap(response, "dnsResourceRecord"); found {
				if data, found, _ := unstructured.NestedString(record, "data"); found {
					if strings.HasSuffix(data, "authorize.certificatemanager.goog.") {
						record["data"] = "dns-resource-record-data-placeholder"
						if err := unstructured.SetNestedMap(response, record, "dnsResourceRecord"); err != nil {
							klog.Warningf("failed to set dnsResourceRecord on response: %v", err)
						}
						if err := unstructured.SetNestedMap(obj, response, "response"); err != nil {
							klog.Warningf("failed to set response: %v", err)
						}
					}
				}
				if name, found, _ := unstructured.NestedString(record, "name"); found {
					if strings.HasPrefix(name, "_acme-challenge") {
						record["name"] = fmt.Sprintf("_acme-challenge.%s.hashicorptest.com.", x.uniqueID)
						if err := unstructured.SetNestedMap(response, record, "dnsResourceRecord"); err != nil {
							klog.Warningf("failed to set dnsResourceRecord on response: %v", err)
						}
						if err := unstructured.SetNestedMap(obj, response, "response"); err != nil {
							klog.Warningf("failed to set response: %v", err)
						}
					}
				}
			}
		}
	})

	events.PrettifyJSON(jsonMutators...)

	// Remove headers that just aren't very relevant to testing
	// Remove headers in request.
	events.RemoveHTTPRequestHeader("X-Goog-Api-Client")
	events.RemoveHTTPRequestHeader("X-Goog-Api-Version")
	// Remove headers in response.
	events.RemoveHTTPResponseHeader("Date")
	events.RemoveHTTPResponseHeader("Alt-Svc")
	events.RemoveHTTPResponseHeader("Server-Timing")
	events.RemoveHTTPResponseHeader("Expires")
	events.RemoveHTTPResponseHeader("X-Goog-Gcs-Base-Ts")

	// Pre-normalize headers using ApplyReplacements
	for _, event := range events {
		for k, values := range event.Request.Header {
			for i, v := range values {
				values[i] = x.ApplyReplacements(v)
			}
			event.Request.Header[k] = values
		}
	}

	got := events.FormatHTTP()

	var replacements []replacement
	var addRepl func(string, string)
	addRepl = func(find string, replace string) {
		if find == "" {
			return
		}
		var qEscaped string
		var pEscaped string
		replacements = append(replacements, replacement{find: find, replace: replace})
		qEscaped = url.QueryEscape(find)
		if qEscaped != find {
			replacements = append(replacements, replacement{find: qEscaped, replace: replace})
		}
		pEscaped = url.PathEscape(find)
		if pEscaped != find {
			replacements = append(replacements, replacement{find: pEscaped, replace: replace})
		}
	}

	addRepl(x.uniqueID, "${uniqueId}")
	addRepl(x.project.ProjectID, "${projectId}")
	addRepl(fmt.Sprintf("%d", x.project.ProjectNumber), "${projectNumber}")
	for k, v := range x.PathIDs {
		addRepl(k, v)
	}
	for k := range x.OperationIDs {
		addRepl(k, "${operationID}")
	}

	// Apply longest replacements first
	sort.Slice(replacements, func(i, j int) bool {
		if len(replacements[i].find) != len(replacements[j].find) {
			return len(replacements[i].find) > len(replacements[j].find)
		}
		return replacements[i].find < replacements[j].find
	})

	for _, r := range replacements {
		got = strings.ReplaceAll(got, r.find, r.replace)
	}

	return got
}

func (x *Normalizer) ApplyReplacements(s string) string {
	var replacements []replacement
	var addRepl = func(find string, replace string) {
		if find == "" {
			return
		}
		replacements = append(replacements, replacement{find: find, replace: replace})
		if qEscaped := url.QueryEscape(find); qEscaped != find {
			replacements = append(replacements, replacement{find: qEscaped, replace: replace})
		}
		if pEscaped := url.PathEscape(find); pEscaped != find {
			replacements = append(replacements, replacement{find: pEscaped, replace: replace})
		}
	}
	addRepl(x.uniqueID, "${uniqueId}")
	addRepl(x.project.ProjectID, "${projectId}")
	addRepl(fmt.Sprintf("%d", x.project.ProjectNumber), "${projectNumber}")
	for k, v := range x.PathIDs {
		addRepl(k, v)
	}
	for k := range x.OperationIDs {
		addRepl(k, "${operationID}")
	}

	// Apply longest replacements first
	sort.Slice(replacements, func(i, j int) bool {
		if len(replacements[i].find) != len(replacements[j].find) {
			return len(replacements[i].find) > len(replacements[j].find)
		}
		return replacements[i].find < replacements[j].find
	})

	for _, r := range replacements {
		s = strings.ReplaceAll(s, r.find, r.replace)
	}
	return s
}

func (x *Normalizer) Preprocess(events []*test.LogEntry) {
	events = RewriteUserAgent(events)

	// Find "easy" operations and resources by looking for fully-qualified methods
	for _, event := range events {
		u := event.Request.URL
		if index := strings.Index(u, "?"); index != -1 {
			u = u[:index]
		}
		x.ExtractIDsFromLinks(u)
	}

	for _, event := range events {
		id := ""
		body := event.Response.ParseBody()
		if body == nil {
			continue
		}
		val, ok := body["name"]
		if ok {
			s := val.(string)
			x.ExtractIDsFromLinks(s)

			// Also check for operations
			tokens := strings.Split(s, "/")
			// operation name format: operations/{operationId}
			if len(tokens) == 2 && tokens[0] == "operations" {
				id = strings.TrimPrefix(s, "operations/")
			}
			// operation name format: operations/build/{projectId}/{operationId}
			if len(tokens) == 4 && tokens[0] == "operations" && tokens[1] == "build" {
				id = tokens[3]
			}
			// operation name format: {prefix}/operations/{operationId}
			if len(tokens) > 2 && tokens[len(tokens)-2] == "operations" {
				id = tokens[len(tokens)-1]
			}
			// operation name format: operation-{operationId} or org-{organizationId}-{operationId}
			if len(tokens) == 1 && (strings.HasPrefix(tokens[0], "operation") || strings.HasPrefix(tokens[0], "org-")) {
				id = s
			}
		}
		if id != "" {
			// Avoid marking some well-known values that are never operationIDs
			switch id {
			case "projects":
				// Bigtable uses an unusual operation path: "operations/projects/${projectId}/instances/test-instance-${uniqueId}/locations/us-central1-b/operations/${operationID}"
			case "accessPolicies":
				// Access Context Manager uses an unusual operation path: "operations/accessPolicies/${accessPolicyId}/delete/${operationID}"
			case "build":
				// Cloud Build uses "operations/build/{project}/{id}"
			default:
				x.OperationIDs[id] = true
			}
		}
	}

	// Replace any operation IDs that appear in URLs
	for _, event := range events {
		u := event.Request.URL
		for operationID := range x.OperationIDs {
			u = strings.ReplaceAll(u, operationID, "${operationID}")
		}
		event.Request.URL = u
	}

	for _, event := range events {
		if !isGetOperation(event) {
			continue
		}
		responseBody := event.Response.ParseBody()
		if responseBody == nil {
			continue
		}
		name, _, _ := unstructured.NestedString(responseBody, "response", "name")
		if strings.HasPrefix(name, "tagKeys/") {
			x.PathIDs[name] = "tagKeys/${tagKeyID}"
		}
	}

	// TODO: Remove this, it should now be done in normalize in mockcompute
	// Extract resource IDs / numbers from compute operations.
	// The number / id is in the targetID field, we infer the type from the targetLink field.
	for _, event := range events {
		if !isGetOperation(event) {
			continue
		}
		body := event.Response.ParseBody()
		if body == nil {
			continue
		}
		targetLink, _, _ := unstructured.NestedString(body, "targetLink")
		targetId, _, _ := unstructured.NestedString(body, "targetId")
		if targetLink != "" && targetId != "" {
			u, _ := ParseGCPLink(targetLink)
			if u != nil {
				kind := u.PathItems[len(u.PathItems)-1].Resource

				placeholder := x.placeholderForGCPResource(kind, targetId)
				if placeholder != "" {
					// We _should_ differentiate between ID and number.
					// But this causes too many diffs right now.
					// if isNumber(targetId) {
					// 	x.PathIDs[targetId] = strings.Replace(placeholder, "ID", "Number", 1)
					// } else {
					// 	x.PathIDs[targetId] = placeholder
					// }
					x.PathIDs[targetId] = placeholder
				}
			}
		}
	}
}

// ReplaceString is a normalization function that replaces a string, useful for e.g. project IDs.
func ReplaceString(from, to string) func(string) string {
	return func(s string) string {
		return strings.ReplaceAll(s, from, to)
	}
}

// IgnoreComments is a normalization function that strips comments.
func IgnoreComments(s string) string {
	preservePhase := os.Getenv("WRITE_GOLDEN_OUTPUT") != ""
	lines := strings.Split(s, "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.HasPrefix(line, "#") {
			if preservePhase && strings.HasPrefix(line, "# Phase:") {
				kept = append(kept, line)
			}
			continue
		}
		kept = append(kept, line)
	}
	s = strings.Join(kept, "\n")
	return strings.TrimSpace(s)
}

func IgnoreAnnotations(annotations map[string]struct{}) func(string) string {
	return func(s string) string {
		lines := strings.Split(s, "\n")
		sb := strings.Builder{}
		for _, line := range lines {
			ignore := false
			// todo(acpana): only operate on annotations and actually look up in map
			for anon := range annotations {
				if strings.Contains(line, anon) {
					ignore = true
					break
				}
			}

			if !ignore {
				sb.WriteString(line)
				sb.WriteString("\n")
			}
		}

		return sb.String()
	}
}

// isReadOnlyRequest reports whether a request to GCP only reads. Some reads are not GETs.
func isReadOnlyRequest(event *test.LogEntry) bool {
	switch event.Request.Method {
	case "GET":
		return true
	case "POST":
		return strings.Contains(event.Request.URL, "/listNetworkEndpoints") ||
			strings.Contains(event.Request.URL, "/listPerInstanceConfigs") ||
			strings.Contains(event.Request.URL, "/listInstances") ||
			strings.Contains(event.Request.URL, ":get") ||
			strings.Contains(event.Request.URL, ":search") ||
			strings.Contains(event.Request.URL, "/search")
	case "GRPC":
		return strings.Contains(event.Request.URL, "/Get") || strings.Contains(event.Request.URL, "/List") || strings.Contains(event.Request.URL, "/Search")
	}
	return false
}
