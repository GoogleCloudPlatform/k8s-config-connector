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
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/config/tests/samples/create"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cli/cmd"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/controller"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	testvariable "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture/variable"
	kccyaml "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/yaml"

	"github.com/google/go-cmp/cmp"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

type SkippableLogEntries struct {
	SkipCheck bool // not sent to CompareGoldenFile
	Entries   []*test.LogEntry
}

// TestE2EScript runs a Scenario test that runs step-by-step.
// See testdata/scenarios/README.md for more information.
func TestE2EScript(t *testing.T) {
	if os.Getenv("RUN_E2E") == "" {
		t.Skip("RUN_E2E not set; skipping")
	}

	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	t.Cleanup(func() {
		cancel()
	})

	type gvkNN struct {
		gvk schema.GroupVersionKind
		nn  types.NamespacedName
	}

	logCheckTimeout := 10 * time.Second
	t.Run("scenarios", func(t *testing.T) {
		scenarioDir := "testdata/scenarios"
		scenarioPaths := findScripts(t, scenarioDir)

		for _, scenarioPath := range scenarioPaths {
			scenarioPath := scenarioPath

			t.Run(scenarioPath, func(t *testing.T) {
				if os.Getenv("SKIP_ALL") != "" {
					t.Skip("SKIP_ALL is set")
				}
				uniqueID := testvariable.NewUniqueID()
				folderID := ""

				var harnessOptions []create.HarnessOption

				// Quickly load the sample with a dummy project, just to see if we should skip it
				{
					dummy := loadScript(t, filepath.Join(scenarioDir, scenarioPath), uniqueID, testgcp.GCPProject{ProjectID: "test-skip", ProjectNumber: 123456789})
					create.MaybeSkip(t, dummy.Name, dummy.Objects)

					// Record the CRDs we will use, for faster testing
					keepCRDs := map[schema.GroupKind]bool{}
					for _, obj := range dummy.Objects {
						keepCRDs[obj.GroupVersionKind().GroupKind()] = true
					}
					harnessOptions = append(harnessOptions, buildCRDFilter(keepCRDs))
				}

				h := create.NewHarness(ctx, t, harnessOptions...)
				project := h.Project
				script := loadScript(t, filepath.Join(scenarioDir, scenarioPath), uniqueID, project)

				create.SetupNamespacesAndApplyDefaults(h, script.Objects, project)

				var objectsToDelete []*unstructured.Unstructured
				t.Cleanup(func() {
					create.DeleteResources(h, create.CreateDeleteTestOptions{Create: objectsToDelete, DeleteInOrder: true})
				})

				var eventsByStep []*SkippableLogEntries
				eventsBeforeCount := len(h.Events.GetHTTPEvents())
				captureHTTPLogEvents := func(skip bool, deferCapture bool) {
					var stepEvents []*test.LogEntry
					allEvents := h.Events.GetHTTPEvents()
					if !deferCapture {
						for i := eventsBeforeCount; i < len(allEvents); i++ {
							stepEvents = append(stepEvents, allEvents[i])
						}
					}
					eventsByStep = append(eventsByStep, &SkippableLogEntries{
						SkipCheck: skip || deferCapture,
						Entries:   stepEvents,
					})
					if !deferCapture {
						eventsBeforeCount = len(allEvents)
					}
				}

				// tracks all applied objects (in order, to avoid deletion dependency-ordering issues)
				appliedObjects := []*unstructured.Unstructured{}

				for i, obj := range script.Objects {
					stepStart := time.Now()
					testCommand := ""
					v, ok := obj.Object["TEST"]
					if ok {
						testCommand = v.(string)
					}
					if testCommand == "" {
						testCommand = "APPLY"
					}

					t.Logf("***/Step %d: %s %s %s/%s", i, testCommand, obj.GroupVersionKind().Kind, obj.GetNamespace(), obj.GetName())

					deferHTTPLog := false
					v, ok = obj.Object["DEFER-HTTP-LOG"]
					if ok {
						deferHTTPLog = v.(bool)
					}

					if obj.GroupVersionKind().Kind == "RunCLI" {
						argsObjects := obj.Object["args"].([]any)
						var args []string
						for _, arg := range argsObjects {
							args = append(args, arg.(string))
						}
						baseOutputPath := filepath.Join(script.SourceDir, fmt.Sprintf("_cli-%d-", i))
						runCLI(h, args, uniqueID, baseOutputPath)
						captureHTTPLogEvents(true, deferHTTPLog)
						t.Logf("***/Step %d finished in %v", i, time.Since(stepStart))
						continue
					}

					if obj.GroupVersionKind().Kind == "MockGCPBackdoor" {
						if h.MockGCP != nil {
							service, _, _ := unstructured.NestedString(obj.Object, "service")
							verb, _, _ := unstructured.NestedString(obj.Object, "verb")

							if err := h.MockGCP.RunTestCommand(ctx, service, verb); err != nil {
								h.Fatalf("running test command: %v", err)
							}
						} else {
							t.Logf("skipping MockGCPBackdoor command, because not running against mockgcp")
						}

						captureHTTPLogEvents(false, deferHTTPLog)
						t.Logf("***/Step %d finished in %v", i, time.Since(stepStart))
						continue
					}

					// SystemRun lets KCC run for a while to observe/gather HTTP logs
					if obj.GroupVersionKind().Kind == "SystemRun" {
						var waitTimeout time.Duration
						if cmd, ok, _ := unstructured.NestedString(obj.Object, "command"); ok {
							if strings.HasPrefix(cmd, "sleep ") {
								secStr := strings.TrimPrefix(cmd, "sleep ")
								if sec, err := strconv.Atoi(secStr); err == nil {
									waitTimeout = time.Duration(sec) * time.Second
								}
							}
						}
						if d, ok, _ := unstructured.NestedInt64(obj.Object, "duration"); ok {
							waitTimeout = time.Duration(d) * time.Second
						} else if d, ok, _ := unstructured.NestedFloat64(obj.Object, "duration"); ok {
							waitTimeout = time.Duration(d * float64(time.Second))
						}
						if durationString, ok, _ := unstructured.NestedString(obj.Object, "duration"); ok {
							d, err := time.ParseDuration(durationString)
							if err != nil {
								h.Fatalf("failed to parse duration %q: %v", durationString, err)
							}
							waitTimeout = d
						}
						if h.MockGCP != nil {
							timeoutChan := time.After(waitTimeout)
							ticker := time.NewTicker(30 * time.Second)

							for {
								stopWaiting := false
								select {
								case <-timeoutChan:
									t.Logf("finished waiting for http log collection")
									stopWaiting = true
									break
								case <-ticker.C:
									t.Logf("waiting for http log collection")
								}
								if stopWaiting {
									break
								}
							}
							ticker.Stop()

						} else {
							t.Logf("sleeping for %v for SystemRun", waitTimeout)
							time.Sleep(waitTimeout)
						}

						captureHTTPLogEvents(true, deferHTTPLog)
						t.Logf("***/Step %d finished in %v", i, time.Since(stepStart))
						continue
					}

					if obj.GroupVersionKind().Kind == "HTTPRequest" {
						method, _, _ := unstructured.NestedString(obj.Object, "method")
						if method == "" {
							method = "GET"
						}
						urlStr, _, _ := unstructured.NestedString(obj.Object, "url")
						bodyStr, _, _ := unstructured.NestedString(obj.Object, "body")
						waitForOperation := method != "GET"
						if v, ok, _ := unstructured.NestedBool(obj.Object, "waitForOperation"); ok {
							waitForOperation = v
						}
						waitTimeout := 5 * time.Minute
						if d, ok, _ := unstructured.NestedString(obj.Object, "timeout"); ok {
							if parsed, err := time.ParseDuration(d); err == nil {
								waitTimeout = parsed
							}
						}

						// Substitute ${projectId} and ${uniqueId}
						urlStr = strings.ReplaceAll(urlStr, "${projectId}", project.ProjectID)
						urlStr = strings.ReplaceAll(urlStr, "${uniqueId}", uniqueID)
						bodyStr = strings.ReplaceAll(bodyStr, "${projectId}", project.ProjectID)
						bodyStr = strings.ReplaceAll(bodyStr, "${uniqueId}", uniqueID)

						httpClient := h.GCPHTTPClient()

						var respBytes []byte

						// For GET with assertions, poll until assertions pass or timeout expires.
						// For non-GET or unasserted GET, execute once.
						shouldPoll := method == "GET"
						if _, hasAssertions := obj.Object["assertBodyContains"]; !hasAssertions {
							shouldPoll = false
						}

						if shouldPoll {
							waitCtx, cancel := context.WithTimeout(ctx, waitTimeout)
							defer cancel()
							pollErr := wait.PollUntilContextCancel(waitCtx, 2*time.Second, true, func(ctx context.Context) (bool, error) {
								var reqBody io.Reader
								if bodyStr != "" {
									reqBody = strings.NewReader(bodyStr)
								}
								req, err := http.NewRequestWithContext(ctx, method, urlStr, reqBody)
								if err != nil {
									return false, err
								}
								resp, err := httpClient.Do(req)
								if err != nil {
									return false, nil
								}
								defer resp.Body.Close()
								respBytes, err = io.ReadAll(resp.Body)
								if err != nil {
									return false, nil
								}
								if resp.StatusCode < 200 || resp.StatusCode >= 300 {
									return false, nil
								}
								if expectedStatus, ok, _ := unstructured.NestedInt64(obj.Object, "assertStatus"); ok {
									if int64(resp.StatusCode) != expectedStatus {
										return false, nil
									}
								}
								if assertContains, ok, _ := unstructured.NestedStringSlice(obj.Object, "assertBodyContains"); ok {
									for _, s := range assertContains {
										s = strings.ReplaceAll(s, "${projectId}", project.ProjectID)
										s = strings.ReplaceAll(s, "${uniqueId}", uniqueID)
										if !strings.Contains(string(respBytes), s) {
											return false, nil
										}
									}
								}
								return true, nil
							})
							if pollErr != nil {
								h.Fatalf("http request assertion timed out after %v: %v; last response: %s", waitTimeout, pollErr, string(respBytes))
							}
						} else {
							var reqBody io.Reader
							if bodyStr != "" {
								reqBody = strings.NewReader(bodyStr)
							}
							req, err := http.NewRequestWithContext(ctx, method, urlStr, reqBody)
							if err != nil {
								h.Fatalf("failed to create http request: %v", err)
							}
							if bodyStr != "" {
								req.Header.Set("Content-Type", "application/json")
							}
							resp, err := httpClient.Do(req)
							if err != nil {
								h.Fatalf("http request failed: %v", err)
							}
							defer resp.Body.Close()
							respBytes, err = io.ReadAll(resp.Body)
							if err != nil {
								h.Fatalf("failed to read response body: %v", err)
							}
							if resp.StatusCode < 200 || resp.StatusCode >= 300 {
								h.Fatalf("http request returned non-2xx status %d: %s", resp.StatusCode, string(respBytes))
							}
							if expectedStatus, ok, _ := unstructured.NestedInt64(obj.Object, "assertStatus"); ok {
								if int64(resp.StatusCode) != expectedStatus {
									h.Fatalf("http request returned status %d, expected %d: %s", resp.StatusCode, expectedStatus, string(respBytes))
								}
							}
							if assertContains, ok, _ := unstructured.NestedStringSlice(obj.Object, "assertBodyContains"); ok {
								for _, s := range assertContains {
									s = strings.ReplaceAll(s, "${projectId}", project.ProjectID)
									s = strings.ReplaceAll(s, "${uniqueId}", uniqueID)
									if !strings.Contains(string(respBytes), s) {
										h.Fatalf("expected response body to contain %q, got: %s", s, string(respBytes))
									}
								}
							}
						}

						// Auto-detect and poll LRO to completion on real GCP
						if waitForOperation {
							var opMap map[string]any
							if err := json.Unmarshal(respBytes, &opMap); err == nil {
								if errorsVal, hasErrors := opMap["errors"]; hasErrors && errorsVal != nil {
									h.Fatalf("http response contained errors: %v", errorsVal)
								}
								if pollURL := getOperationPollURL(urlStr, opMap); pollURL != "" {
									pollLROToCompletion(ctx, h, httpClient, pollURL, waitTimeout)
								}
							}
						}

						captureHTTPLogEvents(false, deferHTTPLog)
						t.Logf("***/Step %d finished in %v", i, time.Since(stepStart))
						continue
					}

					// Try to delete this object as part of cleanup
					objectsToDelete = append(objectsToDelete, obj)

					exportResource := obj.DeepCopy()
					shouldGetKubeObject := true
					v, ok = obj.Object["WRITE-KUBE-OBJECT"]
					if ok {
						shouldGetKubeObject = v.(bool)
					}
					if !shouldGetKubeObject {
						exportResource = nil
					}

					var targetStepForReadAndCompare int
					switch testCommand {
					case "APPLY":
						applyObject(h, obj)
						create.WaitForReady(h, create.DefaultWaitForReadyTimeout, obj)
						appliedObjects = append(appliedObjects, obj)
						AssertDirectStatusExternalRef(t, h.GetClient(), obj)

					case "APPLY-10-SEC":
						applyObject(h, obj)
						time.Sleep(10 * time.Second)

					case "APPLY-10-SEC-NO-EXPORT":
						applyObject(h, obj)
						time.Sleep(10 * time.Second)
						exportResource = nil
						shouldGetKubeObject = true

					case "WAIT-FOR-OBSERVED-GENERATION":
						create.WaitForObservedGeneration(h, 5*time.Minute, obj)
						appliedObjects = append(appliedObjects, obj)

					case "WAIT-FOR-READY":
						create.WaitForReady(h, create.DefaultWaitForReadyTimeout, obj)
						appliedObjects = append(appliedObjects, obj)
						AssertDirectStatusExternalRef(t, h.GetClient(), obj)

					case "WAIT-FOR-UNREADY":
						key := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}
						err := wait.PollImmediate(1*time.Second, create.DefaultWaitForReadyTimeout, func() (bool, error) {
							current := &unstructured.Unstructured{}
							current.SetGroupVersionKind(obj.GroupVersionKind())
							if err := h.GetClient().Get(ctx, key, current); err != nil {
								return false, nil
							}
							conditions, ok, _ := unstructured.NestedSlice(current.Object, "status", "conditions")
							if !ok {
								return false, nil
							}
							for _, c := range conditions {
								cMap, ok := c.(map[string]any)
								if !ok {
									continue
								}
								if cMap["type"] == "Ready" && cMap["status"] == "False" {
									return true, nil
								}
							}
							return false, nil
						})
						if err != nil {
							h.Fatalf("timed out waiting for resource %s to become unready: %v", key, err)
						}
						appliedObjects = append(appliedObjects, obj)

					case "READ-OBJECT":
						appliedObjects = append(appliedObjects, obj)

					case "READ-OBJECT-AND-COMPARE-SPEC":
						v, ok := obj.Object["TARGET_STEP_FOR_READ_AND_COMPARE"]
						if !ok {
							t.Fatalf("did not find key TARGET_STEP_FOR_READ_AND_COMPARE in the READ-OBJECT-AND-COMPARE-SPEC step")
						}
						targetStepForReadAndCompare = int(v.(int64))
						if targetStepForReadAndCompare <= 0 {
							t.Fatalf("value of TARGET_STEP_FOR_READ_AND_COMPARE should be an integer > 0")
						}
						create.WaitForReady(h, create.DefaultWaitForReadyTimeout, obj)
						appliedObjects = append(appliedObjects, obj)
						AssertDirectStatusExternalRef(t, h.GetClient(), obj)

					case "APPLY-NO-WAIT":
						applyObject(h, obj)
						appliedObjects = append(appliedObjects, obj)
						exportResource = nil
						shouldGetKubeObject = false

					case "PATCH-EXTERNALLY-MANAGED-FIELDS":
						patchObjectWithExternallyManagedFields(h, obj)
						create.WaitForReady(h, create.DefaultWaitForReadyTimeout, obj)
						AssertDirectStatusExternalRef(t, h.GetClient(), obj)

					case "TOUCH":
						// Force re-reconciliation with an annotation
						touchObject(h, obj)
						// Pause to allow re-reconciliation
						// (annotations don't change the generation, so we can't wait for observedGeneration)
						time.Sleep(2 * time.Second)

					case "DELETE":
						create.DeleteResources(h, create.CreateDeleteTestOptions{Create: []*unstructured.Unstructured{obj}, DeleteInOrder: true})
						exportResource = nil
						shouldGetKubeObject = false
						var remainingObjects []*unstructured.Unstructured
						for _, o := range objectsToDelete {
							if o.GroupVersionKind() == obj.GroupVersionKind() && o.GetNamespace() == obj.GetNamespace() && o.GetName() == obj.GetName() {
								continue
							}
							remainingObjects = append(remainingObjects, o)
						}
						objectsToDelete = remainingObjects

					case "SLEEP":
						// Allow some time for reconcile
						// Maybe we should instead wait for observedState
						time.Sleep(2 * time.Second)
						exportResource = nil
						shouldGetKubeObject = false

					case "DELETE-NO-WAIT":
						create.DeleteResources(h, create.CreateDeleteTestOptions{Create: []*unstructured.Unstructured{obj}, SkipWaitForDelete: true})

						// Allow some time for reconcile
						// Maybe we should instead wait for observedState
						time.Sleep(2 * time.Second)

						// The object probably still exists (that's probably
						// why we're using DELETE-NO-WAIT), so export the
						// resource and the kube object.
					case "WAIT-FOR-HTTP-REQUEST":
						applyObject(h, obj)

						val, ok := obj.Object["VALUE_PRESENT"]
						if !ok {
							t.Fatalf("did not find key VALUE_PRESENT in step")
						}
						sval := val.(string)

						waitCtx, waitCancel := context.WithTimeout(ctx, logCheckTimeout)
						defer waitCancel()

						ticker := time.NewTicker(1 * time.Second)
						defer ticker.Stop()

						found := false
						for !found {
							select {
							case <-waitCtx.Done():
								t.Fatalf("timed out looking for value %s in http log: %v", sval, waitCtx.Err())
							case <-ticker.C:
								// todo(acpana): find better asympotatic approach
								for _, l := range h.Events.GetHTTPEvents() {
									if strings.Contains(l.Response.Body, sval) {
										found = true
										break
									}
								}
							}
						}

					case "ABANDON":
						prePatchObj := readObject(h, obj.GroupVersionKind(), obj.GetNamespace(), obj.GetName())
						prePatchRV := prePatchObj.GetResourceVersion()

						setAnnotation(h, obj, "cnrm.cloud.google.com/deletion-policy", "abandon")
						waitForReconciliationAfterPatch(h, obj, prePatchRV)

						create.DeleteResources(h, create.CreateDeleteTestOptions{Create: []*unstructured.Unstructured{obj}})
						// continue to export the resource
						shouldGetKubeObject = false

					case "ABANDON-AND-REACQUIRE":
						existing := readObject(h, obj.GroupVersionKind(), obj.GetNamespace(), obj.GetName())
						resourceID, _, _ := unstructured.NestedString(existing.Object, "spec", "resourceID")
						if resourceID == "" {
							h.Fatalf("object did not have spec.resource: %v", existing)
						}
						setAnnotation(h, obj, "cnrm.cloud.google.com/deletion-policy", "abandon")
						deleteObj := obj.DeepCopy()
						create.DeleteResources(h, create.CreateDeleteTestOptions{Create: []*unstructured.Unstructured{deleteObj}})
						if err := unstructured.SetNestedField(obj.Object, resourceID, "spec", "resourceID"); err != nil {
							h.Fatalf("error setting spec.resourceID: %v", err)
						}
						applyObject(h, obj)
						create.WaitForReady(h, create.DefaultWaitForReadyTimeout, obj)
						appliedObjects = append(appliedObjects, obj)

					case "ABANDON-AND-REACQUIRE-WITH-GENERATED-ID":
						existing := readObject(h, obj.GroupVersionKind(), obj.GetNamespace(), obj.GetName())
						// Get the server-generated ID from spec.resourceID (legacy),
						// status.externalRef (direct), or another resource-specific
						// external identity field such as FirestoreIndex status.name.
						resourceID, _, _ := unstructured.NestedString(existing.Object, "spec", "resourceID")
						if resourceID == "" {
							externalRef, _, _ := unstructured.NestedString(existing.Object, "status", "externalRef")
							if externalRef == "" {
								externalRef, _, _ = unstructured.NestedString(existing.Object, "status", "name")
							}
							if externalRef == "" {
								h.Fatalf("object did not have spec.resourceID, status.externalRef, or status.name: %v", existing.Object)
							}
							tokens := strings.Split(externalRef, "/")
							resourceID = tokens[len(tokens)-1]
						}

						// Abandon the original resource
						deleteObj := &unstructured.Unstructured{}
						deleteObj.SetGroupVersionKind(existing.GroupVersionKind())
						deleteObj.SetNamespace(existing.GetNamespace())
						deleteObj.SetName(existing.GetName())
						deleteObj.SetAnnotations(existing.GetAnnotations())
						setAnnotation(h, deleteObj, "cnrm.cloud.google.com/deletion-policy", "abandon")
						create.DeleteResources(h, create.CreateDeleteTestOptions{Create: []*unstructured.Unstructured{deleteObj}})

						// Replace placeholder in configuration yaml with the server generated id
						configuredID, _, _ := unstructured.NestedString(obj.Object, "spec", "resourceID")
						if configuredID == "" {
							h.Fatalf("object does not have resourceID configured: %v", obj)
						}
						err := unstructured.SetNestedField(obj.Object, strings.ReplaceAll(configuredID, "${TEST_GENERATED_ID}", resourceID), "spec", "resourceID")
						if err != nil {
							h.Fatalf("error setting spec.resourceID: %v", err)
						}
						applyObject(h, obj)
						create.WaitForReady(h, create.DefaultWaitForReadyTimeout, obj)
						appliedObjects = append(appliedObjects, obj)

					default:
						t.Errorf("FAIL: unknown TEST command %q", testCommand)
						t.Logf("***/Step %d finished in %v", i, time.Since(stepStart))
						continue
					}

					if exportResource != nil {
						u := exportResourceAsUnstructured(h, exportResource)
						if u == nil {
							t.Logf("ignoring failure to export resource of gvk %v", exportResource.GroupVersionKind())
							// t.Errorf("failed to export resource of gvk %v", exportResource.GroupVersionKind())
						} else {
							normalizeKRMObject(t, u, project, folderID, uniqueID)
							got, err := yaml.Marshal(u)
							if err != nil {
								t.Errorf("failed to convert kube object to yaml: %v", err)
							}

							expectedPath := filepath.Join(script.SourceDir, fmt.Sprintf("_export%d.yaml", i))
							normalizers := []func(string) string{
								IgnoreComments,
							}
							h.CompareGoldenFile(expectedPath, string(got), normalizers...)
						}
					}

					if shouldGetKubeObject {
						u := &unstructured.Unstructured{}
						u.SetGroupVersionKind(obj.GroupVersionKind())
						id := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}
						if err := h.GetClient().Get(ctx, id, u); err != nil {
							t.Errorf("failed to get kube object: %v", err)
						} else {
							AssertDirectStatusExternalRef(t, h.GetClient(), u)
							normalizeKRMObject(t, u, project, folderID, uniqueID)
							got, err := yaml.Marshal(u)
							if err != nil {
								t.Errorf("failed to convert kube object to yaml: %v", err)
							}
							expectedPath := filepath.Join(script.SourceDir, fmt.Sprintf("_object%02d.yaml", i))
							normalizers := []func(string) string{
								IgnoreComments,
								IgnoreAnnotations(map[string]struct{}{
									"cnrm.cloud.google.com/mutable-but-unreadable-fields": {},
								}),
							}
							h.CompareGoldenFile(expectedPath, string(got), normalizers...)
							// Compares the kube object spec read at the current
							// step (which should be equivalent to the golden
							// file, i.e. "_object%02d.yaml") and the kube
							// object read at a different step.
							// targetStepForReadAndCompare contains the step to
							// compare with. The step number follows 1-based
							// numbering.
							if targetStepForReadAndCompare > 0 {
								wantPath := filepath.Join(script.SourceDir, fmt.Sprintf("_object%02d.yaml", targetStepForReadAndCompare-1))
								gotPath := expectedPath
								wantObj, err := getKubeObjectInStringFromFile(wantPath)
								if err != nil {
									h.Fatalf("%s", err.Error())
								}
								gotObj, err := getKubeObjectInStringFromFile(gotPath)
								if err != nil {
									h.Fatalf("%s", err.Error())
								}
								diff := getDiffInSpecs(wantObj, gotObj)
								if diff != "" {
									t.Errorf("unexpected diff when comparing with the kube object spec in step %v: %s", targetStepForReadAndCompare, diff)
								}
							}
						}
					}

					captureHTTPLogEvents(false, deferHTTPLog)
					t.Logf("***/Step %d finished in %v", i, time.Since(stepStart))
				}

				t.Logf("***/Finished Steps")

				if os.Getenv("GOLDEN_REQUEST_CHECKS") != "" || os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
					{
						x := NewNormalizer(uniqueID, project)

						for _, stepEvents := range eventsByStep {
							x.Preprocess(stepEvents.Entries)
						}

						for i, stepEvents := range eventsByStep {
							expectedPath := filepath.Join(script.SourceDir, fmt.Sprintf("_http%02d.log", i))
							NormalizeHTTPLog(t, stepEvents.Entries, h.RegisteredServices(), project, uniqueID, "", "")
							got := x.Render(stepEvents.Entries)
							if stepEvents.SkipCheck {
								// if we have to skip the check we might still want to write the file!
								if os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
									if err := os.WriteFile(expectedPath, []byte(got), 0644); err != nil {
										t.Fatalf("FAIL: failed to write golden output %s: %v", expectedPath, err)
									}
									t.Logf("wrote updated golden output to %s", expectedPath)
								}
								continue
							}
							h.CompareGoldenFile(expectedPath, got, IgnoreComments)

						}
					}
				}

				{
					// Delete objects in order, de-duplicating objects we might have applied twice
					var objectsToDelete []*unstructured.Unstructured
					seen := make(map[string]bool)
					for _, obj := range appliedObjects {
						k := obj.GroupVersionKind().Group + "::" + obj.GroupVersionKind().Kind + "::" + obj.GetNamespace() + "::" + obj.GetName()
						if seen[k] {
							continue
						}
						objectsToDelete = append(objectsToDelete, obj)
						seen[k] = true
					}
					create.DeleteResources(h, create.CreateDeleteTestOptions{Create: objectsToDelete, DeleteInOrder: true})
				}

				h.NoExtraGoldenFiles(filepath.Join(script.SourceDir, "_*.yaml"))
			})
		}
	})
}

