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

package resourcefixture

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/yaml"
)

var mockGCPSkipFixtures = map[string]bool{
	// TODO(https://github.com/GoogleCloudPlatform/k8s-config-connector/issues/12388): Align outdated ComposerEnvironment mock logs with real GCP
	"composer/v1beta1/composerenvironment/composerenvironmentwithkms":         true,
	"composer/v1beta1/composerenvironment/composerenvironmentwithrefs":        true,
	"composer/v1beta1/composerenvironment/composerenvironmentnodeconfig":      true,
	"container/v1beta1/containernodepool/containernodepool-windowsnodeconfig": true,
	// AlloyDB restore continuous backup test relies on pre-existing resources in external project KCC_ALLOYDB_TEST_PROJECT
	"alloydb/v1beta1/alloydbcluster/restorecontinuesbackupalloydbcluster": true,
	// AlloyDB restore backup test relies on AlloyDBBackup which is not supported in MockGCP
	"alloydb/v1beta1/alloydbcluster/restorebackupalloydbcluster": true,
	// monitoringalertpolicy baseline _http.log was recorded without condition names on update; cannot re-record against real GCP until missing documentation.mimeType is resolved (see #17000)
	"monitoring/v1beta1/monitoringalertpolicy/monitoringalertpolicy": true,
	// RunJob baseline _http.log was recorded prior to GCP API returning observedGeneration; cannot re-record without real GCP credentials (see #17000)
	"run/v1beta1/runjob/runjob-gcsvolume":           true,
	"run/v1beta1/runjob/runjob-iamserviceaccount":   true,
	"run/v1beta1/runjob/runjob-kmscryptokey":        true,
	"run/v1beta1/runjob/runjob-labels":              true,
	"run/v1beta1/runjob/runjob-minimal":             true,
	"run/v1beta1/runjob/runjob-nfsvolume":           true,
	"run/v1beta1/runjob/runjob-secretmanagersecret": true,
	"run/v1beta1/runjob/runjob-sql":                 true,
	"run/v1beta1/runjob/runjob-vpcaccess":           true,
	"run/v1beta1/runjob/runjob-with-port":           true,
	// NotebookInstance baseline _http.log was recorded prior to resolving IAMServiceAccountRef (#5709); cannot re-record without real GCP credentials
	"notebooks/v1beta1/notebookinstance/notebooksinstance-full":         true,
	"tags/v1beta1/tagslocationtagbinding/tagslocationtagbinding_runjob": true,
	// TODO: re-record ComputeAddress baseline _http.log against real GCP to capture SetLabels calls once prerequisite fixture dependencies and baseline diffs are resolved
	"compute/v1beta1/computeaddress/globalcomputeaddress":          true,
	"compute/v1beta1/computeaddress/globalcomputeaddress-direct":   true,
	"compute/v1beta1/computeaddress/regionalcomputeaddress":        true,
	"compute/v1beta1/computeaddress/regionalcomputeaddress-direct": true,
	// BigQueryAnalyticsHubListing baseline _http.log was recorded prior to fixing request_access updateMask diff; cannot re-record without real GCP credentials
	"bigqueryanalyticshub/v1beta1/bigqueryanalyticshublisting/bigqueryanalyticshublisting-full": true,
	// BigQueryDataTransferConfig scheduledqueryv2 baseline _http.log was recorded with spurious params diff from reflect.DeepEqual; cannot re-record without real GCP credentials
	"bigquerydatatransfer/v1beta1/bigquerydatatransferconfig/bigquerydatatransferconfig-scheduledqueryv2": true,
	// BigtableLogicalView baseline _http.log was recorded with spurious UpdateLogicalView from reflect.DeepEqual on deletionProtection; cannot re-record without real GCP credentials
	"bigtable/v1alpha1/bigtablelogicalview": true,
	// BigtableAuthorizedView baseline _http.log was recorded prior to fixing mock deletion_protection update; cannot re-record without real GCP credentials
	"bigtable/v1alpha1/bigtableauthorizedview": true,
	// TODO: re-record DialogflowKnowledgeBase baseline _http.log against real GCP without initial GET 404 once real GCP credentials are available
	"dialogflow/v1alpha1/dialogflowknowledgebase/dialogflowknowledgebase-maximal": true,
	"dialogflow/v1alpha1/dialogflowknowledgebase/dialogflowknowledgebase-minimal": true,
	// TODO: re-record DataprocJob baseline _http.log against real GCP to capture DeleteJob once real GCP credentials are available
	"dataproc/v1alpha1/dataprocjob/dataprocjob-minimal": true,
}

var realGCPSkipFixtures = map[string]bool{
	// Resource Manager Tags are org level thus requiring an owned test org.
	"container/v1beta1/containercluster/containercluster-resourcemanagertags-autopilot": true,
	"container/v1beta1/containercluster/containercluster-resourcemanagertags-standard":  true,
	"container/v1beta1/containernodepool/containernodepool-resourcemanagertags":         true,
	// Tags acquire and project tag key tests have environment-dependent real GCP payloads
	"tags/v1beta1/tagstagkey/tagkeyacquire":                            true,
	"tags/v1beta1/tagstagvalue/tagvalueacquire":                        true,
	"tags/v1beta1/tagstagkey/tagkeyprojectautogen":                     true,
	"compute/v1beta1/computeurlmap/globalcomputeurlmapredirect":        true,
	"compute/v1beta1/computeurlmap/globalcomputeurlmapredirect-direct": true,
	// TasksQueue maximal fixture requires an App Engine application which is not provisioned on the test project.
	"cloudtasks/v1alpha1/tasksqueue/tasksqueue-maximal": true,
}

func TestGoldenLogAlignment(t *testing.T) {
	rootDir := "testdata/basic"
	absRootDir, err := filepath.Abs(rootDir)
	if err != nil {
		t.Fatalf("failed to get absolute path for %s: %v", rootDir, err)
	}

	err = filepath.WalkDir(absRootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			createPath := filepath.Join(path, "create.yaml")
			if fileExists(createPath) {
				relPath, _ := filepath.Rel(absRootDir, path)
				if realGCPSkipFixtures[relPath] || mockGCPSkipFixtures[relPath] {
					return nil
				}

				realLogPath := filepath.Join(path, "_http.log")
				mockLogPath := filepath.Join(path, "_http_mock.log")

				if fileExists(realLogPath) && fileExists(mockLogPath) {
					t.Run(relPath, func(t *testing.T) {
						primaryKind, err := getPrimaryKind(createPath)
						if err != nil {
							t.Fatalf("failed to get primary kind for %s: %v", path, err)
						}
						dependenciesPath := filepath.Join(path, "dependencies.yaml")
						depKinds, err := getDependencyKinds(dependenciesPath)
						if err != nil {
							t.Fatalf("failed to get dependency kinds for %s: %v", path, err)
						}
						compareLogs(t, realLogPath, mockLogPath, depKinds, primaryKind)
					})
				}
			}
		}

		return nil
	})

	if err != nil {
		t.Fatalf("error walking directory: %v", err)
	}
}

func TestRealHTTPLogsDoNotContainMockGCP(t *testing.T) {
	rootDir := "testdata/basic"
	absRootDir, err := filepath.Abs(rootDir)
	if err != nil {
		t.Fatalf("failed to get absolute path for %s: %v", rootDir, err)
	}

	err = filepath.WalkDir(absRootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !d.IsDir() && d.Name() == "_http.log" {
			dirPath := filepath.Dir(path)
			relPath, _ := filepath.Rel(absRootDir, dirPath)
			if realGCPSkipFixtures[relPath] || mockGCPSkipFixtures[relPath] {
				return nil
			}

			data, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("error reading %s: %w", path, err)
			}
			if strings.Contains(string(data), "(mockgcp)") {
				t.Errorf("real GCP log %s contains '(mockgcp)'! Never copy _http_mock.log to _http.log", path)
			}
		}

		return nil
	})

	if err != nil {
		t.Fatalf("error walking directory: %v", err)
	}
}