func applyObject(h *create.Harness, obj *unstructured.Unstructured) {
	if err := h.GetClient().Patch(h.Ctx, removeTestFields(obj), client.Apply, client.FieldOwner("kcc-tests"), client.ForceOwnership); err != nil {
		h.Fatalf("error applying resource: %v", err)
	}
}

// removes fields like "TEST" from a copy of the provided unstructured.
func removeTestFields(obj *unstructured.Unstructured) *unstructured.Unstructured {
	o := obj.DeepCopy()

	delete(o.Object, "TEST")
	delete(o.Object, "VALUE_PRESENT")
	delete(o.Object, "WRITE-KUBE-OBJECT")
	delete(o.Object, "DEFER-HTTP-LOG")
	delete(o.Object, "TARGET_STEP_FOR_READ_AND_COMPARE")

	return o
}

func patchObjectWithExternallyManagedFields(h *create.Harness, obj *unstructured.Unstructured) {
	if err := h.GetClient().Patch(h.Ctx, removeTestFields(obj), client.Apply, client.FieldOwner(k8s.ControllerManagedFieldManager)); err != nil {
		h.Fatalf("error updating resource with externally managed fields: %v", err)
	}
}

// getGeneration gets the metadata.generation for a given object
func getGeneration(h *create.Harness, obj *unstructured.Unstructured) int64 {
	existing := &unstructured.Unstructured{}
	{
		existing.SetGroupVersionKind(obj.GroupVersionKind())
		existing.SetName(obj.GetName())
		existing.SetNamespace(obj.GetNamespace())

		key := types.NamespacedName{
			Namespace: obj.GetNamespace(),
			Name:      obj.GetName(),
		}
		if err := h.GetClient().Get(h.Ctx, key, existing); err != nil {
			h.Fatalf("error getting object %v: %v", key, err)
		}
	}

	return existing.GetGeneration()
}

// touchObject sets a new annotation that forces a re-reconciliation
func touchObject(h *create.Harness, obj *unstructured.Unstructured) {
	existing := &unstructured.Unstructured{}
	{
		existing.SetGroupVersionKind(obj.GroupVersionKind())
		existing.SetName(obj.GetName())
		existing.SetNamespace(obj.GetNamespace())

		key := types.NamespacedName{
			Namespace: obj.GetNamespace(),
			Name:      obj.GetName(),
		}
		if err := h.GetClient().Get(h.Ctx, key, existing); err != nil {
			h.Fatalf("error getting object %v: %v", key, err)
		}
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(obj.GroupVersionKind())
	u.SetName(obj.GetName())
	u.SetNamespace(obj.GetNamespace())

	oldAnnotation := existing.GetAnnotations()["test.cnrm.cloud.google.com/reconcile-cookie"]
	if oldAnnotation == "" {
		u.SetAnnotations(map[string]string{
			"test.cnrm.cloud.google.com/reconcile-cookie": "v1",
		})
	} else {
		n, err := strconv.ParseInt(strings.TrimPrefix(oldAnnotation, "v"), 10, 64)
		if err != nil {
			h.Fatalf("could not parse annotation test.cnrm.cloud.google.com/reconcile-cookie=%q", oldAnnotation)
		}
		newAnnotation := fmt.Sprintf("v%d", n+1)
		u.SetAnnotations(map[string]string{
			"test.cnrm.cloud.google.com/reconcile-cookie": newAnnotation,
		})

	}

	if err := h.GetClient().Patch(h.Ctx, u, client.Apply, client.FieldOwner("kcc-test-touch")); err != nil {
		h.Fatalf("error doing object touch (setting annotation): %v", err)
	}
}

func setAnnotation(h *create.Harness, obj *unstructured.Unstructured, k, v string) {
	patch := &unstructured.Unstructured{}
	patch.Object = obj.Object
	patch.SetGroupVersionKind(obj.GroupVersionKind())
	patch.SetNamespace(obj.GetNamespace())
	patch.SetName(obj.GetName())

	annotations := patch.GetAnnotations()
	if annotations == nil {
		annotations = make(map[string]string)
	}
	annotations[k] = v
	patch.SetAnnotations(annotations)

	if err := h.GetClient().Patch(h.Ctx, removeTestFields(patch), client.Apply, client.FieldOwner("kcc-tests-setannotation"), client.ForceOwnership); err != nil {
		h.Fatalf("error setting annotations on resource: %v", err)
	}
}

func readObject(h *create.Harness, gvk schema.GroupVersionKind, namespace, name string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetGroupVersionKind(gvk)
	key := types.NamespacedName{Namespace: namespace, Name: name}

	if err := h.GetClient().Get(h.Ctx, key, obj); err != nil {
		h.Fatalf("error reading object %v %v on resource: %v", gvk, key, err)
	}
	return obj
}

// waitForReconciliationAfterPatch waits for a reconciliation to complete after an object has been patched.
// It does this by waiting for the resourceVersion to change twice: once from the user's patch,
// and a second time from the controller's status update during reconciliation.
func waitForReconciliationAfterPatch(h *create.Harness, obj *unstructured.Unstructured, prePatchRV string) {
	t := h.T
	key := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}

	// First, wait for the resourceVersion to change, indicating our patch has landed.
	var rvAfterPatch string
	if err := wait.PollImmediate(200*time.Millisecond, 5*time.Second, func() (bool, error) {
		current := &unstructured.Unstructured{}
		current.SetGroupVersionKind(obj.GroupVersionKind())
		if err := h.GetClient().Get(h.Ctx, key, current); err != nil {
			return false, nil // retry
		}
		if current.GetResourceVersion() != prePatchRV {
			rvAfterPatch = current.GetResourceVersion()
			return true, nil
		}
		return false, nil
	}); err != nil {
		h.Fatalf("error waiting for patch to be applied (resourceVersion to change from %s): %v", prePatchRV, err)
	}

	// Now, wait for the controller to reconcile, indicated by another change in resourceVersion.
	if err := wait.Poll(200*time.Millisecond, 30*time.Second, func() (bool, error) {
		current := &unstructured.Unstructured{}
		current.SetGroupVersionKind(obj.GroupVersionKind())
		if err := h.GetClient().Get(h.Ctx, key, current); err != nil {
			if apierrors.IsNotFound(err) {
				return false, fmt.Errorf("object was deleted unexpectedly while waiting for reconciliation")
			}
			return false, nil // retry other errors
		}
		return current.GetResourceVersion() != rvAfterPatch, nil
	}); err != nil {
		t.Logf("warning: timed out waiting for controller to reconcile patch; test may be flaky: %v", err)
	}
}