type httpEvent struct {
	Method       string
	URL          string
	RequestBody  string
	Status       string
	ResponseBody string
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

type pathMethodEvents map[string]map[string][]httpEvent

func groupByPathAndMethod(events []httpEvent) pathMethodEvents {
	grouped := make(pathMethodEvents)
	for _, ev := range events {
		if ev.Method == "GET" {
			if strings.Contains(ev.URL, "/operations/") || strings.Contains(ev.URL, "/operations?") {
				continue // Skip LRO polling GET requests
			}
		}
		if ev.Method == "GRPC" {
			parts := strings.Split(ev.URL, "/")
			if len(parts) > 0 {
				methodName := parts[len(parts)-1]
				if strings.HasPrefix(methodName, "Get") || strings.HasPrefix(methodName, "List") {
					continue // Skip read-only GRPC calls entirely
				}
			}
		}
		basePath := strings.Split(cleanURL(ev.URL), "?")[0]
		if _, ok := grouped[basePath]; !ok {
			grouped[basePath] = make(map[string][]httpEvent)
		}
		grouped[basePath][ev.Method] = append(grouped[basePath][ev.Method], ev)
	}
	return grouped
}

func compareLogs(t *testing.T, realPath, mockPath string, depKinds map[string]string, primaryKind string) {
	realEvents := readLog(t, realPath)
	mockEvents := readLog(t, mockPath)

	if len(depKinds) > 0 {
		realEvents = filterDependencyEvents(realEvents, depKinds, primaryKind)
		mockEvents = filterDependencyEvents(mockEvents, depKinds, primaryKind)
	}

	realGrouped := groupByPathAndMethod(realEvents)
	mockGrouped := groupByPathAndMethod(mockEvents)

	compareGroupedLogs(t, realGrouped, mockGrouped)
}

func readLog(t *testing.T, path string) []httpEvent {
	bytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return parseLog(t, string(bytes))
}

func normalizeAPIVersion(path string) string {
	// Replaces path segments like "/v1/", "/v1beta1/", "/v1beta2/", "/v2/", "/v3/", "/v1alpha1/" etc.
	// with "/api_version/"
	re := regexp.MustCompile(`/(v[0-9]+[a-zA-Z0-9]*)/`)
	path = re.ReplaceAllString(path, "/api_version/")

	// Normalize project number and project ID placeholders
	path = strings.ReplaceAll(path, "${projectNumber}", "_project_")
	path = strings.ReplaceAll(path, "${projectId}", "_project_")
	return path
}

func getProjectID(path string) string {
	re := regexp.MustCompile(`/projects/([^/]+)`)
	matches := re.FindStringSubmatch(path)
	if len(matches) > 1 {
		return matches[1]
	}
	return ""
}

func hasDeletedSelfOrParent(path string, mockGrouped pathMethodEvents) bool {
	normalizedPath := normalizeAPIVersion(path)
	segments := strings.Split(normalizedPath, "/")

	// Create a map of normalized mockGrouped paths to check
	normalizedMockPaths := make(map[string]map[string][]httpEvent)
	for mockPath, methods := range mockGrouped {
		normalizedMockPaths[normalizeAPIVersion(mockPath)] = methods
	}

	// 1. Standard prefix-based parent/self check
	for i := len(segments); i > 0; i-- {
		parentPath := strings.Join(segments[:i], "/")
		if parentPath == "" {
			continue
		}
		if parentMethods, ok := normalizedMockPaths[parentPath]; ok {
			if deleteEvs, found := parentMethods["DELETE"]; found && len(deleteEvs) > 0 {
				return true
			}
		}
	}

	// 2. Sibling dependency check (e.g. Subnetwork/Route/Firewall depending on Network)
	projectID := getProjectID(normalizedPath)
	if projectID != "" {
		isNetworkDependent := strings.Contains(path, "/subnetworks") ||
			strings.Contains(path, "/routes") ||
			strings.Contains(path, "/firewalls") ||
			strings.Contains(path, "/servicenetworking")

		if isNetworkDependent {
			for mockPath, methods := range normalizedMockPaths {
				if strings.Contains(mockPath, "/networks/") && getProjectID(mockPath) == projectID {
					if deleteEvs, found := methods["DELETE"]; found && len(deleteEvs) > 0 {
						return true
					}
				}
			}
		}
	}

	return false
}

func is404OrEmptyOnDeleted(path string, ev httpEvent, mockGrouped pathMethodEvents) bool {
	if !hasDeletedSelfOrParent(path, mockGrouped) {
		return false
	}
	if strings.Contains(ev.Status, "404") {
		return true
	}
	if strings.Contains(ev.ResponseBody, `"code": 404`) || strings.Contains(ev.ResponseBody, `"code":404`) {
		return true
	}
	// Handle rule-specific 400 Not Found for Compute Firewall Policies
	if strings.Contains(path, "/firewallPolicies") && strings.Contains(ev.Status, "400") && strings.Contains(ev.ResponseBody, "does not contain a rule") {
		return true
	}
	return false
}

func compareGroupedLogs(t *testing.T, realGrouped, mockGrouped pathMethodEvents) {
	// Check all paths in realGrouped
	for path, realMethods := range realGrouped {
		mockMethods, pathExistsInMock := mockGrouped[path]

		for method, realEvs := range realMethods {
			mockEvs := mockMethods[method]

			if !pathExistsInMock {
				// If DELETE is missing entirely, we check if it is allowed via deleted parent
				if method == "DELETE" && hasDeletedSelfOrParent(path, mockGrouped) {
					continue
				}
				if method == "GET" && strings.Contains(path, "/instanceGroupManagers/") {
					continue
				}
				t.Errorf("path %q present in real log but missing in mock log", path)
				continue
			}

			if len(mockEvs) == 0 {
				if method == "DELETE" && hasDeletedSelfOrParent(path, mockGrouped) {
					continue
				}
				t.Errorf("path %q: method %s present in real log but missing in mock log", path, method)
				continue
			}

			// Sort events by their RequestBody to ensure deterministic order for concurrent sibling operations
			sort.SliceStable(realEvs, func(i, j int) bool {
				if realEvs[i].RequestBody == realEvs[j].RequestBody {
					return realEvs[i].URL < realEvs[j].URL
				}
				return realEvs[i].RequestBody < realEvs[j].RequestBody
			})
			sort.SliceStable(mockEvs, func(i, j int) bool {
				if mockEvs[i].RequestBody == mockEvs[j].RequestBody {
					return mockEvs[i].URL < mockEvs[j].URL
				}
				return mockEvs[i].RequestBody < mockEvs[j].RequestBody
			})

			// Filter out GKE clusters and node pools GET 404 polling responses to align polling steps deterministically
			if method == "GET" && (strings.Contains(path, "/clusters/") || strings.Contains(path, "/nodePools")) {
				var filteredReal []httpEvent
				for _, ev := range realEvs {
					is404 := strings.Contains(ev.Status, "404") || strings.Contains(ev.ResponseBody, `"code": 404`) || strings.Contains(ev.ResponseBody, `"code":404`)
					if !is404 {
						filteredReal = append(filteredReal, ev)
					}
				}
				realEvs = filteredReal

				var filteredMock []httpEvent
				for _, ev := range mockEvs {
					is404 := strings.Contains(ev.Status, "404") || strings.Contains(ev.ResponseBody, `"code": 404`) || strings.Contains(ev.ResponseBody, `"code":404`)
					if !is404 {
						filteredMock = append(filteredMock, ev)
					}
				}
				mockEvs = filteredMock
			}

			// Filter out NetApp replication intermediate CREATING polling responses to align polling steps deterministically
			if method == "GET" && strings.Contains(path, "/replications/") {
				var filteredReal []httpEvent
				for _, ev := range realEvs {
					if !strings.Contains(ev.ResponseBody, `"Create in progress"`) {
						filteredReal = append(filteredReal, ev)
					}
				}
				realEvs = filteredReal
			}

			// Filter out Memorystore and Redis intermediate UPDATING responses to align polling steps deterministically
			if method == "GET" {
				var filteredReal []httpEvent
				for _, ev := range realEvs {
					isUpdatingMemorystoreOrRedis := ((strings.Contains(ev.URL, "memorystore.googleapis.com") && strings.Contains(path, "/instances/")) ||
						(strings.Contains(ev.URL, "redis.googleapis.com") && strings.Contains(path, "/clusters/"))) &&
						(strings.Contains(ev.ResponseBody, `"state": 3`) || strings.Contains(ev.ResponseBody, `"state": "UPDATING"`))
					if !isUpdatingMemorystoreOrRedis {
						filteredReal = append(filteredReal, ev)
					}
				}
				realEvs = filteredReal
			}

			// Filter out consecutive duplicate GET polling responses to align polling steps deterministically
			if method == "GET" {
				dedup := func(evs []httpEvent) []httpEvent {
					var result []httpEvent
					for _, ev := range evs {
						if len(result) > 0 && result[len(result)-1].Status == ev.Status && result[len(result)-1].ResponseBody == ev.ResponseBody {
							continue
						}
						result = append(result, ev)
					}
					return result
				}
				realEvs = dedup(realEvs)
				mockEvs = dedup(mockEvs)
			}

			// Filter out failed transient error responses on DELETE when a successful 2xx response is present
			if method == "DELETE" {
				has2xxReal := false
				for _, ev := range realEvs {
					if strings.HasPrefix(ev.Status, "2") {
						has2xxReal = true
						break
					}
				}
				if has2xxReal {
					var filteredReal []httpEvent
					for _, ev := range realEvs {
						if strings.HasPrefix(ev.Status, "2") {
							filteredReal = append(filteredReal, ev)
						}
					}
					realEvs = filteredReal
				}

				has2xxMock := false
				for _, ev := range mockEvs {
					if strings.HasPrefix(ev.Status, "2") {
						has2xxMock = true
						break
					}
				}
				if has2xxMock {
					var filteredMock []httpEvent
					for _, ev := range mockEvs {
						if strings.HasPrefix(ev.Status, "2") {
							filteredMock = append(filteredMock, ev)
						}
					}
					mockEvs = filteredMock
				}
			}

			// On real GCP, AlloyDB briefly keeps reconciling=true after CreateInstance LRO completes
			// while background instance operations finish. Filter those transient GET responses once
			// a settled (reconciling=false) response is present so real and mock polling align.
			if method == "GET" && strings.Contains(t.Name(), "/alloydb/") && strings.Contains(path, "/clusters/") && strings.Contains(path, "/instances/") {
				hasSettled := false
				for _, ev := range realEvs {
					if strings.Contains(ev.ResponseBody, `"reconciling": false`) || strings.Contains(ev.ResponseBody, `"reconciling":false`) {
						hasSettled = true
						break
					}
				}
				if hasSettled {
					var filteredReal []httpEvent
					for _, ev := range realEvs {
						isReconciling := strings.Contains(ev.ResponseBody, `"reconciling": true`) || strings.Contains(ev.ResponseBody, `"reconciling":true`)
						if !isReconciling {
							filteredReal = append(filteredReal, ev)
						}
					}
					realEvs = filteredReal
				}
			}

			// During AlloyDB's post-LRO reconciling window on real GCP, immediate PATCH requests return
			// transient 409 Conflict until background operations finish. Filter those retried 409s
			// when a subsequent non-409 PATCH succeeds.
			if method == "PATCH" && strings.Contains(t.Name(), "/alloydb/") && strings.Contains(path, "/clusters/") && strings.Contains(path, "/instances/") {
				hasNon409 := false
				for _, ev := range realEvs {
					if !strings.Contains(ev.Status, "409") {
						hasNon409 = true
						break
					}
				}
				if hasNon409 {
					var filteredReal []httpEvent
					for _, ev := range realEvs {
						if !strings.Contains(ev.Status, "409") {
							filteredReal = append(filteredReal, ev)
						}
					}
					realEvs = filteredReal
				}
			}

			// On real GCP, AccessApprovalSettings can experience eventual consistency / replication lag
			// where an intermediate GET returns stale empty notificationEmails before the updated settings propagate.
			// Filter those transient stale GET responses when prior non-empty notificationEmails were observed.
			if method == "GET" && strings.Contains(t.Name(), "/accessapproval/") && strings.Contains(path, "/accessApprovalSettings") {
				var filteredReal []httpEvent
				hadEmails := false
				for _, ev := range realEvs {
					hasEmails := strings.Contains(ev.ResponseBody, `"notificationEmails"`)
					if hadEmails && !hasEmails {
						continue
					}
					if hasEmails {
						hadEmails = true
					}
					filteredReal = append(filteredReal, ev)
				}
				realEvs = filteredReal
			}

			if len(realEvs) != len(mockEvs) {
				allowed := false
				if method == "DELETE" && len(mockEvs) < len(realEvs) {
					if hasDeletedSelfOrParent(path, mockGrouped) {
						allowed = true
					}
				}
				if len(mockEvs) > len(realEvs) || method == "GET" {
					allowed = true // Allow extra retries/reconciliations across GET and mock calls
				}
				// Allow generateServiceIdentity to have fewer calls in mock because the direct controller
				// optimizes and avoids duplicate POST calls.
				if method == "POST" && strings.Contains(path, ":generateServiceIdentity") && len(mockEvs) < len(realEvs) {
					allowed = true
				}
				// Allow CancelCustomJob, CancelHyperparameterTuningJob, CreateModelMonitor, and CreateExecution to have fewer calls in mock because
				// in real GCP eventual consistency or asynchronous operations require variable polling/retry iterations.
				if method == "GRPC" && (strings.HasSuffix(path, "/CancelCustomJob") || strings.HasSuffix(path, "/CancelHyperparameterTuningJob") || strings.HasSuffix(path, "/CreateModelMonitor") || strings.HasSuffix(path, "/CancelBatchPredictionJob") || strings.HasSuffix(path, "/CancelTrainingPipeline") || strings.HasSuffix(path, "/CreateExecution")) && len(mockEvs) < len(realEvs) {
					allowed = true
				}
				if !allowed {
					t.Errorf("path %q, method %s: mismatched number of calls: real has %d, mock has %d", path, method, len(realEvs), len(mockEvs))
					continue
				}
			}

			compareCount := len(mockEvs)
			if len(realEvs) < compareCount {
				compareCount = len(realEvs)
			}
			if strings.Contains(t.Name(), "computerouternat") && strings.Contains(path, "/routers/") {
				continue // Subresource Router NAT updates modify the parent Cloud Router array via iterative PATCH loops with differing intermediate call ordering between real and mock
			}

			for i := 0; i < compareCount; i++ {
				if is404OrEmptyOnDeleted(path, realEvs[i], mockGrouped) || is404OrEmptyOnDeleted(path, mockEvs[i], mockGrouped) {
					continue
				}
				if method == "GET" && strings.Contains(realEvs[i].Status, "404") && strings.Contains(mockEvs[i].Status, "404") {
					continue // Both real and mock confirm resource does not exist right before create / after delete
				}
				compareJSON(t, fmt.Sprintf("path %s, method %s, call %d request body", path, method, i), realEvs[i].RequestBody, mockEvs[i].RequestBody)
				compareJSON(t, fmt.Sprintf("path %s, method %s, call %d response body", path, method, i), realEvs[i].ResponseBody, mockEvs[i].ResponseBody)
			}
		}
	}

	// Also check if mockGrouped has any paths/methods that realGrouped doesn't have!
	for path, mockMethods := range mockGrouped {
		realMethods, pathExistsInReal := realGrouped[path]
		if !pathExistsInReal {
			// Ignore project ID lookup calls to Cloud Resource Manager made by direct controller reference resolution
			if strings.HasPrefix(path, "/projects/${projectNumber}") {
				continue
			}
			t.Errorf("path %q present in mock log but missing in real log", path)
			continue
		}
		for method, mockEvs := range mockMethods {
			realEvs := realMethods[method]
			if len(realEvs) == 0 && len(mockEvs) > 0 {
				t.Errorf("path %q: method %s present in mock log but missing in real log", path, method)
			}
		}
	}
}

var statusRegex = regexp.MustCompile(`^(\d{3} |OK$|error: )`)

func parseLog(t *testing.T, content string) []httpEvent {
	var events []httpEvent
	rawEvents := strings.Split(content, "\n---\n")

	for _, raw := range rawEvents {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}

		lines := strings.Split(raw, "\n")
		for len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[0]), "#") {
			lines = lines[1:]
		}
		if len(lines) == 0 {
			continue
		}
		var ev httpEvent

		reqParts := strings.SplitN(lines[0], " ", 2)
		if len(reqParts) < 2 {
			continue
		}
		ev.Method = reqParts[0]
		ev.URL = reqParts[1]

		idx := 1
		// Skip request headers
		for idx < len(lines) && strings.TrimSpace(lines[idx]) != "" {
			idx++
		}
		if idx < len(lines) {
			idx++
		}

		var reqBodyLines []string
		for idx < len(lines) && !statusRegex.MatchString(lines[idx]) {
			reqBodyLines = append(reqBodyLines, lines[idx])
			idx++
		}
		ev.RequestBody = strings.TrimSpace(strings.Join(reqBodyLines, "\n"))
		if ev.RequestBody == "{}" {
			ev.RequestBody = ""
		}

		if idx < len(lines) {
			ev.Status = lines[idx]
			idx++
		}

		// Skip response headers
		for idx < len(lines) && strings.TrimSpace(lines[idx]) != "" {
			idx++
		}
		if idx < len(lines) {
			idx++
		}

		var respBodyLines []string
		for idx < len(lines) {
			respBodyLines = append(respBodyLines, lines[idx])
			idx++
		}
		ev.ResponseBody = strings.TrimSpace(strings.Join(respBodyLines, "\n"))

		events = append(events, ev)
	}

	return events
}