func findScripts(t *testing.T, rootDir string) []string {
	var relPaths []string
	if err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Name() == "script.yaml" {
			relPath, err := filepath.Rel(rootDir, filepath.Dir(path))
			if err != nil {
				return fmt.Errorf("getting relative path during directory walk: %w", err)
			}
			relPaths = append(relPaths, relPath)
		}
		return nil
	}); err != nil {
		t.Fatalf("error walking directory %q: %v", rootDir, err)
	}
	return relPaths
}

type Script struct {
	Name      string
	SourceDir string
	Objects   []*unstructured.Unstructured
}

func loadScript(t *testing.T, dir string, testID string, project testgcp.GCPProject) *Script {
	s := &Script{
		Name:      dir,
		SourceDir: dir,
	}
	b := test.MustReadFile(t, filepath.Join(dir, "script.yaml"))

	b = testcontroller.ReplaceTestVars(t, b, testID, project)

	// split into yaml objects
	yamls, err := kccyaml.SplitYAML(b)
	if err != nil {
		t.Fatalf("error splitting bytes into YAMLs: %v", err)
	}

	// Parse to objects
	var objects []*unstructured.Unstructured
	for _, y := range yamls {
		obj := &unstructured.Unstructured{}
		if err := yaml.Unmarshal(y, obj); err != nil {
			t.Fatalf("error parsing object: %v", err)
		}

		// Set namespace to match project
		if obj.GetNamespace() == "" &&
			!isConfigConnectorObject(obj.GroupVersionKind()) {
			obj.SetNamespace(project.ProjectID)
		}

		// Hack: set project-id because mockkubeapiserver does not support webhooks
		if obj.GetAnnotations()["cnrm.cloud.google.com/project-id"] == "" &&
			!isConfigConnectorObject(obj.GroupVersionKind()) &&
			!isConfigConnectorContextObject(obj.GroupVersionKind()) {
			annotations := obj.GetAnnotations()
			if annotations == nil {
				annotations = make(map[string]string)
			}
			annotations["cnrm.cloud.google.com/project-id"] = project.ProjectID
			obj.SetAnnotations(annotations)
		}

		objects = append(objects, obj)
	}
	s.Objects = objects

	return s
}