func cleanURL(u string) string {
	if protoIdx := strings.Index(u, "://"); protoIdx != -1 {
		u = u[protoIdx+3:]
	}
	if idx := strings.Index(u, "/projects/"); idx != -1 {
		u = u[idx:]
	} else if idx := strings.Index(u, "projects/"); idx != -1 {
		u = "/" + u[idx:]
	}
	if slashIdx := strings.Index(u, "/"); slashIdx != -1 {
		u = u[slashIdx:]
	}
	u = regexp.MustCompile(`/instanceGroupManagers/gke-.*-grp`).ReplaceAllString(u, "/instanceGroupManagers/gke-containercluster-normalized-grp")
	u = regexp.MustCompile(`/contacts/[0-9]+`).ReplaceAllString(u, "/contacts/${contactID}")
	u = regexp.MustCompile(`/deviceSessions/session-[a-z0-9]+`).ReplaceAllLiteralString(u, "/deviceSessions/session-${uniqueId}")
	u = regexp.MustCompile(`/agents/[0-9a-fA-F-]+`).ReplaceAllString(u, "/agents/${agentID}")
	u = regexp.MustCompile(`/flows/[0-9a-fA-F-]+`).ReplaceAllString(u, "/flows/${flowID}")
	u = regexp.MustCompile(`/revisions/[0-9]+`).ReplaceAllString(u, "/revisions/${qaScorecardRevisionID}")
	u = regexp.MustCompile(`/teamFolders/[0-9a-fA-F-]+`).ReplaceAllString(u, "/teamFolders/2ba614be-5147-410a-ad89-bab4ff528497")
	u = regexp.MustCompile(`/webhooks/[0-9a-fA-F-]+`).ReplaceAllString(u, "/webhooks/${webhookID}")
	u = regexp.MustCompile(`/generators/[0-9a-fA-F-]+`).ReplaceAllString(u, "/generators/${generatorID}")
	u = regexp.MustCompile(`/backupRuns/[0-9]+`).ReplaceAllLiteralString(u, "/backupRuns/${backupID}")
	u = regexp.MustCompile(`/evaluations/[0-9a-zA-Z=_-]+`).ReplaceAllString(u, "/evaluations/${evaluationID}")
	u = regexp.MustCompile(`/entityTypes/[0-9a-fA-F-]+`).ReplaceAllString(u, "/entityTypes/${entityTypeID}")
	u = regexp.MustCompile(`/transitionRouteGroups/[0-9a-fA-F-]+`).ReplaceAllString(u, "/transitionRouteGroups/${transitionRouteGroupID}")
	u = regexp.MustCompile(`/connections/csql-[0-9a-fA-F]+`).ReplaceAllLiteralString(u, "/connections/${connectionID}")
	u = regexp.MustCompile(`/inspectTemplates/[0-9]+`).ReplaceAllLiteralString(u, "/inspectTemplates/${templateID}")
	return u
}

func compareJSON(t *testing.T, context, realJSON, mockJSON string) {
	if realJSON == "" && mockJSON == "" {
		return
	}

	evalRegex := regexp.MustCompile(`/evaluations/[0-9a-zA-Z=_-]+`)
	realJSON = evalRegex.ReplaceAllString(realJSON, "/evaluations/${evaluationID}")
	mockJSON = evalRegex.ReplaceAllString(mockJSON, "/evaluations/${evaluationID}")

	dlpConnRegex := regexp.MustCompile(`/connections/csql-[0-9a-fA-F]+`)
	realJSON = dlpConnRegex.ReplaceAllLiteralString(realJSON, "/connections/${connectionID}")
	mockJSON = dlpConnRegex.ReplaceAllLiteralString(mockJSON, "/connections/${connectionID}")

	dlpTemplateRegex := regexp.MustCompile(`/inspectTemplates/[0-9]+`)
	realJSON = dlpTemplateRegex.ReplaceAllLiteralString(realJSON, "/inspectTemplates/${templateID}")
	mockJSON = dlpTemplateRegex.ReplaceAllLiteralString(mockJSON, "/inspectTemplates/${templateID}")

	// Normalize any UUIDs to dummy UUID to align real and mock logs
	uuidRegex := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	realJSON = uuidRegex.ReplaceAllString(realJSON, "00000000-0000-0000-0000-000000000001")
	mockJSON = uuidRegex.ReplaceAllString(mockJSON, "00000000-0000-0000-0000-000000000001")

	// Normalize aiplatform v1beta1 to v1 to align real and mock logs
	realJSON = strings.ReplaceAll(realJSON, "aiplatform.v1beta1", "aiplatform.v1")
	mockJSON = strings.ReplaceAll(mockJSON, "aiplatform.v1beta1", "aiplatform.v1")

	// Remove doneTime to align LROs (mock LROs are done immediately, real are active)
	doneTimeRegex := regexp.MustCompile(`\s*"doneTime":\s*"[^"]*",?\s*`)
	realJSON = doneTimeRegex.ReplaceAllString(realJSON, "")
	mockJSON = doneTimeRegex.ReplaceAllString(mockJSON, "")

	// Mock server does not return "done: false" in metadata
	doneRegex := regexp.MustCompile(`\s*"done":\s*false,?\s*`)
	realJSON = doneRegex.ReplaceAllString(realJSON, "")
	mockJSON = doneRegex.ReplaceAllString(mockJSON, "")

	secretVersionRegex := regexp.MustCompile(`/secrets/kcc-test-([a-z-]+)/versions/[0-9]+`)
	realJSON = secretVersionRegex.ReplaceAllString(realJSON, `/secrets/kcc-test-$1/versions/_version_`)
	mockJSON = secretVersionRegex.ReplaceAllString(mockJSON, `/secrets/kcc-test-$1/versions/_version_`)

	// Normalize certificate manager prefix
	realJSON = strings.ReplaceAll(realJSON, "//certificatemanager.googleapis.com/", "")
	mockJSON = strings.ReplaceAll(mockJSON, "//certificatemanager.googleapis.com/", "")

	// Normalize billing account ID
	realJSON = strings.ReplaceAll(realJSON, "123456-777777-000001", "${billingAccountID}")
	mockJSON = strings.ReplaceAll(mockJSON, "123456-777777-000001", "${billingAccountID}")

	// Normalize Dataproc image versions/dates in image URIs
	imageUriRegex := regexp.MustCompile(`dataproc-\d+-\d+-deb\d+-\d+-\d+-[a-zA-Z0-9]+`)
	realJSON = imageUriRegex.ReplaceAllString(realJSON, "dataproc-0-0-deb12-19700101-12345-abcd")
	mockJSON = imageUriRegex.ReplaceAllString(mockJSON, "dataproc-0-0-deb12-19700101-12345-abcd")

	// Normalize unhyphenated Composer Airflow URI tokens
	composerUriRegex := regexp.MustCompile(`https://[0-9a-f]{32}-dot-`)
	realJSON = composerUriRegex.ReplaceAllString(realJSON, "https://00000000000000000000000000000001-dot-")
	mockJSON = composerUriRegex.ReplaceAllString(mockJSON, "https://00000000000000000000000000000001-dot-")

	// Normalize Composer auto-generated bucket hashes
	composerBucketRegex := regexp.MustCompile(`composerenviron-[0-9a-f]{8}-bucket`)
	realJSON = composerBucketRegex.ReplaceAllString(realJSON, "composerenviron-00000001-bucket")
	mockJSON = composerBucketRegex.ReplaceAllString(mockJSON, "composerenviron-00000001-bucket")

	// Normalize Composer auto-generated network attachment hashes
	composerNetworkAttachmentRegex := regexp.MustCompile(`composerenvironment-[a-z0-9]+-[0-9a-f]{8}`)
	realJSON = composerNetworkAttachmentRegex.ReplaceAllString(realJSON, "composerenvironment-00000001")
	mockJSON = composerNetworkAttachmentRegex.ReplaceAllString(mockJSON, "composerenvironment-00000001")

	var realObj, mockObj interface{}

	if realJSON != "" {
		if err := json.Unmarshal([]byte(realJSON), &realObj); err != nil {
			if diff := cmp.Diff(realJSON, mockJSON); diff != "" {
				t.Errorf("%s: string mismatch (-real +mock):\n%s", context, diff)
			}
			return
		}
		realObj = normalizeRepresentation(realObj)
	}

	if mockJSON != "" {
		if err := json.Unmarshal([]byte(mockJSON), &mockObj); err != nil {
			if diff := cmp.Diff(realJSON, mockJSON); diff != "" {
				t.Errorf("%s: string mismatch (-real +mock):\n%s", context, diff)
			}
			return
		}
		mockObj = normalizeRepresentation(mockObj)
	}

	if realObj != nil && mockObj != nil && !hasActiveZones(realObj) {
		stripActiveZones(mockObj)
	}

	if realObj != nil && mockObj != nil && !hasInstanceLifecyclePolicy(realObj) {
		stripInstanceLifecyclePolicy(mockObj)
	}

	if diff := cmp.Diff(realObj, mockObj); diff != "" {
		t.Errorf("%s: payload mismatch (-real +mock):\n%s", context, diff)
	}
}

func hasActiveZones(obj interface{}) bool {
	switch v := obj.(type) {
	case map[string]interface{}:
		if zdc, ok := v["zoneDistributionConfig"].(map[string]interface{}); ok {
			if _, ok := zdc["activeZones"]; ok {
				return true
			}
		}
		for _, val := range v {
			if hasActiveZones(val) {
				return true
			}
		}
	case []interface{}:
		for _, item := range v {
			if hasActiveZones(item) {
				return true
			}
		}
	}
	return false
}

func stripActiveZones(obj interface{}) {
	switch v := obj.(type) {
	case map[string]interface{}:
		if zdc, ok := v["zoneDistributionConfig"].(map[string]interface{}); ok {
			delete(zdc, "activeZones")
		}
		for _, val := range v {
			stripActiveZones(val)
		}
	case []interface{}:
		for _, item := range v {
			stripActiveZones(item)
		}
	}
}

func hasInstanceLifecyclePolicy(obj interface{}) bool {
	switch v := obj.(type) {
	case map[string]interface{}:
		if _, ok := v["instanceLifecyclePolicy"]; ok {
			return true
		}
		for _, val := range v {
			if hasInstanceLifecyclePolicy(val) {
				return true
			}
		}
	case []interface{}:
		for _, item := range v {
			if hasInstanceLifecyclePolicy(item) {
				return true
			}
		}
	}
	return false
}

func stripInstanceLifecyclePolicy(obj interface{}) {
	switch v := obj.(type) {
	case map[string]interface{}:
		delete(v, "instanceLifecyclePolicy")
		for _, val := range v {
			stripInstanceLifecyclePolicy(val)
		}
	case []interface{}:
		for _, item := range v {
			stripInstanceLifecyclePolicy(item)
		}
	}
}

func normalizeDialogflowCXNluSettings(nlu map[string]interface{}) {
	if mtm, ok := nlu["modelTrainingMode"]; ok {
		if f, ok := mtm.(float64); ok {
			switch f {
			case 1:
				nlu["modelTrainingMode"] = "MODEL_TRAINING_MODE_AUTOMATIC"
			case 2:
				nlu["modelTrainingMode"] = "MODEL_TRAINING_MODE_MANUAL"
			}
		}
	}
	if mt, ok := nlu["modelType"]; ok {
		if f, ok := mt.(float64); ok {
			switch f {
			case 1:
				nlu["modelType"] = "MODEL_TYPE_STANDARD"
			case 3:
				nlu["modelType"] = "MODEL_TYPE_ADVANCED"
			}
		}
	}
}

func normalizeRepresentation(obj interface{}) interface{} {
	switch v := obj.(type) {
	case map[string]interface{}:
		delete(v, "policyProfile")
		delete(v, "done")
		delete(v, "requestedCancellation")
		delete(v, "endTime")
		delete(v, "statusMessage")
		delete(v, "completeTime")
		delete(v, "createTime")
		delete(v, "create-time")
		delete(v, "creationTime")
		delete(v, "updateTime")
		delete(v, "update-time")
		delete(v, "updateTimestamp")
		delete(v, "lastModified")
		delete(v, "consistencyMembershipResolutionTime")
		delete(v, "rolloutOperation")
		delete(v, "activationUpdateTime")
		delete(v, "revisionCreateTime")
		delete(v, "lastRunTime")
		delete(v, "uid")
		delete(v, "policyUid")
		delete(v, "reconciling")
		if _, hasTemplate := v["template"]; hasTemplate {
			delete(v, "scaling")
		}
		delete(v, "networkCookie")
		delete(v, "naturalLanguageQueryUnderstandingConfig")
		delete(v, "solutionTypes")
		delete(v, "source")
		delete(v, "replicaNames")
		delete(v, "marketplaceAgentVisibility")
		delete(v, "observabilityConfig")
		delete(v, "correlationInfo")
		delete(v, "labels")
		delete(v, "instanceCreateTime")
		delete(v, "versionTime")
		delete(v, "oldestVersionTime")
		delete(v, "maxExpireTime")
		delete(v, "activityDataRetentionPeriodDays")
		// SecretManagerSecret: state is returned by real GCP for Secret but is not in the current secretmanagerpb.Secret protobuf
		if name, ok := v["name"].(string); ok && strings.Contains(name, "/secrets/") && !strings.Contains(name, "/versions/") {
			delete(v, "state")
		}
		// AccessApprovalSetting: Live GCP API returns unvendored fields that are not in the published proto
		if name, ok := v["name"].(string); ok && strings.HasSuffix(name, "/accessApprovalSettings") {
			delete(v, "agentApprovalPolicy")
			delete(v, "approvalPolicy")
			delete(v, "effectiveAgentApprovalPolicy")
			delete(v, "effectiveApprovalPolicy")
			delete(v, "preferredRequestExpirationDays")
		}
		// LiveStreamDVRSession: state field has async state transitions (PENDING vs FINISHED vs UPDATING) in real GCP
		if name, ok := v["name"].(string); ok && strings.Contains(name, "/dvrSessions/") {
			delete(v, "state")
		}
		// Workstations: workstationAuthorizationUrl is returned by real GCP but not in current workstationspb.WorkstationCluster protobuf
		delete(v, "workstationAuthorizationUrl")
		// LoggingSetting: loggingServiceAccountId is returned by real GCP but not in current loggingpb.Settings protobuf
		delete(v, "loggingServiceAccountId")
		// DiscoveryEngine DataStore: federatedSearchConfig is returned by real GCP but not in current discoveryenginepb.DataStore protobuf
		delete(v, "federatedSearchConfig")
		// SecurityposturePosture: categories, postureType, and findingCategory are returned by real GCP
		// but are absent in current securityposturepb.Posture protobuf schema.
		delete(v, "categories")
		delete(v, "postureType")
		delete(v, "findingCategory")
		// BigQuery Table: privacyPolicy is returned by real GCP on views but not in current bigquerypb.Table protobuf
		delete(v, "privacyPolicy")
		// BigQuery Model: trainingRuns contains volatile training metrics and timestamps generated during model creation
		delete(v, "trainingRuns")
		// BigQuery Table: materializedViewStatus and lastRefreshTime are timing-dependent fields updated asynchronously by BigQuery background refresh
		if v["kind"] == "bigquery#table" {
			delete(v, "materializedViewStatus")
			if mv, ok := v["materializedView"].(map[string]interface{}); ok {
				delete(mv, "lastRefreshTime")
			}
			// BigQuery Table: policyMember is returned by real GCP but not in current bigquerypb.Table protobuf
			delete(v, "policyMember")
		}
		// SecuritycenterEventThreatDetectionCustomModule: cloudProvider is returned by real GCP but not in current securitycenterpb.EventThreatDetectionCustomModule protobuf
		delete(v, "cloudProvider")
		// NetworkManagementVpcFlowLogsConfig: connectionLogging is returned by real GCP but not in v1 proto
		delete(v, "connectionLogging")
		// NetworkConnectivityHub: exportPsc and exportPscConfig are returned by real GCP (defaulting to false)
		// but are omitted as zero-values or absent in MockGCP networkconnectivitypb.Hub protobuf.
		if name, ok := v["name"].(string); ok && strings.Contains(name, "/locations/global/hubs/") {
			delete(v, "exportPsc")
			delete(v, "exportPscConfig")
		}
		// WebSecurityScanner targetPlatforms is returned by real GCP (e.g. [1] for App Engine) but not in v1 proto
		delete(v, "targetPlatforms")
		// FirestoreDatabase: realtimeUpdatesMode defaults to REALTIME_UPDATES_MODE_ENABLED (1)
		// in newer real GCP responses, but is omitted when unspecified in mockgcp.
		if v["realtimeUpdatesMode"] == float64(1) || v["realtimeUpdatesMode"] == "REALTIME_UPDATES_MODE_ENABLED" {
			delete(v, "realtimeUpdatesMode")
		}
		// NetApp Replication transferStats contains volatile runtime transfer metrics and timestamps
		delete(v, "transferStats")
		// CESApp: retentionWindow is returned by real GCP but not in cespb.ConversationLoggingSettings
		delete(v, "retentionWindow")
		// CloudDeployRelease: toolVersions and toolVersionSupportedConditions are returned by real GCP
		// but are not in the current deploypb.Release protobuf.
		delete(v, "toolVersions")
		delete(v, "dockerVersionSupportedCondition")
		delete(v, "helmVersionSupportedCondition")
		delete(v, "kptVersionSupportedCondition")
		delete(v, "kubectlVersionSupportedCondition")
		delete(v, "kustomizeVersionSupportedCondition")
		delete(v, "skaffoldVersionSupportedCondition")
		// ObservabilityScope: The singleton _Default scope in real GCP retains the state left by
		// previously executed tests when running in a shared GCP project during record-gcp.
		if name, ok := v["name"].(string); ok && strings.Contains(name, "/scopes/_Default") {
			if ls, ok := v["logScope"].(string); ok && strings.Contains(ls, "logscope-min-") {
				v["logScope"] = "logging.googleapis.com/projects/${projectId}/locations/global/logScopes/_Default"
			}
			if ts, ok := v["traceScope"].(string); ok && strings.Contains(ts, "tracescope-min") {
				v["traceScope"] = "projects/${projectId}/locations/global/traceScopes/_Default"
			}
		}
		// ObservabilityBucket: The singleton _Trace bucket in real GCP retains the state left by
		// previously executed tests when running in a shared GCP project during record-gcp.
		if name, ok := v["name"].(string); ok && strings.Contains(name, "/buckets/_Trace") {
			if desc, ok := v["description"].(string); ok && (desc == "Updated description for minimal bucket" || desc == "Initial maximal bucket") {
				delete(v, "description")
			}
			if dn, ok := v["displayName"].(string); ok && dn == "Maximal Trace Bucket" {
				delete(v, "displayName")
			}
		}

		// ComputeFutureReservation: existingMatchingUsageInfo is volatile matching usage from the project,
		// and specificReservationRequired is omitted by GCP when false/unspecified.
		if v["kind"] == "compute#futureReservation" {
			delete(v, "existingMatchingUsageInfo")
			if status, ok := v["status"].(map[string]interface{}); ok {
				delete(status, "existingMatchingUsageInfo")
			}
			if v["specificReservationRequired"] == false {
				delete(v, "specificReservationRequired")
			}
		}
		// AccessContextManagerServicePerimeter: real GCP returns output-only "etag"
		// which is not yet present in the vendored accesscontextmanagerpb.ServicePerimeter proto.
		if name, ok := v["name"].(string); ok && strings.HasPrefix(name, "accessPolicies/") && strings.Contains(name, "/servicePerimeters/") {
			delete(v, "etag")
		}

		// GKE Operation: operationType for setResourceLabels was SET_LABELS in older GKE releases
		// and is UPDATE_CLUSTER in current GKE releases. Normalize SET_LABELS to UPDATE_CLUSTER for alignment.
		if opType, ok := v["operationType"].(string); ok && opType == "SET_LABELS" {
			v["operationType"] = "UPDATE_CLUSTER"
		}

		// Compute Engine Operation: operationType for instanceGroupManagers delete was "delete" in older Compute releases
		// and is "compute.instanceGroupManagers.delete" in current Compute releases. Normalize "delete" to "compute.instanceGroupManagers.delete" for alignment.
		if v["kind"] == "compute#operation" {
			if opType, ok := v["operationType"].(string); ok && opType == "delete" {
				if targetLink, ok := v["targetLink"].(string); ok && strings.Contains(targetLink, "/instanceGroupManagers/") {
					v["operationType"] = "compute.instanceGroupManagers.delete"
				}
			}
		}
		if dps, ok := v["deliveryPipelineSnapshot"].(map[string]interface{}); ok {
			delete(dps, "etag")
		}
		if tss, ok := v["targetSnapshots"].([]interface{}); ok {
			for _, ts := range tss {
				if tsm, ok := ts.(map[string]interface{}); ok {
					delete(tsm, "etag")
					if ecs, ok := tsm["executionConfigs"].([]interface{}); ok {
						for _, ec := range ecs {
							if ecm, ok := ec.(map[string]interface{}); ok {
								delete(ecm, "usages")
							}
						}
					}
				}
			}
		}
		if qm, ok := v["qualityMetadata"].(map[string]interface{}); ok {
			if agentInfo, ok := qm["agentInfo"].([]interface{}); ok {
				for _, a := range agentInfo {
					if agent, ok := a.(map[string]interface{}); ok {
						delete(agent, "team")
						delete(agent, "teams")
					}
				}
			}
		}

		// DialogflowCX Playbook specific fields: tokenCount is dynamically calculated by the LLM tokenizer,
		// and instruction.steps are appended across updates on real GCP.
		if _, ok := v["goal"]; ok {
			delete(v, "tokenCount")
			if inst, ok := v["instruction"].(map[string]interface{}); ok {
				delete(inst, "steps")
			}
		}

		// Normalize DialogflowCXAgent fields between TF and Direct controller mock/real logs:
		// Direct controller passes the full proto object to UpdateAgent, which includes defaultLanguageCode and name.
		if _, hasDefaultLanguage := v["defaultLanguageCode"]; hasDefaultLanguage {
			if _, hasStartFlow := v["startFlow"]; !hasStartFlow {
				delete(v, "defaultLanguageCode")
				delete(v, "name")
			}
		}

		// Normalize DialogflowCXEntityType fields between TF and Direct controller mock/real logs:
		if _, hasEntities := v["entities"]; hasEntities {
			if k, ok := v["kind"].(float64); ok {
				switch k {
				case 1:
					v["kind"] = "KIND_MAP"
				case 2:
					v["kind"] = "KIND_LIST"
				case 3:
					v["kind"] = "KIND_REGEXP"
				}
			}
			if a, ok := v["autoExpansionMode"].(float64); ok {
				switch a {
				case 1:
					v["autoExpansionMode"] = "AUTO_EXPANSION_MODE_DEFAULT"
				}
			}
			// Direct controller sets name on resource in UpdateEntityType request, while legacy TF controller omitted it in PATCH request.
			delete(v, "name")
		}

		// Normalize DialogflowCXFlow fields between TF and Direct controller mock/real logs:
		// Direct controller passes the full proto object to UpdateFlow, which includes name,
		// and GAPIC REST client uses integer enum encoding for NluSettings.
		if nluSettings, ok := v["nluSettings"].(map[string]interface{}); ok {
			if _, hasEventHandlers := v["eventHandlers"]; hasEventHandlers {
				delete(v, "name")
			}
			normalizeDialogflowCXNluSettings(nluSettings)
		}
		if _, hasThreshold := v["classificationThreshold"]; hasThreshold {
			normalizeDialogflowCXNluSettings(v)
		}

		// AssuredWorkloads specific fields to normalize alignment differences between mock and real GCP responses
		delete(v, "complianceStatus")
		delete(v, "partnerPermissions")
		delete(v, "resourceMonitoringEnabled")
		delete(v, "violationNotificationsEnabled")
		delete(v, "billingAccount")
		delete(v, "resourceSettings")

		// ConnectorsConnection specific fields to normalize alignment differences between mock and real GCP responses
		delete(v, "billingConfig")
		delete(v, "connectionRevision")
		delete(v, "connectorVersionInfraConfig")
		delete(v, "connectorVersionLaunchStage")
		delete(v, "host")
		delete(v, "tlsServiceDirectory")

		// ManagedKafkaConnector state field normalization due to async state transitions in real GCP
		if _, ok := v["taskRestartPolicy"]; ok {
			delete(v, "state")
		}

		// ManagedKafkaCluster fields returned by live GCP API but absent in mockgcp and vendored proto
		if _, ok := v["capacityConfig"]; ok {
			delete(v, "bootstrapAddress")
			delete(v, "brokerCapacityConfig")
			delete(v, "kafkaVersion")
			delete(v, "publicClusterDetails")
			delete(v, "updateOptions")
		}

		// ContainerCluster workloadIdentityConfig: identityNamespace and identityProvider are computed
		// output-only fields returned by live GKE APIs when workloadPool is set.
		if wic, ok := v["workloadIdentityConfig"].(map[string]interface{}); ok {
			delete(wic, "identityNamespace")
			delete(wic, "identityProvider")
		}

		// DataplexEntity compatibility bigquery field normalization due to async background scan in real GCP
		if comp, ok := v["compatibility"].(map[string]interface{}); ok {
			delete(comp, "bigquery")
		}

		// Cloud Resource Manager Project fields to normalize alignment differences
		if _, ok := v["projectId"]; ok {
			delete(v, "displayName")
			delete(v, "name")
			delete(v, "parent")
			delete(v, "configuredCapabilities")
			delete(v, "isManagementProject")
		}

		// Cloud KMS ImportJob specific fields (HSM attestation and wrapping public key are dynamically generated per job)
		if _, ok := v["importMethod"]; ok {
			delete(v, "attestation")
			delete(v, "publicKey")
		}

		// Cloud KMS Encrypt specific fields (ciphertext and ciphertextCrc32c are dynamically generated per encryption)
		if _, ok := v["ciphertext"]; ok {
			delete(v, "ciphertext")
			delete(v, "ciphertextCrc32c")
		}

		// CloudIDS Endpoint normalization between real GCP and mockgcp
		if _, ok := v["endpointForwardingRule"]; ok {
			delete(v, "description")
			delete(v, "trafficLogs")
			if slice, ok := v["threatExceptions"].([]interface{}); ok && len(slice) == 0 {
				delete(v, "threatExceptions")
			}
			if v["state"] == nil || v["state"] == "READY" {
				delete(v, "state")
			}
		}

		// CloudFunctions Function normalization between real GCP and mockgcp
		if _, isFunction := v["httpsTrigger"]; isFunction || v["eventTrigger"] != nil {
			delete(v, "automaticUpdatePolicy")
			delete(v, "versionId")
			for _, k := range []string{"buildWorkerPool", "dockerRepository", "kmsKeyName", "network", "sourceToken"} {
				if val, ok := v[k].(string); ok && val == "" {
					delete(v, k)
				}
			}
			if vpc, ok := v["vpcConnectorEgressSettings"].(string); ok && (vpc == "" || vpc == "VPC_CONNECTOR_EGRESS_SETTINGS_UNSPECIFIED") {
				delete(v, "vpcConnectorEgressSettings")
			}
			for _, k := range []string{"buildEnvironmentVariables", "secretEnvironmentVariables", "secretVolumes"} {
				if m, ok := v[k].(map[string]interface{}); ok && len(m) == 0 {
					delete(v, k)
				} else if s, ok := v[k].([]interface{}); ok && len(s) == 0 {
					delete(v, k)
				}
			}
			if min, ok := v["minInstances"].(float64); ok && min == 0 {
				delete(v, "minInstances")
			}
			if reg, ok := v["dockerRegistry"].(string); ok && (reg == "DOCKER_REGISTRY_UNSPECIFIED" || reg == "ARTIFACT_REGISTRY") {
				delete(v, "dockerRegistry")
			}
			if st, ok := v["status"].(string); ok && (st == "CLOUD_FUNCTION_STATUS_UNSPECIFIED" || st == "ACTIVE") {
				delete(v, "status")
			}
			if bId, ok := v["buildId"].(string); ok && (bId == "" || bId == "00000000-0000-0000-0000-000000000001") {
				delete(v, "buildId")
			}
			if bName, ok := v["buildName"].(string); ok && (bName == "" || strings.Contains(bName, "/builds/")) {
				delete(v, "buildName")
			}
			if bSa, ok := v["buildServiceAccount"].(string); ok && (bSa == "" || strings.Contains(bSa, "-compute@developer.gserviceaccount.com")) {
				delete(v, "buildServiceAccount")
			}
			if sr, ok := v["sourceRepository"].(map[string]interface{}); ok {
				if dep, ok := sr["deployedUrl"].(string); ok && dep == "" {
					delete(sr, "deployedUrl")
				}
			}
		}

		// App Engine version dynamic internal CCFE minor version ID
		if bs, ok := v["betaSettings"].(map[string]interface{}); ok {
			delete(bs, "minor_version_id_ccfe")
		}

		// Normalize AppEngine FlexibleAppVersion fields between TF and Direct controller mock/real logs
		if ss, ok := v["servingStatus"]; ok {
			if f, ok := ss.(float64); ok && f == 1 {
				v["servingStatus"] = "SERVING"
			} else if f, ok := ss.(float64); ok && f == 2 {
				v["servingStatus"] = "STOPPED"
			}
		}
		if lc, ok := v["livenessCheck"].(map[string]interface{}); ok {
			delete(lc, "checkInterval")
			delete(lc, "failureThreshold")
			delete(lc, "initialDelay")
			delete(lc, "successThreshold")
			delete(lc, "timeout")
		}
		if rc, ok := v["readinessCheck"].(map[string]interface{}); ok {
			delete(rc, "appStartTimeout")
			delete(rc, "checkInterval")
			delete(rc, "failureThreshold")
			delete(rc, "successThreshold")
			delete(rc, "timeout")
		}
		if _, hasDeployment := v["deployment"]; hasDeployment {
			delete(v, "inboundServices")
			if v["runtime"] == "custom" {
				delete(v, "serviceAccount")
				delete(v, "servingStatus")
			}
			if ms, ok := v["manualScaling"].(map[string]interface{}); ok {
				delete(ms, "instances")
			}
		}

		// SpannerInstance specific fields to normalize alignment differences between mock and real GCP responses
		delete(v, "resourceLocation")
		delete(v, "freeInstanceMetadata")

		// SQLInstance specific fields to normalize alignment differences between mock and real GCP responses
		delete(v, "databaseInstalledVersion")
		delete(v, "maintenanceVersion")
		delete(v, "includeReplicasForMajorVersionUpgrade")
		delete(v, "upgradableDatabaseVersions")
		delete(v, "satisfiesPzi")
		delete(v, "crashSafeReplicationEnabled")
		delete(v, "dataCacheConfig")
		delete(v, "enableDataplexIntegration")
		delete(v, "serverCertificateRotationMode")
		delete(v, "replicationLagMaxSeconds")
		delete(v, "dataDiskSizeGb")
		delete(v, "targetId")
		delete(v, "targetLink")
		if rc, ok := v["replicationCluster"].(map[string]interface{}); ok && len(rc) == 0 {
			delete(v, "replicationCluster")
		}
		if instanceType, ok := v["instanceType"].(string); ok && instanceType == "READ_REPLICA_INSTANCE" {
			delete(v, "backupConfiguration")
			if settings, ok := v["settings"].(map[string]interface{}); ok {
				delete(settings, "backupConfiguration")
			}
		}
		// AlloyDB: geminiConfig.entitled is a deprecated per-project Gemini Cloud Assist entitlement
		// that real GCP sets only in entitled projects ({} vs {"entitled": true}).
		if gc, ok := v["geminiConfig"].(map[string]interface{}); ok {
			delete(gc, "entitled")
			if len(gc) == 0 {
				delete(v, "geminiConfig")
			}
		}
		delete(v, "subscriptionType")
		if iu, ok := v["initialUser"].(map[string]interface{}); ok {
			delete(iu, "password")
		}
		if name, ok := v["name"].(string); ok && strings.Contains(name, "/locations/") && strings.Contains(name, "/clusters/") && strings.Contains(name, "/instances/") && strings.Index(name, "/clusters/") < strings.Index(name, "/instances/") {
			// activationPolicy is populated in mockgcp/mockalloydb/instance.go; stripped here only
			// because legacy pre-2026 alloydbinstance _http.log recordings predate it.
			delete(v, "activationPolicy")
			// gcaConfig is populated as {} in mockgcp/mockalloydb/instance.go; stripped here because
			// legacy pre-2026 recordings predate it and gcaConfig.gcaEntitlement varies by project entitlement.
			delete(v, "gcaConfig")
			// Returned by real GCP on AlloyDB instances, but not yet present in the vendored
			// cloud.google.com/go/alloydb/apiv1beta/alloydbpb.Instance protobuf (v1.31.0).
			delete(v, "maintenanceVersionName")
			delete(v, "observabilityInstanceInfo")
			delete(v, "queryInsightsInfo")
			if pic, ok := v["pscInstanceConfig"].(map[string]interface{}); ok {
				if acs, ok := pic["pscAutoConnections"].([]interface{}); ok {
					for _, item := range acs {
						if ac, ok := item.(map[string]interface{}); ok {
							// Returned by real GCP, but not yet present in alloydbpb.Instance_PscAutoConnectionConfig (v1.31.0).
							delete(ac, "serviceConnectionPolicyCreationState")
						}
					}
				}
			}
			if nodes, ok := v["nodes"].([]interface{}); ok {
				standbyZoneRegex := regexp.MustCompile(`-[a-z]$`)
				for _, item := range nodes {
					if node, ok := item.(map[string]interface{}); ok {
						// Returned by real GCP, but not yet present in alloydbpb.Instance_Node (v1.31.0).
						delete(node, "isHotStandby")
						// On REGIONAL primary instances, real GCP dynamically chooses the standby zone.
						if _, hasWritable := v["writableNode"]; hasWritable {
							if z, ok := node["zoneId"].(string); ok {
								node["zoneId"] = standbyZoneRegex.ReplaceAllString(z, "-c")
							}
						}
					}
				}
			}
		}

		// Normalize empty LRO response payloads (e.g., from mock Delete operations returning Empty, but real returns nothing)
		if resp, ok := v["response"].(map[string]interface{}); ok {
			if len(resp) == 0 || (len(resp) == 1 && resp["@type"] == "type.googleapis.com/google.protobuf.Empty") {
				delete(v, "response")
			}
		}
		delete(v, "selfLink")
		delete(v, "internalMetadata")
		delete(v, "availableCpuPlatforms")
		delete(v, "supportsPzs")
		if _, ok := v["family"]; ok {
			delete(v, "name")
		}
		if rc, ok := v["responseCode"]; ok {
			if f, ok := rc.(float64); ok {
				switch f {
				case 1:
					v["responseCode"] = "MOVED_PERMANENTLY_DEFAULT"
				case 2:
					v["responseCode"] = "FOUND"
				case 3:
					v["responseCode"] = "SEE_OTHER"
				case 4:
					v["responseCode"] = "TEMPORARY_REDIRECT"
				case 5:
					v["responseCode"] = "PERMANENT_REDIRECT"
				}
			}
		}
		if act, ok := v["action"]; ok {
			if f, ok := act.(float64); ok {
				switch f {
				case 1:
					v["action"] = "ALLOW"
				case 2:
					v["action"] = "DENY"
				}
			}
		}
		if split, ok := v["split"].(map[string]interface{}); ok {
			if sb, ok := split["shardBy"]; ok {
				if f, ok := sb.(float64); ok {
					switch f {
					case 1:
						split["shardBy"] = "COOKIE"
					case 2:
						split["shardBy"] = "IP"
					case 3:
						split["shardBy"] = "RANDOM"
					}
				}
			}
			if allocs, ok := split["allocations"].(map[string]interface{}); ok {
				for k, val := range allocs {
					if s, ok := val.(string); ok {
						if f, err := strconv.ParseFloat(s, 64); err == nil {
							allocs[k] = f
						}
					}
				}
			}
		}
		if qp, ok := v["queryParameters"].([]interface{}); ok && len(qp) == 0 {
			delete(v, "queryParameters")
		}
		if dest, ok := v["destinations"].([]interface{}); ok && len(dest) == 0 {
			delete(v, "destinations")
		}
		if m, ok := v["matches"].([]interface{}); ok && len(m) == 0 {
			delete(v, "matches")
		}
		if headers, ok := v["headers"].([]interface{}); ok && len(headers) == 0 {
			delete(v, "headers")
		}
		if disabled, ok := v["disabled"].(bool); ok && !disabled {
			delete(v, "disabled")
		}
		if allowCredentials, ok := v["allowCredentials"].(bool); ok && !allowCredentials {
			delete(v, "allowCredentials")
		}
		if ignoreCase, ok := v["ignoreCase"].(bool); ok && !ignoreCase {
			delete(v, "ignoreCase")
		}
		if invertMatch, ok := v["invertMatch"].(bool); ok && !invertMatch {
			delete(v, "invertMatch")
		}
		if presentMatch, ok := v["presentMatch"].(bool); ok && !presentMatch {
			delete(v, "presentMatch")
		}
		if httpsRedirect, ok := v["httpsRedirect"].(bool); ok && !httpsRedirect {
			delete(v, "httpsRedirect")
		}
		if stripQuery, ok := v["stripQuery"].(bool); ok && !stripQuery {
			delete(v, "stripQuery")
		}
		if _, isOp := v["operationType"]; isOp {
			v["name"] = "operations/${operationID}"
			delete(v, "metadata")
			if status, ok := v["status"].(string); ok && status == "PENDING" {
				v["status"] = "RUNNING"
			}
			if opType, ok := v["operationType"].(string); ok && opType == "UPGRADE_NODES" {
				delete(v, "operationType")
			}
		} else if name, ok := v["name"].(string); ok && (strings.Contains(name, "operation") || strings.Contains(name, "/operations/")) {
			v["name"] = "operations/${operationID}"
			delete(v, "metadata")
			if status, ok := v["status"].(string); ok && status == "PENDING" {
				v["status"] = "RUNNING"
			}
		}
		if kind, ok := v["kind"].(string); ok && kind == "sql#instance" {
			delete(v, "dnsNames")
			delete(v, "geminiConfig")
			if settings, ok := v["settings"].(map[string]interface{}); ok {
				if backupConfig, ok := settings["backupConfiguration"].(map[string]interface{}); ok {
					delete(backupConfig, "backupTier")
					// Real GCP recordings from early 2026 return replicationLogArchivingEnabled=false for
					// Postgres instances with backups disabled; newer recordings omit it.
					if rla, ok := backupConfig["replicationLogArchivingEnabled"].(bool); ok && !rla {
						delete(backupConfig, "replicationLogArchivingEnabled")
					}
				}
			}
		}
		if kind, ok := v["kind"].(string); ok && kind == "sql#usersList" {
			if items, ok := v["items"].([]interface{}); ok {
				for _, item := range items {
					if m, ok := item.(map[string]interface{}); ok {
						delete(m, "passwordPolicy")
					}
				}
			}
		}
		if kind, ok := v["kind"].(string); ok && kind == "sql#backupRun" {
			// databaseVersion and maxChargeableBytes are returned by real GCP but not in cloud_sql_resources v1beta4.BackupRun protobuf.
			delete(v, "databaseVersion")
			delete(v, "maxChargeableBytes")
			delete(v, "enqueuedTime")
			delete(v, "windowStartTime")
		}
		if bc, ok := v["backupContext"].(map[string]interface{}); ok {
			delete(bc, "backupId")
		}
		if kind, ok := v["kind"].(string); ok && kind == "compute#backendService" {
			delete(v, "port")
			delete(v, "portName")
			delete(v, "protocol")
		}
		if kind, ok := v["kind"].(string); ok && kind == "compute#instanceGroupManager" {
			delete(v, "baseInstanceName")
			delete(v, "creationTimestamp")
			delete(v, "currentActions")
			delete(v, "fingerprint")
			delete(v, "id")
			delete(v, "instanceGroup")
			delete(v, "instanceTemplate")
			delete(v, "name")
			delete(v, "selfLink")
			delete(v, "status")
			delete(v, "targetSize")
			delete(v, "updatePolicy")
			delete(v, "zone")
			delete(v, "region")
			delete(v, "listManagedInstancesResults")
			delete(v, "satisfiesPzs")
			delete(v, "serviceAccount")
			delete(v, "standbyPolicy")
			delete(v, "distributionPolicy")
			delete(v, "allInstancesConfig")
			delete(v, "autoHealingPolicies")
			delete(v, "versions")
			delete(v, "description")
			delete(v, "namedPorts")
			delete(v, "statefulPolicy")
			delete(v, "targetSizePolicy")
			delete(v, "targetStoppedSize")
			delete(v, "targetSuspendedSize")
			if policy, ok := v["instanceLifecyclePolicy"].(map[string]interface{}); ok {
				delete(policy, "onFailedHealthCheck")
				delete(policy, "onRepair")
			}
		}
		if kind, ok := v["kind"].(string); ok && kind == "compute#network" {
			delete(v, "subnetworks")
			delete(v, "peerings")
			delete(v, "routingConfig")
		}
		if kind, ok := v["kind"].(string); ok && kind == "compute#subnetwork" {
			delete(v, "allowSubnetCidrRoutesOverlap")
			delete(v, "enableFlowLogs")
			delete(v, "stackType")
		}
		if kind, ok := v["kind"].(string); ok && kind == "storage#objects" {
			delete(v, "prefixes")
		}
		if _, isCluster := v["monitoringService"]; isCluster {
			delete(v, "currentMasterVersion")
			delete(v, "currentNodeVersion")
			delete(v, "initialClusterVersion")
			delete(v, "releaseChannel")
			delete(v, "currentNodeCount")
			delete(v, "nodeCreationConfig")
			delete(v, "controlPlaneEgress")
			delete(v, "master")
			delete(v, "privateCluster")
			delete(v, "anonymousAuthenticationConfig")
			delete(v, "ipAllocationPolicy")
			delete(v, "masterAuth")
			delete(v, "controlPlaneEndpointsConfig")
			delete(v, "addonsConfig")
			delete(v, "zone")
			delete(v, "instanceGroupUrls")
			delete(v, "locations")
		}
		if cluster, ok := v["cluster"].(map[string]interface{}); ok {
			delete(cluster, "initialClusterVersion")
		}
		if softwareConfig, ok := v["softwareConfig"].(map[string]interface{}); ok {
			if iv, ok := softwareConfig["imageVersion"].(string); ok && strings.HasPrefix(iv, "composer-") {
				softwareConfig["imageVersion"] = regexp.MustCompile(`-build\.\d+$`).ReplaceAllString(iv, "-build.XX")
			}
		}
		if config, ok := v["config"].(map[string]interface{}); ok {
			if containerdConfig, ok := config["containerdConfig"].(map[string]interface{}); ok {
				delete(containerdConfig, "privateRegistryAccessConfig")
			}
		}
		if containerdConfig, ok := v["containerdConfig"].(map[string]interface{}); ok {
			delete(containerdConfig, "privateRegistryAccessConfig")
		}
		if kubelet, ok := v["kubeletConfig"].(map[string]interface{}); ok {
			delete(kubelet, "maxParallelImagePulls")
		}
		if _, isProcessor := v["processorVersionAliases"]; isProcessor {
			if state, ok := v["state"].(float64); ok {
				switch state {
				case 1:
					v["state"] = "ENABLED"
				case 2:
					v["state"] = "DISABLED"
				case 3:
					v["state"] = "ENABLING"
				case 4:
					v["state"] = "DISABLING"
				case 5:
					v["state"] = "CREATING"
				case 6:
					v["state"] = "FAILED"
				case 7:
					v["state"] = "DELETING"
				}
			}
		}
		if _, isDnsAuth := v["dnsResourceRecord"]; isDnsAuth {
			if t, ok := v["type"].(float64); ok && t == 1 {
				v["type"] = "FIXED_RECORD"
			}
			if rec, ok := v["dnsResourceRecord"].(map[string]interface{}); ok {
				if data, ok := rec["data"].(string); ok && (data == "authorize.certificatemanager.goog." || data == "dns-resource-record-data-placeholder") {
					rec["data"] = "_NORMALIZED_DNS_DATA_"
				}
				if name, ok := rec["name"].(string); ok {
					rec["name"] = regexp.MustCompile(`_acme-challenge\.[^.]+\.`).ReplaceAllString(name, "_acme-challenge._NORMALIZED_DOMAIN_.")
				}
			}
		}
		if _, hasNodePools := v["nodePools"]; hasNodePools {
			delete(v, "nodePools")
			delete(v, "nodeConfig")
			delete(v, "networkConfig")
			delete(v, "instanceGroupUrls")
			delete(v, "locations")
		}
		if _, isNodePool := v["initialNodeCount"]; isNodePool || v["upgradeSettings"] != nil || v["podIpv4CidrSize"] != nil || (v["management"] != nil && v["maxPodsConstraint"] != nil) {
			delete(v, "etag")
			delete(v, "kubeletCertInfo")
			delete(v, "initialNodeCount")
			delete(v, "autoscaling")
			delete(v, "upgradeSettings")
			delete(v, "locations")
			delete(v, "version")
			if cfg, ok := v["config"].(map[string]interface{}); ok {
				delete(cfg, "nodeImageConfig")
				delete(cfg, "taints")
			}
			if nc, ok := v["networkConfig"].(map[string]interface{}); ok {
				delete(nc, "networkTierConfig")
				delete(nc, "podIpv4RangeUtilization")
				if pr, ok := nc["podRange"].(string); ok {
					nc["podRange"] = regexp.MustCompile(`gke-.*-pods-[0-9a-f]{8}`).ReplaceAllString(pr, "gke-normalized-pods-7b2f8c84")
				}
			}
		}
		// Normalize GKE instanceGroupUrls to always have only the first element to avoid zonal count drift
		if igUrls, ok := v["instanceGroupUrls"].([]interface{}); ok && len(igUrls) > 1 {
			v["instanceGroupUrls"] = igUrls[:1]
		}
		// Normalize GKE locations to always have only the first element to avoid zonal count drift
		if locs, ok := v["locations"].([]interface{}); ok && len(locs) > 1 {
			v["locations"] = locs[:1]
		}
		if auto, ok := v["autoCreateSubnetworks"].(bool); ok && auto {
			if _, hasSubnets := v["subnetworks"]; hasSubnets {
				v["subnetworks"] = []interface{}{"https://www.googleapis.com/compute/v1/projects/_project_/regions/_all_/subnetworks/_auto_"}
			}
		}
		if ula, ok := v["enableUlaInternalIpv6"].(bool); ok && !ula {
			delete(v, "enableUlaInternalIpv6")
		}
		if enc, ok := v["encryptedInterconnectRouter"].(bool); ok && !enc {
			delete(v, "encryptedInterconnectRouter")
		}
		if timeout, ok := v["effectiveTcpTimeWaitTimeoutSec"].(float64); ok && timeout == 120 {
			delete(v, "effectiveTcpTimeWaitTimeoutSec")
		}
		if desc, ok := v["description"].(string); ok && desc == "" {
			delete(v, "description")
		}
		if am, ok := v["applicationMatcher"].(string); ok && am == "" {
			delete(v, "applicationMatcher")
		}
		if tie, ok := v["tlsInspectionEnabled"].(bool); ok && !tie {
			delete(v, "tlsInspectionEnabled")
		}
		if tip, ok := v["tlsInspectionPolicy"].(string); ok && tip == "" {
			delete(v, "tlsInspectionPolicy")
		}
		if preview, ok := v["preview"].(bool); ok && !preview {
			delete(v, "preview")
		}
		if dyn, ok := v["enableDynamicPortAllocation"].(bool); ok && !dyn {
			delete(v, "enableDynamicPortAllocation")
		}
		if state, ok := v["state"].(string); ok && state == "READY" && v["kind"] == "compute#subnetwork" {
			delete(v, "state")
		}
		if slice, ok := v["drainNatIps"].([]interface{}); ok && len(slice) == 0 {
			delete(v, "drainNatIps")
		}
		if slice, ok := v["natIps"].([]interface{}); ok && len(slice) == 0 {
			delete(v, "natIps")
		}
		if slice, ok := v["nats"].([]interface{}); ok && len(slice) == 0 {
			delete(v, "nats")
		}
		if v["logConfig"] == nil {
			delete(v, "logConfig")
		}
		if slice, ok := v["customTlsFeatures"].([]interface{}); ok && len(slice) == 0 {
			delete(v, "customTlsFeatures")
		}
		if val, ok := v["trustConfig"].(string); ok && val == "" {
			delete(v, "trustConfig")
		}
		if val, ok := v["icmpIdleTimeoutSec"].(float64); ok && val == 30 {
			delete(v, "icmpIdleTimeoutSec")
		}
		if val, ok := v["udpIdleTimeoutSec"].(float64); ok && val == 30 {
			delete(v, "udpIdleTimeoutSec")
		}
		if val, ok := v["tcpTransitoryIdleTimeoutSec"].(float64); ok && val == 30 {
			delete(v, "tcpTransitoryIdleTimeoutSec")
		}
		if val, ok := v["tcpEstablishedIdleTimeoutSec"].(float64); ok && val == 1200 {
			delete(v, "tcpEstablishedIdleTimeoutSec")
		}
		if val, ok := v["tcpTimeWaitTimeoutSec"].(float64); ok && (val == 120 || val == 0) {
			delete(v, "tcpTimeWaitTimeoutSec")
		}
		if tier, ok := v["autoNetworkTier"].(string); ok && tier == "PREMIUM" {
			delete(v, "autoNetworkTier")
		}
		if rangeStr, ok := v["internalIpv6Range"].(string); ok && strings.HasPrefix(rangeStr, "fd") {
			v["internalIpv6Range"] = "fd00:0000:0000:0:0:0:0:0/48"
		}
		if _, isDataprocCluster := v["clusterName"]; isDataprocCluster {
			delete(v, "metrics")
			delete(v, "hdfsMetrics")
			delete(v, "yarnMetrics")
			if labels, ok := v["labels"].(map[string]interface{}); ok {
				// todo: handle service default Labels in direct controller
				delete(labels, "goog-dataproc-cluster-create-timestamp")
			}
			if config, ok := v["config"].(map[string]interface{}); ok {
				if gce, ok := config["gceClusterConfig"].(map[string]interface{}); ok {
					// todo: resourceManagerTags does not exist in proto, but `Tags` exist. Are they the same?
					delete(gce, "resourceManagerTags")
					// zone(i.e., us-central1-a) is auto assigned when not specified
					delete(gce, "zoneUri")
				}
				if software, ok := config["softwareConfig"].(map[string]interface{}); ok {
					// some properties are service generated
					delete(software, "properties")
					// different resources have different component imageVersion in addition to the main version
					// todo: normalize imageVersion
					delete(software, "imageVersion")
				}
				normalizeDataprocWorkerConfig(config["masterConfig"])
				normalizeDataprocWorkerConfig(config["workerConfig"])
				normalizeDataprocWorkerConfig(config["secondaryWorkerConfig"])
				if swc, ok := config["secondaryWorkerConfig"].(map[string]interface{}); ok {
					// output-only or unsupported fields
					delete(swc, "managedGroupConfig")
					delete(swc, "startupConfig")
					if ifp, ok := swc["instanceFlexibilityPolicy"].(map[string]interface{}); ok {
						delete(ifp, "instanceMachineTypes")
						delete(ifp, "instanceSelectionResults")
					}
				}
				if auxNodeGroups, ok := config["auxiliaryNodeGroups"].([]interface{}); ok {
					for _, item := range auxNodeGroups {
						if auxGroup, ok := item.(map[string]interface{}); ok {
							if ng, ok := auxGroup["nodeGroup"].(map[string]interface{}); ok {
								normalizeDataprocWorkerConfig(ng["nodeGroupConfig"])
								if ngc, ok := ng["nodeGroupConfig"].(map[string]interface{}); ok {
									delete(ngc, "managedGroupConfig")
								}
							}
						}
					}
				}
			}
		}
		if _, isNodeGroup := v["roles"]; isNodeGroup {
			normalizeDataprocWorkerConfig(v["nodeGroupConfig"])
			if ngc, ok := v["nodeGroupConfig"].(map[string]interface{}); ok {
				delete(ngc, "managedGroupConfig")
			}
		}
		// output-only field
		// todo: need to normalize its value in logs and re-generate
		delete(v, "effectiveMaintenanceVersion")
		delete(v, "availableMaintenanceVersions")
		// currently unsupported in CRD
		// todo: recover fields once they are supported
		delete(v, "satisfiesPzi")
		delete(v, "satisfiesPzs")
		if serverCaMode, ok := v["serverCaMode"].(float64); ok && serverCaMode == 0 {
			delete(v, "serverCaMode")
		}
		delete(v, "clusterEndpoints")
		delete(v, "cluster_endpoints")

		if zdc, ok := v["zoneDistributionConfig"].(map[string]interface{}); ok {
			zones, ok := zdc["zones"].([]interface{})
			if !ok || len(zones) == 0 {
				if az, ok := zdc["activeZones"].([]interface{}); ok && len(az) > 1 {
					if firstZone, ok := az[0].(string); ok {
						if lastDash := strings.LastIndex(firstZone, "-"); lastDash != -1 {
							loc := firstZone[:lastDash]
							if len(az) == 2 {
								zdc["activeZones"] = []interface{}{loc + "-a", loc + "-b"}
							} else if len(az) == 3 {
								zdc["activeZones"] = []interface{}{loc + "-a", loc + "-b", loc + "-c"}
							}
						}
					}
				}
			}
		}

		// DNSResponsePolicy specific normalization for alignment differences between mock and real GCP responses
		if v["kind"] == "dns#responsePolicy" {
			if slice, ok := v["gkeClusters"].([]interface{}); ok && len(slice) == 0 {
				delete(v, "gkeClusters")
			}
			if slice, ok := v["networks"].([]interface{}); ok && len(slice) == 0 {
				delete(v, "networks")
			}
			delete(v, "description")
		}
		for k, val := range v {
			v[k] = normalizeRepresentation(val)
		}
		return v
	case []interface{}:
		for i, item := range v {
			v[i] = normalizeRepresentation(item)
		}
		sort.SliceStable(v, func(i, j int) bool {
			si, _ := json.Marshal(v[i])
			sj, _ := json.Marshal(v[j])
			return string(si) < string(sj)
		})
		return v
	case string:
		v = strings.ReplaceAll(v, "${projectNumber}", "${projectId}")
		if strings.HasPrefix(v, "Started instance in ") {
			v = "Started instance in 8.18s."
		}
		if strings.HasPrefix(v, "Imported container image") {
			v = "Imported container image."
		}
		if strings.HasPrefix(v, "System will retry after ") {
			v = "System will retry after 00:05 from lastTransitionTime for polling interval"
		}
		if strings.Contains(v, "/contacts/") {
			re := regexp.MustCompile(`/contacts/[0-9]+`)
			v = re.ReplaceAllString(v, "/contacts/${contactID}")
		}
		if strings.Contains(v, "/deviceSessions/") {
			re := regexp.MustCompile(`/deviceSessions/session-[a-z0-9]+`)
			v = re.ReplaceAllLiteralString(v, "/deviceSessions/session-${uniqueId}")
		}
		if strings.Contains(v, "/forwardingRules/") {
			re := regexp.MustCompile(`/forwardingRules/[^/]+`)
			v = re.ReplaceAllString(v, "/forwardingRules/${forwardingRuleID}")
		}
		if strings.Contains(v, "/revisions/") {
			re := regexp.MustCompile(`/revisions/[a-f0-9]+`)
			v = re.ReplaceAllString(v, "/revisions/00000000")
		}
		if strings.HasPrefix(v, "projects/projects/") {
			v = v[len("projects/"):]
		}
		if idx := strings.Index(v, "projects/"); idx != -1 && (strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "/") || strings.HasPrefix(v, "projects/")) {
			return "projects/" + v[idx+len("projects/"):]
		}
		return v
	default:
		return obj
	}
}