func isConfigConnectorObject(gvk schema.GroupVersionKind) bool {
	if gvk.Kind == "ConfigConnector" &&
		gvk.Group == "core.cnrm.cloud.google.com" {
		return true
	}
	return false
}

func isConfigConnectorContextObject(gvk schema.GroupVersionKind) bool {
	if gvk.Kind == "ConfigConnectorContext" &&
		gvk.Group == "core.cnrm.cloud.google.com" {
		return true
	}
	return false
}

func createKubeconfigFromRestConfig(restConfig *rest.Config) ([]byte, error) {
	clusters := make(map[string]*clientcmdapi.Cluster)
	clusters["default-cluster"] = &clientcmdapi.Cluster{
		Server:                   restConfig.Host,
		CertificateAuthorityData: restConfig.CAData,
	}
	contexts := make(map[string]*clientcmdapi.Context)
	contexts["default-context"] = &clientcmdapi.Context{
		Cluster:  "default-cluster",
		AuthInfo: "default-user",
	}
	authInfos := make(map[string]*clientcmdapi.AuthInfo)
	authInfos["default-user"] = &clientcmdapi.AuthInfo{
		ClientCertificateData: restConfig.CertData,
		ClientKeyData:         restConfig.KeyData,
	}
	clientConfig := clientcmdapi.Config{
		Kind:           "Config",
		APIVersion:     "v1",
		Clusters:       clusters,
		Contexts:       contexts,
		CurrentContext: "default-context",
		AuthInfos:      authInfos,
	}
	return clientcmd.Write(clientConfig)
}

// runCLI runs the config-connector CLI tool with the specified arguments
func runCLI(h *create.Harness, args []string, uniqueID string, baseOutputPath string) {
	project := h.Project
	t := h.T

	var options cmd.TestInvocationOptions

	for i, arg := range args {
		// Replace any substitutions in the args
		arg = strings.ReplaceAll(arg, "${projectId}", project.ProjectID)
		arg = strings.ReplaceAll(arg, "${uniqueId}", uniqueID)
		args[i] = arg
	}

	// Split the args into flags and positional arguments, so we can add more flags

	// Add some flags for kubeconfig and impersonation
	{
		tempDir := t.TempDir()
		p := filepath.Join(tempDir, "kubeconfig")

		kubeconfig, err := createKubeconfigFromRestConfig(h.GetRESTConfig())
		if err != nil {
			t.Fatalf("error creating kubeconfig: %v", err)
		}
		if err := os.WriteFile(p, kubeconfig, 0644); err != nil {
			t.Fatalf("error writing kubeconfig to %q: %v", p, err)
		}

		args = append(args, "--kubeconfig="+p)
		args = append(args, "--as=admin")
		args = append(args, "--as-group=system:masters")
	}

	options.Args = []string{"config-connector"}
	options.Args = append(options.Args, args...)

	t.Logf("running cli with args %+v", options.Args)
	if err := cmd.ExecuteFromTest(&options); err != nil {
		t.Errorf("cli execution (args=%+v) failed: %v", options.Args, err)
	}

	stdout := options.Stdout.String()
	t.Logf("stdout: %v", stdout)
	stdout = strings.ReplaceAll(stdout, project.ProjectID, "${projectID}")
	stdout = strings.ReplaceAll(stdout, uniqueID, "${uniqueId}")
	test.CompareGoldenFile(t, baseOutputPath+"stdout.log", stdout)

	stderr := options.Stderr.String()
	t.Logf("stderr: %v", stderr)
	stderr = strings.ReplaceAll(stderr, project.ProjectID, "${projectID}")
	stderr = strings.ReplaceAll(stderr, uniqueID, "${uniqueId}")
	test.CompareGoldenFile(t, baseOutputPath+"stderr.log", stderr)
}