func normalizeDataprocWorkerConfig(cfg interface{}) {
	m, ok := cfg.(map[string]interface{})
	if !ok {
		return
	}
	delete(m, "managedGroupConfig")
	delete(m, "startupConfig")
	delete(m, "instanceNames")
	if disk, ok := m["diskConfig"].(map[string]interface{}); ok {
		if _, ok := disk["bootDiskType"]; ok {
			disk["bootDiskType"] = "pd-standard"
		}
	}
	// zone(i.e., us-central1-a) is auto assigned when not specified
	delete(m, "machineTypeUri")
}

func getGVKFromYAML(path string) (schema.GroupVersionKind, error) {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return schema.GroupVersionKind{}, err
	}
	var u unstructured.Unstructured
	if err := yaml.Unmarshal(bytes, &u); err != nil {
		return schema.GroupVersionKind{}, err
	}
	return u.GroupVersionKind(), nil
}

func getPrimaryKind(path string) (string, error) {
	gvk, err := getGVKFromYAML(path)
	if err != nil {
		return "", err
	}
	return gvk.Kind, nil
}

func getDependencyKinds(path string) (map[string]string, error) {
	bytes, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	depKinds := make(map[string]string)
	// Split by "---" to support multi-document YAML files
	docs := strings.Split(string(bytes), "\n---")
	for _, doc := range docs {
		doc = strings.TrimSpace(doc)
		if doc == "" {
			continue
		}
		var u unstructured.Unstructured
		if err := yaml.Unmarshal([]byte(doc), &u); err != nil {
			// Some files might have comments or other non-YAML content, or split issues
			continue
		}
		kind := u.GetKind()
		if kind == "Project" || kind == "Folder" || kind == "Organization" {
			continue
		}
		name := u.GetName()
		if len(name) >= 3 {
			depKinds[name] = kind
		}
		if resourceID, _, _ := unstructured.NestedString(u.Object, "spec", "resourceID"); len(resourceID) >= 3 {
			depKinds[resourceID] = kind
		}
		for _, ph := range getPlaceholdersForKind(kind) {
			depKinds[ph] = kind
		}
	}
	return depKinds, nil
}