func getKubeObjectInStringFromFile(path string) (string, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("error converting path %q to absolute path: %w", path, err)
	}
	objInBytes, err := os.ReadFile(absPath)
	if err != nil {
		return "", fmt.Errorf("failed to read file %q: %w", absPath, err)
	}
	objInString := string(objInBytes)
	return objInString, nil
}

func getDiffInSpecs(wantObj, gotObj string) string {
	wantSpec := extractOutSpecFromKubeObjectStrings(wantObj)
	gotSpec := extractOutSpecFromKubeObjectStrings(gotObj)
	return cmp.Diff(wantSpec, gotSpec)
}

func extractOutSpecFromKubeObjectStrings(obj string) string {
	lines := strings.Split(obj, "\n")
	var specLine int
	var statusLine int
	for i, line := range lines {
		if strings.HasPrefix(line, "spec:") {
			specLine = i
		} else if strings.HasPrefix(line, "status:") {
			statusLine = i
		}
	}
	specLines := lines[specLine:statusLine]
	spec := strings.Join(specLines, "\n")
	return spec
}

// getOperationPollURL extracts the polling GET URL if the response represents an active LRO.
func getOperationPollURL(initialURL string, opMap map[string]any) string {
	// 1. Cloud SQL / Compute style operations with selfLink
	if selfLink, ok := opMap["selfLink"].(string); ok && selfLink != "" {
		kind, _ := opMap["kind"].(string)
		if strings.Contains(selfLink, "/operations/") || strings.HasSuffix(kind, "#operation") {
			if status, _ := opMap["status"].(string); status == "DONE" {
				return ""
			}
			return selfLink
		}
	}

	// 2. Standard google.longrunning.Operation style with name
	if name, ok := opMap["name"].(string); ok && name != "" {
		if done, _ := opMap["done"].(bool); done {
			return ""
		}
		u, err := url.Parse(initialURL)
		if err == nil {
			return fmt.Sprintf("%s://%s/v1/%s", u.Scheme, u.Host, name)
		}
	}

	return ""
}