func getPlaceholdersForKind(kind string) []string {
	switch kind {
	case "ComputeNetwork":
		return []string{"${networkID}"}
	case "ComputeSubnetwork":
		return []string{"${subnetworkID}"}
	case "ComputeNetworkAttachment":
		return []string{"${networkAttachmentID}"}
	case "ComputeAddress":
		return []string{"${addressID}"}
	case "ComputeForwardingRule":
		return []string{"${forwardingRuleID}"}
	case "ComputeFirewall":
		return []string{"${firewallID}"}
	case "ComputeRouter":
		return []string{"${routerID}"}
	case "ComputeRoute":
		return []string{"${routeID}"}
	case "ComputeDisk":
		return []string{"${diskID}"}
	case "ComputeInstance":
		return []string{"${instanceID}"}
	case "ComputeMachineImage":
		return []string{"${machineImageID}"}
	case "ComputeInstanceTemplate":
		return []string{"${instanceTemplateID}"}
	case "ComputeInstanceGroupManager":
		return []string{"${instanceGroupManagerID}"}
	case "ComputeHealthCheck":
		return []string{"${healthCheckID}"}
	case "ComputeBackendService":
		return []string{"${backendServiceID}"}
	case "ComputeBackendBucket":
		return []string{"${backendBucketID}"}
	case "ComputeURLMap":
		return []string{"${urlMapID}"}
	case "ComputeTargetHTTPProxy":
		return []string{"${targetHttpProxyID}"}
	case "KMSKeyRing":
		return []string{"${kmsKeyRingID}", "${keyRingID}"}
	case "KMSCryptoKey":
		return []string{"${kmsCryptoKeyID}", "${cryptoKeyID}"}
	case "IAMServiceAccount":
		return []string{"${serviceAccountID}", "${serviceAccountEmail}"}
	case "CertificateManagerCertificateMap":
		return []string{"${certificateMapID}"}
	case "CertificateManagerCertificate":
		return []string{"${certificateID}"}
	case "CertificateManagerDNSAuthorization":
		return []string{"${dnsAuthorizationID}"}
	case "HealthcareDataset":
		return []string{"${datasetID}"}
	case "BigQueryJob":
		return []string{"${jobID}"}
	case "DialogflowCXAgent":
		return []string{"${agentID}"}
	case "DialogflowCXFlow", "DialogflowFlow":
		return []string{"${agentID}", "${flowID}"}
	case "DialogflowCXWebhook", "DialogflowWebhook":
		return []string{"${agentID}", "${webhookID}"}
	case "DialogflowCXTool":
		return []string{"${agentID}", "${toolID}"}
	case "DialogflowCXEntityType":
		return []string{"${agentID}", "${entityTypeID}"}
	case "DialogflowCXTransitionRouteGroup":
		return []string{"${agentID}", "${transitionRouteGroupID}"}
	}
	return nil
}