// pollLROToCompletion polls the GCP operation endpoint until completion using wait.PollUntilContextTimeout.
func pollLROToCompletion(ctx context.Context, h *create.Harness, client *http.Client, pollURL string, timeout time.Duration) {
	err := wait.PollUntilContextTimeout(ctx, 2*time.Second, timeout, true, func(ctx context.Context) (bool, error) {
		req, err := http.NewRequestWithContext(ctx, "GET", pollURL, nil)
		if err != nil {
			return false, fmt.Errorf("creating poll request: %w", err)
		}
		resp, err := client.Do(req)
		if err != nil {
			return false, fmt.Errorf("executing poll request: %w", err)
		}
		defer resp.Body.Close()

		bodyBytes, _ := io.ReadAll(resp.Body)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return false, fmt.Errorf("LRO poll HTTP %d: %s", resp.StatusCode, string(bodyBytes))
		}

		var op map[string]any
		if err := json.Unmarshal(bodyBytes, &op); err != nil {
			return false, fmt.Errorf("parsing LRO JSON: %w", err)
		}

		// Check Cloud SQL / Compute status: "DONE"
		if status, ok := op["status"].(string); ok && status == "DONE" {
			if errVal, hasErr := op["error"]; hasErr && errVal != nil {
				return false, fmt.Errorf("LRO failed: %v", errVal)
			}
			return true, nil
		}

		// Check standard LRO: done == true
		if done, ok := op["done"].(bool); ok && done {
			if errVal, hasErr := op["error"]; hasErr && errVal != nil {
				return false, fmt.Errorf("LRO failed: %v", errVal)
			}
			return true, nil
		}

		return false, nil
	})

	if err != nil {
		h.Fatalf("failed waiting for LRO %s: %v", pollURL, err)
	}
}