func getKindPrefix(kind string) string {
	prefixes := []string{
		"Bigtable",
		"NetworkSecurity",
		"NetworkServices",
		"Compute",
		"Storage",
		"Spanner",
		"PubSub",
		"KMS",
		"IAM",
		"AlloyDB",
		"BigQuery",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(kind, p) {
			return p
		}
	}
	return ""
}

func trimKindPrefix(kind string) string {
	prefixes := []string{
		"Bigtable",
		"NetworkSecurity",
		"NetworkServices",
		"Compute",
		"Storage",
		"Spanner",
		"PubSub",
		"KMS",
		"IAM",
		"AlloyDB",
		"BigQuery",
	}
	for _, p := range prefixes {
		kind = strings.TrimPrefix(kind, p)
	}
	return kind
}

func filterDependencyEvents(events []httpEvent, depKinds map[string]string, primaryKind string) []httpEvent {
	var filtered []httpEvent
	for _, ev := range events {
		if !isDependencyEvent(ev, depKinds, primaryKind) {
			filtered = append(filtered, ev)
		}
	}
	return filtered
}

func isDependencyEvent(ev httpEvent, depKinds map[string]string, primaryKind string) bool {
	//  tested resource is a virtual resource (i.e. primaryKind == "RedisClusterEndpoint"), any HTTP traffic
	//  containing /clusters/ (the parent RedisCluster) is not treated as dependency traffic and is kept in the comparison.
	if primaryKind == "RedisClusterEndpoint" {
		if strings.Contains(ev.URL, "/clusters/") {
			return false
		}
	}

	isIAM := primaryKind == "IAMPolicy" || primaryKind == "IAMPolicyMember" || primaryKind == "IAMPartialPolicy" || primaryKind == "IAMAuditConfig"

	if !isIAM {
		urlPath := strings.Split(cleanURL(ev.URL), "?")[0]
		segments := strings.Split(urlPath, "/")
		if len(segments) == 3 && (segments[1] == "projects" || segments[1] == "folders" || segments[1] == "organizations" || segments[1] == "billingAccounts") {
			last := segments[2]
			if strings.Contains(last, ":setIamPolicy") ||
				strings.Contains(last, ":getIamPolicy") ||
				strings.Contains(last, ":testIamPermissions") {
				return true
			}
		}
	}

	for depName, kind := range depKinds {
		// If a dependency resource has the same kind as the primary resource under test,
		// we keep all of its events.
		if kind == primaryKind {
			continue
		}

		// Clean the URL to get the path
		urlPath := strings.Split(cleanURL(ev.URL), "?")[0]

		// If the path doesn't contain the dependency name, check if it's a POST or GRPC to create/operate on it
		if !strings.Contains(urlPath, depName) {
			if ev.Method == "POST" && (strings.Contains(ev.RequestBody, depName) || strings.Contains(ev.ResponseBody, depName) || strings.Contains(ev.URL, depName)) {
				return true
			}
			// For gRPC calls, resource creation or setup calls
			// (e.g. /BigtableInstanceAdmin/CreateInstance, /Mirroring/CreateMirroringEndpointGroup) use "GRPC"
			// as the HTTP method and the URL is the RPC method endpoint, which does not contain the
			// resource ID in the path. Instead, the dependency name is contained in the request or response body.
			if ev.Method == "GRPC" {
				parts := strings.Split(ev.URL, "/")
				if len(parts) > 0 {
					rpcMethod := parts[len(parts)-1]
					shortDepKind := trimKindPrefix(kind)
					shortPrimaryKind := trimKindPrefix(primaryKind)
					primaryPrefix := getKindPrefix(primaryKind)
					isPrimaryRPC := strings.Contains(rpcMethod, shortPrimaryKind)
					if primaryPrefix != "" && !strings.Contains(strings.ToLower(ev.URL), strings.ToLower(primaryPrefix)) {
						isPrimaryRPC = false
					}
					if strings.Contains(rpcMethod, shortDepKind) && !isPrimaryRPC && (strings.Contains(ev.RequestBody, depName) || strings.Contains(ev.ResponseBody, depName)) {
						return true
					}
				}
			}
			if ev.Method == "GET" && kind == "RetailCatalog" && strings.HasSuffix(urlPath, "/catalogs") && strings.Contains(ev.ResponseBody, depName) {
				return true
			}
			continue
		}

		// If the path contains depName, check if it is a valid segment (boundary check)
		idx := strings.Index(urlPath, depName)
		if idx == -1 {
			continue
		}

		if idx > 0 {
			before := urlPath[idx-1]
			if before != '/' && before != ':' && before != '=' {
				continue
			}
		}

		suffix := urlPath[idx+len(depName):]
		// If suffix is empty or /, it is the dependency resource itself
		if suffix == "" || suffix == "/" {
			return true
		}

		// If suffix starts with /operations, /locations, or /regions, it's an LRO or location metadata on the dependency itself
		if strings.HasPrefix(suffix, "/operations") || strings.HasPrefix(suffix, "/locations") || strings.HasPrefix(suffix, "/regions") {
			return true
		}

		// If suffix has more than one path segment (i.e. contains a '/' after the first segment),
		// it is a child resource of the dependency, so it belongs to the primary resource under test.
		trimmedSuffix := strings.TrimPrefix(suffix, "/")
		if strings.Contains(trimmedSuffix, "/") {
			if kind == "KMSCryptoKey" && strings.HasPrefix(trimmedSuffix, "cryptoKeyVersions/") && primaryKind != "KMSCryptoKeyVersion" {
				return true
			}
			if kind == "StorageBucket" && strings.HasPrefix(trimmedSuffix, "o/") {
				return true
			}
			continue
		}

		// If the primary resource is NOT an IAM resource, and suffix is an IAM path segment, it is an IAM policy request on the dependency itself
		if !isIAM {
			if strings.HasPrefix(suffix, "/iam") ||
				strings.HasPrefix(suffix, ":setIamPolicy") ||
				strings.HasPrefix(suffix, ":getIamPolicy") ||
				strings.HasPrefix(suffix, ":testIamPermissions") {
				return true
			}
		}

		if isSingletonChildForKind(primaryKind, trimmedSuffix) {
			continue
		}

		// PATCH requests are never part of dependency creation/setup, so they are always kept
		if ev.Method == "PATCH" {
			return false
		}

		// Any other single-segment suffix (e.g. /setLabels) is a custom subresource/action on the dependency itself, so filter it out
		return true
	}
	return false
}

func isSingletonChildForKind(primaryKind, suffix string) bool {
	switch primaryKind {
	case "RetailCompletionConfig":
		return suffix == "completionConfig"
	case "ComputeRoutePolicy":
		return suffix == "getRoutePolicy" || suffix == "updateRoutePolicy" || suffix == "deleteRoutePolicy"
	case "ComputeNamedSet":
		return suffix == "getNamedSet" || suffix == "updateNamedSet" || suffix == "deleteNamedSet"
	}
	return false
}

func TestNormalizeRepresentation_ServicePerimeterEtag(t *testing.T) {
	t.Run("strips etag from ServicePerimeter GET response", func(t *testing.T) {
		// Arrange
		input := map[string]interface{}{
			"name":  "accessPolicies/12345/servicePerimeters/myperimeter",
			"title": "my perimeter",
			"etag":  "abcdef0123A=",
		}
		want := map[string]interface{}{
			"name":  "accessPolicies/12345/servicePerimeters/myperimeter",
			"title": "my perimeter",
		}

		// Act
		got := normalizeRepresentation(input)

		// Assert
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("normalizeRepresentation() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("strips etag from ServicePerimeter nested in LRO response while preserving outer operation fields", func(t *testing.T) {
		// Arrange
		input := map[string]interface{}{
			"name": "operations/accessPolicies/12345/servicePerimeters/myperimeter/create/op-1",
			"etag": "outer-etag",
			"response": map[string]interface{}{
				"@type": "type.googleapis.com/google.identity.accesscontextmanager.v1.ServicePerimeter",
				"name":  "accessPolicies/12345/servicePerimeters/myperimeter",
				"title": "my perimeter",
				"etag":  "abcdef0123A=",
			},
		}
		want := map[string]interface{}{
			"name": "operations/${operationID}",
			"etag": "outer-etag",
			"response": map[string]interface{}{
				"@type": "type.googleapis.com/google.identity.accesscontextmanager.v1.ServicePerimeter",
				"name":  "accessPolicies/12345/servicePerimeters/myperimeter",
				"title": "my perimeter",
			},
		}

		// Act
		got := normalizeRepresentation(input)

		// Assert
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("normalizeRepresentation() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("preserves etag on AccessPolicy", func(t *testing.T) {
		// Arrange
		input := map[string]interface{}{
			"name":  "accessPolicies/12345",
			"title": "default policy",
			"etag":  "policy-etag-123",
		}
		want := map[string]interface{}{
			"name":  "accessPolicies/12345",
			"title": "default policy",
			"etag":  "policy-etag-123",
		}

		// Act
		got := normalizeRepresentation(input)

		// Assert
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("normalizeRepresentation() mismatch (-want +got):\n%s", diff)
		}
	})

	t.Run("normalizes compute operation delete to compute.instanceGroupManagers.delete for instanceGroupManagers", func(t *testing.T) {
		// Arrange
		input := map[string]interface{}{
			"kind":          "compute#operation",
			"name":          "operations/operation-12345",
			"operationType": "delete",
			"targetLink":    "https://www.googleapis.com/compute/v1/projects/my-project/regions/us-central1/instanceGroupManagers/my-igm",
		}
		want := map[string]interface{}{
			"kind":          "compute#operation",
			"name":          "operations/${operationID}",
			"operationType": "compute.instanceGroupManagers.delete",
		}

		// Act
		got := normalizeRepresentation(input)

		// Assert
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("normalizeRepresentation() mismatch (-want +got):\n%s", diff)
		}
	})
}
