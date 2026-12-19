// Copyright 2022 Google LLC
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
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/ioutil"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/util/slice"

	iamapi "github.com/GoogleCloudPlatform/k8s-config-connector/apis/iam/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/config/tests/samples/create"
	opcorev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/controller"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/httplogreport"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture"
	testvariable "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/resourcefixture/variable"
	testyaml "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/yaml"

	"gopkg.in/dnaeon/go-vcr.v3/cassette"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	"sigs.k8s.io/yaml"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/resourceconfig"
	k8scontrollertype "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cais"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cais/caistesting"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"
)

func TestAllInSeries(t *testing.T) {
	if os.Getenv("RUN_E2E") == "" {
		t.Skip("RUN_E2E not set; skipping")
	}

	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	t.Cleanup(func() {
		cancel()
	})

	subtestTimeout := time.Hour
	if targetGCP := os.Getenv("E2E_GCP_TARGET"); targetGCP == "mock" {
		// We allow a total of 5 minutes: 4 for the test itself (for deep object chains with retries),
		// and 1 minute to shutdown envtest / allow kube-apiserver requests to time-out.
		subtestTimeout = 5 * time.Minute
	}

	t.Run("samples", func(t *testing.T) {
		samples := create.ListAllSamples(t)

		targetGCP := os.Getenv("E2E_GCP_TARGET")
		if targetGCP == "" {
			targetGCP = "mock"
		}

		var sharedHarness *create.Harness
		if targetGCP == "mock" {
			sharedCtx, sharedCancel := context.WithCancel(ctx)
			t.Cleanup(func() { sharedCancel() })
			sharedHarness = create.NewHarness(sharedCtx, t)
		}

		for _, sampleKey := range samples {
			sampleKey := sampleKey

			t.Run(sampleKey.Name, func(t *testing.T) {
				if os.Getenv("SKIP_ALL") != "" {
					t.Skip("SKIP_ALL is set")
				}
				if sharedHarness != nil {
					t.Parallel()
				}
				subCtx := addTestTimeout(ctx, t, subtestTimeout, sampleKey.TestKey)
				var harnessOptions []create.HarnessOption

				// Quickly load the sample with a dummy project, just to see if we should skip it
				{
					dummySample := create.LoadSample(t, sampleKey, testgcp.GCPProject{ProjectID: "test-skip", ProjectNumber: 123456789})
					create.MaybeSkip(t, sampleKey.TestKey, dummySample.Resources)

					group := dummySample.APIGroup
					skipTestReason := ""
					if group != "" {
						if s := os.Getenv("SKIP_TEST_APIGROUP"); s != "" {
							skippedGroups := strings.Split(s, ",")
							if slice.StringSliceContains(skippedGroups, group) {
								skipTestReason = fmt.Sprintf("skipping test %s because group %q matched entries in SKIP_TEST_APIGROUP=%s", sampleKey.TestKey, group, s)
							}
						}
						if s := os.Getenv("ONLY_TEST_APIGROUPS"); s != "" {
							onlyGroups := strings.Split(s, ",")
							if !slice.StringSliceContains(onlyGroups, group) {
								skipTestReason = fmt.Sprintf("skipping test %s because group %q did not match ONLY_TEST_APIGROUPS=%s", sampleKey.TestKey, group, s)
							}
						}
					} else {
						if s := os.Getenv("ONLY_TEST_APIGROUPS"); s != "" {
							t.Skipf("skipping test because cannot determine group for samples, with ONLY_TEST_APIGROUPS=%s", s)
						}
					}

					if skipTestReason != "" {
						t.Skip(skipTestReason)
					}

					if sharedHarness == nil {
						// Record the CRDs we will use, for faster testing
						keepCRDs := map[schema.GroupKind]bool{}
						for _, obj := range dummySample.Resources {
							keepCRDs[obj.GroupVersionKind().GroupKind()] = true
						}
						harnessOptions = append(harnessOptions, buildCRDFilter(keepCRDs))
					}
				}

				var h *create.Harness
				var project testgcp.GCPProject
				if sharedHarness != nil {
					h = &create.Harness{}
					*h = *sharedHarness
					h.T = t
					h.Ctx = subCtx
					b := make([]byte, 2)
					if _, err := rand.Read(b); err != nil {
						t.Fatalf("failed to generate random project ID: %v", err)
					}
					projectID := fmt.Sprintf("test-%d-%s", time.Now().UnixNano(), hex.EncodeToString(b))
					project = h.CreateMockProject(subCtx, projectID)
					h.Project = project
				} else {
					h = create.NewHarness(subCtx, t, harnessOptions...)
					project = h.Project
				}

				s := create.LoadSample(t, sampleKey, project)

				create.SetupNamespacesAndApplyDefaults(h, s.Resources, project)

				// Hack: set project-id because mockkubeapiserver does not support webhooks
				for _, u := range s.Resources {
					annotations := u.GetAnnotations()
					if annotations == nil {
						annotations = make(map[string]string)
					}
					annotations["cnrm.cloud.google.com/project-id"] = project.ProjectID
					u.SetAnnotations(annotations)
				}

				opt := create.CreateDeleteTestOptions{Create: s.Resources, CleanupResources: true}
				// samples don't do updates so not using SSA is less problematic
				opt.DoNotUseServerSideApplyForCreate = true
				create.RunCreateDeleteTest(h, opt)
			})
		}
	})

	scenarioOptions := ScenarioOptions{
		TestPause: false,
	}

	testFixturesInSeries(ctx, t, scenarioOptions, cancel)
}

// TestPauseInSeries is a basic smoke test to prove that if CC pauses actuation of resources
// via the actuationMode field, then resources are not actuated onto the cloud provider.
// The current test is to make sure that POST requests are not recorded as HTTP events.
func TestPauseInSeries(t *testing.T) {
	ctx := context.Background()
	ctx, cancel := context.WithCancel(ctx)
	t.Cleanup(func() {
		cancel()
	})

	scenarioOptions := ScenarioOptions{
		TestPause: true,
	}
	testFixturesInSeries(ctx, t, scenarioOptions, cancel)
}

func testFixturesInSeries(ctx context.Context, t *testing.T, scenarioOptions ScenarioOptions, cancel context.CancelFunc) {
	t.Helper()

	subtestTimeout := time.Hour
	targetGCP := os.Getenv("E2E_GCP_TARGET")
	if targetGCP == "" {
		targetGCP = "mock"
	}
	if targetGCP == "mock" {
		// We allow a total of 5 minutes: 4 for the test itself (for deep object chains with retries),
		// and 1 minute to shutdown envtest / allow kube-apiserver requests to time-out.
		subtestTimeout = 5 * time.Minute
	}
	if os.Getenv("RUN_E2E") == "" {
		t.Skip("RUN_E2E not set; skipping")
	}
	if scenarioOptions.TestPause && os.Getenv("GOLDEN_REQUEST_CHECKS") == "" {
		t.Skip("GOLDEN_REQUEST_CHECKS not set; skipping as this test relies on the golden files.")
	}

	t.Run("fixtures", func(t *testing.T) {
		pathFilter := func(path string) bool {
			// IAM policy fixtures under testdata/iampolicies/ run in
			// TestIAMPolicies_AllInSeries and TestIAMPoliciesPauseInSeries.
			return !strings.Contains(path, "testdata/iampolicies/") &&
				!strings.Contains(path, "testdata/reconcileintervalannotations") &&
				!strings.Contains(path, "testdata/stateabsentinspec")
		}

		shardCfg, err := loadShardConfig()
		if err != nil {
			t.Fatalf("invalid shard configuration: %v", err)
		}

		fixtures := resourcefixture.LoadWithPathFilter(t, pathFilter, nil, nil)
		filteredFixtures := make([]resourcefixture.ResourceFixture, 0, len(fixtures))
		for _, fixture := range fixtures {
			group := fixture.GVK.Group

			if s := os.Getenv("SKIP_TEST_APIGROUP"); s != "" {
				skippedGroups := strings.Split(s, ",")
				if slice.StringSliceContains(skippedGroups, group) {
					continue
				}
			}
			if s := os.Getenv("ONLY_TEST_APIGROUPS"); s != "" {
				groups := strings.Split(s, ",")
				if !slice.StringSliceContains(groups, group) {
					continue
				}
			}
			filteredFixtures = append(filteredFixtures, fixture)
		}

		if shardCfg.enabled() {
			slices.SortFunc(filteredFixtures, func(a, b resourcefixture.ResourceFixture) int {
				return strings.Compare(a.TestKey, b.TestKey)
			})
			sharded := selectShard(filteredFixtures, shardCfg)
			t.Logf("Running E2E shard index %d of %d (%d of %d matching fixtures)", shardCfg.index, shardCfg.total, len(sharded), len(filteredFixtures))
			filteredFixtures = sharded
		}

		for _, fixture := range filteredFixtures {
			fixture := fixture
			// TODO(b/259496928): Randomize the resource names for parallel execution when/if needed.
			testName := fixture.Name
			if os.Getenv("USE_FULL_TEST_NAMES") == "true" {
				testName = "pkg/test/resourcefixture/testdata/" + fixture.TestKey
			}
			t.Run(testName, func(t *testing.T) {
				if os.Getenv("SKIP_ALL") != "" {
					t.Skip("SKIP_ALL is set")
				}
				if targetGCP == "real" && fixture.GVK.Group == "cloudiot.cnrm.cloud.google.com" {
					t.Skip("skipping test because Google Cloud IoT Core was permanently shut down in August 2023")
				}
				if os.Getenv("E2E_PARALLEL") == "true" {
					t.Parallel()
				}

				subtestTimeout := subtestTimeout
				if strings.Contains(fixture.Name, "managedidentitiesdomain") {
					subtestTimeout = 3 * time.Hour
				}
				ctx := addTestTimeout(ctx, t, subtestTimeout, fixture.TestKey)

				loadFixture := func(project testgcp.GCPProject, uniqueID string) (*unstructured.Unstructured, create.CreateDeleteTestOptions) {
					primaryResource := bytesToUnstructured(t, fixture.Create, uniqueID, project)

					opt := create.CreateDeleteTestOptions{CleanupResources: true}

					if fixture.Dependencies != nil {
						dependencyYamls := testyaml.SplitYAML(t, fixture.Dependencies)
						for _, dependBytes := range dependencyYamls {
							depUnstruct := bytesToUnstructured(t, dependBytes, uniqueID, project)
							opt.Create = append(opt.Create, depUnstruct)
						}
					}

					opt.Create = append(opt.Create, primaryResource)
					opt.PrimaryResource = primaryResource

					if fixture.Update != nil {
						u := bytesToUnstructured(t, fixture.Update, uniqueID, project)
						opt.Updates = append(opt.Updates, u)
					}

					if strings.Contains(fixture.Name, "regionaltargethttpsproxy") {
						opt.CreateInOrder = true
					}
					// ComputeSubnetwork and ComputeRouterNAT have strict dependencies on other resources (like ComputeNetwork or ComputeRouter).
					// For ComputeRouterNAT, NAT gateway configuration is treated as an embedded configuration on a GCP Router.
					// Therefore, GCP does not allow configuring NAT on a router that does not exist yet.
					// Similarly, deleting a network or router will fail if active NAT/subnetwork configurations are still attached.
					// Setting CreateInOrder and DeleteInOrder ensures dependencies are fully ready first during creation and cleaned up last during deletion.
					if strings.Contains(fixture.Name, "computesubnetwork") || strings.Contains(fixture.Name, "computerouternat") || strings.Contains(fixture.Name, "managedidentitiesdomain") || strings.Contains(fixture.Name, "bigquerymodel") {
						opt.CreateInOrder = true
						opt.DeleteInOrder = true
					}

					// We want to use SSA everywhere, but some of our tests are broken by SSA
					switch group := primaryResource.GetObjectKind().GroupVersionKind().Group; group {
					case "bigtable.cnrm.cloud.google.com",
						"gkehub.cnrm.cloud.google.com",
						"kms.cnrm.cloud.google.com",
						"orgpolicy.cnrm.cloud.google.com",
						"firestore.cnrm.cloud.google.com",
						"tags.cnrm.cloud.google.com",
						"run.cnrm.cloud.google.com":
						// Use SSA

					default:
						// Share the rereconiliation ratchet, rather than introducing a second long list
						if ShouldTestRereconiliation(t, fixture.Name, primaryResource) {
							opt.DoNotUseServerSideApplyForCreate = false
						} else {
							t.Logf("not yet using SSA for create of resources in group %q", group)
							opt.DoNotUseServerSideApplyForCreate = true
						}
					}

					return primaryResource, opt
				}

				// If the default controller is terraform/DCL, but there is a direct controller available, set forceDirect=true.
				// Use static_config.go as the source of truth.
				forceDirect := false
				config, err := resourceconfig.LoadConfig().GetControllersForGVK(fixture.GVK)
				if err != nil {
					t.Fatalf("error getting controller config for GVK %v: %v", fixture.GVK, err)
				}
				if config.DefaultController != k8scontrollertype.ReconcilerTypeDirect {
					if slices.Contains(config.SupportedControllers, k8scontrollertype.ReconcilerTypeDirect) {
						forceDirect = true
					}
				}
				if os.Getenv("E2E_GCP_TARGET") == "vcr" {
					forceDirect = false // VCR tests don't like variable requests
				}

				{
					scenarioOptionsWithForce := scenarioOptions
					if forceDirect {
						scenarioOptionsWithForce.ForceDirectController = true
					}
					runScenario(ctx, t, scenarioOptionsWithForce, fixture, loadFixture)
				}

				// Run with the fallback controller if we are forcing direct
				if forceDirect {
					// Acquisition tests are designed for the Direct controller and will fail with Terraform
					if fixture.Name == "tagkeyacquire" || fixture.Name == "tagvalueacquire" {
						t.Logf("skipping scenario with fallback to old controller for acquisition test %q", fixture.TestKey)
						// The tests would fail with Terraform, and we've fixed it in direct controller,
						// or tests including direct-only features.
					} else if fixture.Name == "tagbinding_secretmanagersecret-direct" {
						t.Logf("skipping scenario with fallback to old controller for direct-only test %q", fixture.TestKey)
					} else if fixture.Name == "dataproccluster-flexiblevm" || fixture.Name == "dataproccluster-driverpool" {
						t.Logf("skipping scenario with fallback to old controller for test %q", fixture.TestKey)
					} else if fixture.Name == "networkservicesgateway-swp" {
						t.Logf("skipping scenario with fallback to old controller for direct-only test %q", fixture.TestKey)
					} else {
						t.Logf("also running scenario with fallback to old controller for fixture %q", fixture.TestKey)
						scenarioOptionsWithFallback := scenarioOptions
						scenarioOptionsWithFallback.FallbackToOldController = true
						scenarioOptionsWithFallback.ForceDirectController = false
						runScenario(ctx, t, scenarioOptionsWithFallback, fixture, loadFixture)
					}
				}

				createDiffs(t, ctx, fixture)

				if !forceDirect && os.Getenv("E2E_GCP_TARGET") != "vcr" {
					h := &create.Harness{T: t}
					h.AssertGoldenFileNotFound(filepath.Join(fixture.AbsoluteSourceDir, "_http_old_controller.log"))
					h.AssertGoldenFileNotFound(filepath.Join(fixture.AbsoluteSourceDir, "_final_object_old_controller.golden.yaml"))
					h.AssertGoldenFileNotFound(filepath.Join(fixture.AbsoluteSourceDir, "_exported_old_controller.golden.yaml"))
				}
			})
		}
	})

	// Do a cleanup while we can still handle the error.
	t.Logf("shutting down manager")
	cancel()
}

func createDiffs(t *testing.T, ctx context.Context, fixture resourcefixture.ResourceFixture) {
	h := &create.Harness{T: t, Ctx: ctx}
	dir := fixture.AbsoluteSourceDir

	fileExists := func(p string) bool {
		if _, err := os.Stat(p); err != nil {
			if !os.IsNotExist(err) {
				t.Errorf("error checking if file exists %q: %v", p, err)
			}
			return false
		}
		return true
	}

	computeDiff := func(oldP, newP string) string {
		var out bytes.Buffer

		cmd := exec.CommandContext(ctx, "diff", oldP, newP)
		cmd.Stdout = &out
		cmd.Stderr = os.Stderr

		if err := cmd.Run(); err != nil {
			// Ignore exit code 1 (which means files differ)
			var exitError *exec.ExitError
			if errors.As(err, &exitError) && exitError.ExitCode() == 1 {
				// This is expected when files differ, so do not treat as an error
			} else {
				t.Errorf("error running diff command: %v", err)
			}
		}

		return out.String()
	}

	// _http.log
	{
		targetGCP := os.Getenv("E2E_GCP_TARGET")
		if targetGCP == "" {
			targetGCP = "mock"
		}

		oldKey := "_http_old_controller_mock.log"
		newKey := "_http_mock.log"
		diffKey := "_http_mock.diff"

		if targetGCP == "real" {
			oldKey = "_http_old_controller.log"
			newKey = "_http.log"
			diffKey = "_http.diff"
		}

		oldPath := filepath.Join(dir, oldKey)
		newPath := filepath.Join(dir, newKey)
		diffPath := filepath.Join(dir, diffKey)

		if fileExists(oldPath) && fileExists(newPath) {
			diff := computeDiff(oldPath, newPath)
			h.CompareGoldenFile(diffPath, diff)
		} else {
			h.AssertGoldenFileNotFound(diffPath)
		}
	}

	// _final_object.yaml
	{
		oldPath := filepath.Join(dir, "_final_object_old_controller.golden.yaml")
		// newPath := filepath.Join(dir, "_final_object.yaml")
		newPath := filepath.Join(dir, "_generated_object_"+fixture.Name+".golden.yaml")

		if fileExists(oldPath) && fileExists(newPath) {
			diff := computeDiff(oldPath, newPath)
			h.CompareGoldenFile(filepath.Join(dir, "_final_object.diff"), diff)
		} else {
			h.AssertGoldenFileNotFound(filepath.Join(dir, "_final_object.diff"))
		}
	}

	// _exported_object.diff
	{
		oldPath := filepath.Join(dir, "_exported_old_controller.golden.yaml")
		newPath := filepath.Join(dir, "_exported.yaml")

		if fileExists(oldPath) && fileExists(newPath) {
			diff := computeDiff(oldPath, newPath)
			h.CompareGoldenFile(filepath.Join(dir, "_exported_object.diff"), diff)
		} else {
			h.AssertGoldenFileNotFound(filepath.Join(dir, "_exported_object.diff"))
		}
	}

}

type ScenarioOptions struct {
	TestPause bool

	// FallbackToOldController indicates whether to fallback to the old (terraform or DCL) controller during the test.
	// We will t.Skip if there is no old controller.
	FallbackToOldController bool

	// ForceDirectController indicates whether to force the direct controller during the test.
	// If there is no direct controller for the resource, we will simply run with the controller we have.
	// TODO: Ideally we would always set this.
	ForceDirectController bool
}

func runScenario(ctx context.Context, t *testing.T, options ScenarioOptions, fixture resourcefixture.ResourceFixture, loadFixture func(project testgcp.GCPProject, uniqueID string) (*unstructured.Unstructured, create.CreateDeleteTestOptions)) {
	var harnessOptions []create.HarnessOption

	// Extra indentation to avoid merge conflicts
	{
		{
			{
				uniqueID := testvariable.NewUniqueID()

				// Quickly load the fixture with a dummy project, just to see if we should skip it
				{
					_, opt := loadFixture(testgcp.GCPProject{ProjectID: "test-skip", ProjectNumber: 123456789}, uniqueID)
					create.MaybeSkip(t, fixture.TestKey, opt.Create)
					if options.TestPause && containsCCOrCCC(opt.Create) {
						t.Skipf("test case %q contains ConfigConnector or ConfigConnectorContext object(s): "+
							"pause test should not run against test cases already contain ConfigConnector "+
							"or ConfigConnectorContext objects", fixture.TestKey)
					}

					// If the test contains "${resourceId}", that means it is an acquisition test, which we don't currently support
					for _, create := range opt.Create {
						resourceID, _, err := unstructured.NestedString(create.Object, "spec", "resourceID")
						if err != nil {
							j, _ := json.Marshal(create.Object)
							t.Logf("error reading spec.resourceID, can't check for acquisition test: %v.  object is %v", err, string(j))
						} else if strings.Contains(resourceID, "${resourceId}") {
							t.Skipf("test has ${resourceId} placeholder in spec.resource, indicating an acquisition test.  Not currently supported here; skipping")
						}
					}

					// If this test wants us to fallback to the old controller, make sure that there is an old controller
					if options.FallbackToOldController {
						primaryGK := opt.PrimaryResource.GroupVersionKind().GroupKind()
						config := resourceconfig.LoadConfig()[primaryGK]
						if len(config.SupportedControllers) <= 1 {
							t.Skipf("test is falling back to old controller, but there is no old controller for %v", primaryGK)
						}
					}

					// Record the CRDs we will use, for faster testing
					keepCRDs := map[schema.GroupKind]bool{}
					for _, obj := range opt.Create {
						keepCRDs[obj.GroupVersionKind().GroupKind()] = true
					}
					for _, obj := range opt.Updates {
						keepCRDs[obj.GroupVersionKind().GroupKind()] = true
					}
					harnessOptions = append(harnessOptions, buildCRDFilter(keepCRDs))
				}

				// Record Terraform diffs, so the re-reconciliation check can assert there is nothing left to apply.
				diffs := &diffRecorder{}
				ctx := structuredreporting.ContextWithListener(ctx, diffs)

				// Create test harness
				var h *create.Harness
				if os.Getenv("E2E_GCP_TARGET") == "vcr" {
					harnessOptions = append(harnessOptions, create.WithVCRPath(fixture.AbsoluteSourceDir))
					h = create.NewHarness(ctx, t, harnessOptions...)
					hash := func(s string) uint64 {
						h := fnv.New64a()
						h.Write([]byte(s))
						return h.Sum64()
					}
					uniqueID = strconv.FormatUint(hash(t.Name()), 36)
					// Stop recording after tests finish and write to cassette
					t.Cleanup(func() {
						err := h.VCRRecorderNonTF.Stop()
						if err != nil {
							t.Errorf("FAIL: [VCR] Failed stop non TF vcr recorder: %v", err)
						}
						err = h.VCRRecorderTF.Stop()
						if err != nil {
							t.Errorf("FAIL: [VCR] Failed stop TF vcr recorder: %v", err)
						}
						err = h.VCRRecorderOauth.Stop()
						if err != nil {
							t.Errorf("FAIL: [VCR] Failed stop Oauth vcr recorder: %v", err)
						}
					})
					configureVCR(t, h)
				} else {
					h = create.NewHarness(ctx, t, harnessOptions...)
				}
				project := h.Project

				primaryResource, opt := loadFixture(project, uniqueID)

				// Create CC (with pause if needed)
				if !containsCCOrCCC(opt.Create) {
					cc := &opcorev1beta1.ConfigConnector{}
					cc.Name = "configconnector.core.cnrm.cloud.google.com"
					cc.Spec.Mode = "namespaced"

					if options.TestPause {
						cc.Spec.Actuation = opcorev1beta1.Paused
					}

					if err := h.GetClient().Create(ctx, cc); err != nil {
						t.Fatalf("FAIL: error creating CC: %v", err)
					}
				}

				exportResources := []*unstructured.Unstructured{primaryResource}

				create.SetupNamespacesAndApplyDefaults(h, opt.Create, project)

				// Create CCC
				if !containsCCOrCCC(opt.Create) {
					ccc := &opcorev1beta1.ConfigConnectorContext{}
					ccc.Name = "configconnectorcontext.core.cnrm.cloud.google.com"
					ccc.Namespace = primaryResource.GetNamespace()

					// Build controller overrides if needed to force onto the new/old controller
					controllerOverrides := buildControllerOverrides(t, opt, options)

					ccc.Spec.Experiments = &opcorev1beta1.Experiments{
						ControllerOverrides: controllerOverrides,
					}

					t.Logf("running with controller overrides: %+v", controllerOverrides)

					if err := h.GetClient().Create(ctx, ccc); err != nil {
						t.Fatalf("FAIL: error creating CCC: %v", err)
					}
				}

				opt.CleanupResources = false // We delete explicitly below
				if options.TestPause {
					opt.SkipWaitForReady = true // Paused resources don't send out an event yet.
				}
				if os.Getenv("GOLDEN_REQUEST_CHECKS") != "" {
					// If we're doing golden request checks, create synchronously so that it is reproducible.
					// Note that this does introduce a dependency that objects are ordered correctly for creation.
					opt.CreateInOrder = true
				}
				create.RunCreateDeleteTest(h, opt)

				// Get testName from t.Name()
				// If t.Name() = TestAllInInSeries_fixtures_computenodetemplate
				// the testName should be computenodetemplate
				pieces := strings.Split(t.Name(), "/")
				var testName string
				if len(pieces) > 0 {
					testName = pieces[len(pieces)-1]
				} else {
					t.Fatalf("FAIL: failed to get test name")
				}
				if os.Getenv("GOLDEN_OBJECT_CHECKS") != "" || os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
					folderID := h.FolderID()

					for _, obj := range exportResources {
						// Check the final state of the object in the kube-apiserver (and compare against golden file)
						var objectNormalizer *objectWalker

						// Build a normalizer with the per-service replacements
						// We should try to get all normalizers into this pattern, over time.
						serviceReplacements := newObjectWalker(t)
						{
							services := h.RegisteredServices()

							allEvents := h.Events.GetHTTPEvents()
							for _, entry := range allEvents {
								services.ConfigureVisitor(entry.Request.URL, serviceReplacements)
							}

							for _, entry := range allEvents {
								services.Previsit(entry, serviceReplacements)
							}
						}

						{
							u := &unstructured.Unstructured{}
							u.SetGroupVersionKind(obj.GroupVersionKind())
							id := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}
							if err := h.GetClient().Get(ctx, id, u); err != nil {
								t.Fatalf("FAIL: failed to get KRM object: %v", err)
							}

							// Build "old" normalizer
							objectNormalizer = buildKRMNormalizer(t, u, project, folderID, uniqueID)

							// Apply service replacements and normalizer
							if err := serviceReplacements.VisitUnstructured(u); err != nil {
								t.Fatalf("FAIL: error from service replacements: %v", err)
							}

							// Apply "old" normalizer
							if err := objectNormalizer.VisitUnstructured(u); err != nil {
								t.Fatalf("FAIL: error from normalizer: %v", err)
							}

							got, err := yaml.Marshal(u)
							if err != nil {
								t.Fatalf("FAIL: failed to convert KRM object to yaml: %v", err)
							}
							fileName := fmt.Sprintf("_generated_object_%v.golden.yaml", testName) // TODO: Including the test name creates busywork
							if options.FallbackToOldController {
								fileName = "_final_object_old_controller.golden.yaml"
							}
							expectedPath := filepath.Join(fixture.AbsoluteSourceDir, fileName)
							h.CompareGoldenObject(expectedPath, got)
						}

						// Try to export the resource (and compare against golden file)
						exportedYAML := exportResource(h, obj, &exportOptions{
							DisableDirectExport: options.FallbackToOldController,
						})

						fileName := "_exported.yaml"
						if options.FallbackToOldController {
							fileName = "_exported_old_controller.golden.yaml"
						}
						expectedPath := filepath.Join(fixture.AbsoluteSourceDir, fileName)

						if exportedYAML != "" {
							exportedObj := &unstructured.Unstructured{}
							if err := yaml.Unmarshal([]byte(exportedYAML), exportedObj); err != nil {
								t.Fatalf("FAIL: error from yaml.Unmarshal: %v", err)
							}

							// Apply service replacements and normalizer
							if err := serviceReplacements.VisitUnstructured(exportedObj); err != nil {
								t.Fatalf("FAIL: error from service replacements: %v", err)
							}

							// Note: the normalizer for the object has more information, so we reuse that normalizer
							if err := objectNormalizer.VisitUnstructured(exportedObj); err != nil {
								t.Fatalf("FAIL: error from normalizer: %v", err)
							}

							got, err := yaml.Marshal(exportedObj)
							if err != nil {
								t.Fatalf("FAIL: failed to convert KRM object to yaml: %v", err)
							}

							h.CompareGoldenFile(expectedPath, string(got), IgnoreComments)
						} else {
							h.AssertGoldenFileNotFound(expectedPath)
						}
					}
				}

				if ShouldTestRereconiliation(t, testName, primaryResource) {
					h.Log("Testing re-reconciliation...", "test name", testName, "primary GVK", primaryResource.GroupVersionKind().String())
					eventsBefore := h.Events.GetHTTPEvents()
					prevPhase := h.Events.GetPhase()
					h.Events.SetPhase("RERECONCILE")

					oldGeneration := getGeneration(h, primaryResource)
					// The check only covers Terraform reconciles. For ComputeInstance the harness also runs a direct-controller
					// scenario (ForceDirectController), which has no Terraform reconcile to wait for, so it keeps the fixed pause.
					assertNoDiff := ShouldAssertNoDiffOnRereconcile(testName) && !options.ForceDirectController
					primaryKey := reconcileKey(primaryResource.GetKind(), primaryResource.GetNamespace(), primaryResource.GetName())
					diffsBefore := diffs.Count()
					reconcilesBefore := diffs.Reconciles(primaryKey)
					touchObject(h, primaryResource)
					if assertNoDiff {
						// Wait for the Terraform reconcile that follows the touch to end, so its diffs are recorded.
						// RequiresNew/immutable errors return before the diff is reported (pkg/controller/tf/controller.go).
						// They surface here as an "ended with an error" reconcile, and also through the terminal-error path.
						start := time.Now()
						end, ok := diffs.WaitForReconcileAfter(primaryKey, reconcilesBefore, 30*time.Second)
						if !ok {
							t.Errorf("FAIL: timed out after 30s waiting for a Terraform reconcile of %s to end after the touch", primaryKey)
						} else if reason := end.notEvaluatedReason(); reason != "" {
							t.Errorf("FAIL: the Terraform reconcile of %s after the touch did not run through to diff evaluation (%s); the no-diff check cannot pass", primaryKey, reason)
						} else {
							h.Log("re-reconciliation finished", "object", primaryKey, "waited", time.Since(start).String())
						}
					} else {
						// Pause to allow re-reconciliation
						// (annotations don't change the generation, so we can't wait for observedGeneration)
						time.Sleep(2 * time.Second)
					}

					eventsAfter := h.Events.GetHTTPEvents()
					if assertNoDiff {
						for _, diff := range diffs.Since(diffsBefore) {
							if !strings.HasPrefix(diff, primaryKey+":") {
								continue
							}
							t.Errorf("FAIL: re-reconciliation found changes to apply (re-applied on every reconcile): %s", diff)
						}
					}

					h.Events.SetHTTPEvents(eventsBefore)
					h.Events.SetPhase(prevPhase)

					for i := len(eventsBefore); i < len(eventsAfter); i++ {
						event := eventsAfter[i]
						if !isReadOnlyRequest(event) {
							t.Errorf("FAIL: unexpected event during re-reconciliation: %v", event)
						}
					}

					newGeneration := getGeneration(h, primaryResource)
					if oldGeneration != newGeneration {
						t.Errorf("FAIL: re-reconciliation caused generation to change (from %v to %v)", oldGeneration, newGeneration)
					}
				}

				if options.TestPause {
					opt.SkipWaitForDelete = true
				}
				if os.Getenv("GOLDEN_REQUEST_CHECKS") != "" {
					// If we're doing golden request checks, delete synchronously so that it is reproducible.
					// Note that this does introduce a dependency that objects are ordered correctly for deletion.
					opt.DeleteInOrder = true
				}

				// CAIS Mapper Golden File Checks
				if os.Getenv("GOLDEN_REQUEST_CHECKS") != "" || os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
					h.Events.Pause()

					var kccObjects []*unstructured.Unstructured
					for _, obj := range opt.Create {
						group := obj.GroupVersionKind().Group
						if strings.HasSuffix(group, ".cnrm.cloud.google.com") && group != "core.cnrm.cloud.google.com" {
							u := &unstructured.Unstructured{}
							u.SetGroupVersionKind(obj.GroupVersionKind())
							id := types.NamespacedName{Namespace: obj.GetNamespace(), Name: obj.GetName()}
							if err := h.GetClient().Get(ctx, id, u); err == nil {
								kccObjects = append(kccObjects, u)
							} else {
								kccObjects = append(kccObjects, obj)
							}
						}
					}

					if len(kccObjects) > 0 {
						caisScheme := cais.NewScheme()
						caisResults, err := cais.GetCAISIdentities(ctx, caisScheme, h.GetClient(), kccObjects)
						if err != nil {
							t.Fatalf("FAIL: error mapping CAIS identities: %v", err)
						}

						if len(caisResults) > 0 {
							caisYAML, err := yaml.Marshal(caisResults)
							if err != nil {
								t.Fatalf("FAIL: error marshaling CAIS identities to YAML: %v", err)
							}

							caisYAMLStr := string(caisYAML)
							caisYAMLStr = strings.ReplaceAll(caisYAMLStr, uniqueID, "puxvndidajatl5i")
							caisYAMLStr = strings.ReplaceAll(caisYAMLStr, project.ProjectID, "mock-project")
							if project.ProjectNumber != 0 {
								caisYAMLStr = strings.ReplaceAll(caisYAMLStr, strconv.FormatUint(uint64(project.ProjectNumber), 10), "1234567890")
							}

							caisYAMLStr = caistesting.ReplacePlaceholdersInCAIS(caisYAMLStr, fixture.AbsoluteSourceDir, fixture.Create, fixture.Dependencies)

							expectedPath := filepath.Join(fixture.AbsoluteSourceDir, "_identities.yaml")
							h.CompareGoldenFile(expectedPath, caisYAMLStr, caistesting.NormalizeDynamicIDs)
						} else {
							expectedPath := filepath.Join(fixture.AbsoluteSourceDir, "_identities.yaml")
							if _, err := os.Stat(expectedPath); err == nil {
								if os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
									_ = os.Remove(expectedPath)
								} else {
									t.Errorf("FAIL: _identities.yaml exists but no CAIS results were generated")
								}
							}
						}
					}

					h.Events.Resume()
				}

				if !t.Failed() && !options.TestPause && os.Getenv("E2E_GCP_TARGET") == "real" && os.Getenv("RECORD_AUDIT_PROBE") != "" {
					runAutoRESTProbe(ctx, t, h, fixture, project, uniqueID, opt)
				}

				create.DeleteResources(h, opt)

				// Verify kube events
				if h.KubeEvents != nil {
					verifyKubeWatches(h)
				}

				// Verify HTTP log with static checks
				verifyUserAgent(h)

				// Verify events against golden file or records events
				if os.Getenv("GOLDEN_REQUEST_CHECKS") != "" || os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
					events := test.LogEntries(h.Events.GetHTTPEvents())

					if options.ForceDirectController || options.FallbackToOldController {
						events.RemoveHTTPRequestHeader("User-Agent")
						events.RemoveHTTPRequestHeader("X-Goog-Request-Params")
					}

					got, normalizers := LegacyNormalize(t, h, project, uniqueID, events)
					if options.TestPause {
						assertNoRequest(t, got, normalizers...)
					} else {
						targetGCP := os.Getenv("E2E_GCP_TARGET")
						if targetGCP == "" {
							targetGCP = "mock"
						}

						key := "_http_mock.log"
						if options.FallbackToOldController {
							key = "_http_old_controller_mock.log"
						}

						if targetGCP == "real" {
							key = "_http.log"
							if options.FallbackToOldController {
								key = "_http_old_controller.log"
							}
						}
						expectedPath := filepath.Join(fixture.AbsoluteSourceDir, key)

						h.CompareGoldenFile(expectedPath, got, normalizers...)

						validateAndWriteHTTPLogReport(t, fixture, options, targetGCP, got)
					}
				}
			}
		}
	}
}

// isIAMPolicyFixture reports whether the fixture's primary resource is
// IAMPolicy, IAMPartialPolicy, IAMPolicyMember or IAMAuditConfig.
func isIAMPolicyFixture(fixture resourcefixture.ResourceFixture) bool {
	return iamapi.IsHandwrittenIAM(fixture.GVK)
}

func validateAndWriteHTTPLogReport(t *testing.T, fixture resourcefixture.ResourceFixture, options ScenarioOptions, targetGCP string, got string) {
	if targetGCP != "real" || options.FallbackToOldController || options.TestPause {
		return
	}
	// TODO: Generate and validate _http_report.md for IAM fixtures. The HTTP log
	// report does not understand IAMPolicy/IAMPartialPolicy/IAMPolicyMember/
	// IAMAuditConfig yet: it attributes the getIamPolicy/setIamPolicy calls on
	// the referenced resource (e.g. .../caPools/<pool>:setIamPolicy) to that
	// dependency instead of the IAM resource, and it compares IAMPartialPolicy
	// bindings exactly although IAMPartialPolicy leaves other bindings in place.
	// Both make checks V1-V3 fail even when the recording is correct.
	if isIAMPolicyFixture(fixture) {
		t.Logf("skipping HTTP log report for IAM fixture %s (not supported yet)", fixture.Name)
		return
	}
	report, err := httplogreport.AnalyzeFixtureWithLogContent(fixture.AbsoluteSourceDir, got)
	if err != nil {
		t.Logf("warning: failed to analyze HTTP log for report: %v", err)
		return
	}
	if os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
		reportPath, err := httplogreport.WriteReport(fixture.AbsoluteSourceDir, report)
		if err != nil {
			t.Errorf("FAIL: failed to write _http_report.md: %v", err)
		} else {
			t.Logf("wrote HTTP lifecycle report to %s", reportPath)
		}
	}
	t.Logf("\n%s", httplogreport.RenderTerminal(report, "compact"))
	if os.Getenv("SKIP_VALIDATE_HTTP_LOG") == "" && !report.Passed {
		t.Errorf("FAIL: HTTP log validation failed for %s:\n%s", fixture.Name, httplogreport.RenderTerminal(report, "normal"))
	}
}

// assertNoRequest checks that no POSTs or GETs are made against the cloud provider (GCP). This
// is helpful for when we want to test that Pause works correctly and doesn't actuate resources.
func assertNoRequest(t *testing.T, got string, normalizers ...func(s string) string) {
	t.Helper()

	for _, normalizer := range normalizers {
		got = normalizer(got)
	}

	if strings.Contains(got, "POST") {
		t.Fatalf("FAIL: unexpected POST in log: %s", got)
	}

	if strings.Contains(got, "GET") {
		t.Fatalf("FAIL: unexpected GET in log: %s", got)
	}
}

func bytesToUnstructured(t *testing.T, bytes []byte, testID string, project testgcp.GCPProject) *unstructured.Unstructured {
	t.Helper()
	updatedBytes := testcontroller.ReplaceTestVars(t, bytes, testID, project)
	return test.ToUnstructWithNamespace(t, updatedBytes, testID)
}

// isReadOnlyRequest reports whether a request to GCP only reads. Some reads are not GETs.
func isReadOnlyRequest(event *test.LogEntry) bool {
	switch event.Request.Method {
	case "GET":
		return true
	case "POST":
		return strings.Contains(event.Request.URL, "/listNetworkEndpoints") ||
			strings.Contains(event.Request.URL, "/listPerInstanceConfigs") ||
			strings.Contains(event.Request.URL, ":getIamPolicy")
	case "GRPC":
		return strings.Contains(event.Request.URL, "/Get") || strings.Contains(event.Request.URL, "/List")
	}
	return false
}

// verifyUserAgent verifies that the user agent is set to the expected KCC user agent for all requests
func verifyUserAgent(h *create.Harness) {
	for _, event := range h.Events.GetHTTPEvents() {
		userAgent := event.Request.Header.Get("User-Agent")

		// We don't capture the user-agent for GRPC
		if userAgent == "" && event.Request.Method == "GRPC" {
			continue
		}

		tokens := strings.Split(userAgent, " ")
		var keepTokens []string
		for _, token := range tokens {
			// We ignore the google-api-go-client/ prefix; it's added by the GCP client library and difficult to remove.
			if strings.HasPrefix(token, "google-api-go-client/") {
				continue
			}
			// Similarly we ignore the DCL suffix
			if strings.HasPrefix(token, "DeclarativeClientLib/") {
				continue
			}
			keepTokens = append(keepTokens, token)
		}

		got := strings.Join(keepTokens, " ")
		want := gcp.KCCUserAgent()
		if got != want {
			h.Logf("request is %+v", event.Request)
			h.Errorf("FAIL: unexpected user agent for request %v %v.  got %q, expected %q", event.Request.Method, event.Request.URL, got, want)
		}
	}
}

func verifyKubeWatches(h *create.Harness) {
	// Gather all the watch requests, using the Accept header to determine if it's a metadata-only watch.
	metadataWatches := sets.NewString()
	fullWatches := sets.NewString()
	objectWatches := sets.NewString()
	for _, event := range h.KubeEvents.GetHTTPEvents() {
		if !strings.Contains(event.Request.URL, "watch=true") {
			continue
		}
		u, err := url.Parse(event.Request.URL)
		if err != nil {
			h.Fatalf("cannot parse url %q: %v", event.Request.URL, err)
		}

		metadataWatch := false
		acceptHeader := event.Request.Header.Get("Accept")
		if strings.Contains(acceptHeader, ";as=PartialObjectMetadata") {
			metadataWatch = true
		} else if acceptHeader == "application/json, */*" {
			metadataWatch = false
		} else if acceptHeader == "application/json" {
			metadataWatch = false
		} else if acceptHeader == "application/vnd.kubernetes.protobuf, */*" {
			metadataWatch = false
		} else if acceptHeader == "application/vnd.kubernetes.protobuf" {
			metadataWatch = false
		} else {
			h.Errorf("unhandled Accept header %q", acceptHeader)
		}

		fieldSelector := u.Query().Get("fieldSelector")
		if fieldSelector != "" {
			if strings.HasPrefix(fieldSelector, "metadata.name=") {
				objectName := strings.TrimPrefix(fieldSelector, "metadata.name=")
				objectWatches.Insert(u.Path + "/" + objectName)
				continue
			} else {
				h.Errorf("unhandled fieldSelector %q", fieldSelector)
			}
		}

		if metadataWatch {
			metadataWatches.Insert(u.Path)
		} else {
			fullWatches.Insert(u.Path)
		}
	}

	// Make sure we aren't opening both metadata-only watches and a full watch.
	// If we do this, we will have two caches, we'll get subtle race conditions
	// if we read from both of them.
	for metadataWatch := range metadataWatches {
		if fullWatches.Has(metadataWatch) {
			h.Errorf("two watches on %q (metadata and full); likely to cause race conditions", metadataWatch)
		}
	}

	// Validate the full watches we do have.
	// We only expect full watches on Namespaces, CRDs, CCs and CCCs (currently)
	// and K8s Secret.
	allowedFullWatches := sets.NewString(
		"/apis/core.cnrm.cloud.google.com/v1beta1/configconnectorcontexts",
		"/apis/core.cnrm.cloud.google.com/v1beta1/configconnectors",
		"/apis/apiextensions.k8s.io/v1/customresourcedefinitions",
		"/api/v1/secrets",
	)
	for fullWatch := range fullWatches {
		if !allowedFullWatches.Has(fullWatch) {
			h.Errorf("unexpected full watch on %q", fullWatch)
		}
	}
}

// JSON might be the same, but reordered. Try to sort it before comparing
func sortJSON(s string) (string, error) {
	var data map[string]interface{}
	if err := json.Unmarshal([]byte(s), &data); err != nil {
		return "", err
	}
	sortedJSON, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return string(sortedJSON), nil
}

func isOperationDone(s string) bool {
	var data map[string]interface{}
	err := json.Unmarshal([]byte(s), &data)
	if err != nil {
		return false
	}
	return data["status"] == "DONE" || data["done"] == true
}

// addTestTimeout will ensure the test fails if not completed before timeout
func addTestTimeout(ctx context.Context, t *testing.T, timeout time.Duration, testKey string) context.Context {

	if targetGCP := os.Getenv("E2E_GCP_TARGET"); targetGCP == "real" {
		// If the target is real, check if SUBTEST_TIMEOUT_E2E is present set
		// accordingly, or fallback to original timeouts if there's any error.

		if subtestTimeoutE2EStr := os.Getenv("SUBTEST_TIMEOUT_E2E"); subtestTimeoutE2EStr != "" {
			parsedTimeout, err := time.ParseDuration(subtestTimeoutE2EStr)
			if err == nil {
				timeout = parsedTimeout
			}
		}
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	done := false
	timedOut := false
	t.Cleanup(func() {
		done = true
		if timedOut {
			t.Fatalf("FAIL: subtest %s timeout after %v", testKey, timeout)
		}
		cancel()
	})

	go func() {
		<-ctx.Done()
		if !done {
			timedOut = true
		}
	}()

	return ctx
}

func configureVCR(t *testing.T, h *create.Harness) {
	project := h.Project
	replaceWellKnownValues := func(s string) string {
		// Replace project id and number
		result := strings.Replace(s, project.ProjectID, "example-project", -1)
		result = strings.Replace(result, fmt.Sprintf("%d", project.ProjectNumber), "123456789", -1)
		if os.Getenv("TEST_ORG_ID") != "" {
			result = strings.Replace(result, os.Getenv("TEST_ORG_ID"), "123450001", -1)
		}

		addReplacement := func(path string, newValue string) {
			tokens := strings.Split(path, ".")
			obj := make(map[string]any)
			if err := json.Unmarshal([]byte(s), &obj); err == nil {
				toReplace, found, _ := unstructured.NestedString(obj, tokens...)
				if found {
					result = strings.Replace(result, toReplace, newValue, -1)
				}
			}
		}
		// Replace user info
		addReplacement("user", "user@google.com")
		// Replace billing account name
		addReplacement("billingAccountName", "billingAccounts/123456-777777-000001")
		return result
	}

	unique := make(map[string]bool)

	hook := func(i *cassette.Interaction) error {
		// Remove internal error message from failed interactions
		resCode := i.Response.Code
		if resCode == 404 || resCode == 400 || resCode == 403 {
			i.Response.Body = "fake error message"
			// Set Content-Length to zero
			i.Response.ContentLength = 0
		}

		// Discard repeated operation retry interactions
		reqURL := i.Request.URL
		resBody := i.Response.Body

		if strings.Contains(reqURL, "operations") {
			if !isOperationDone(resBody) {
				i.DiscardOnSave = true
			}
			sorted, _ := sortJSON(resBody)
			if _, exists := unique[sorted]; !exists {
				unique[sorted] = true // Mark as seen
			} else {
				i.DiscardOnSave = true
			}
		}

		var requestHeadersToRemove = []string{
			"Authorization",
			"User-Agent",
		}
		for _, header := range requestHeadersToRemove {
			delete(i.Request.Headers, header)
		}

		var responseHeadersToRemove = []string{
			"Cache-Control",
			"Server",
			"Vary",
			"X-Content-Type-Options",
			"X-Frame-Options",
			"X-Xss-Protection",
			"Date",
			"Etag",
		}
		for _, header := range responseHeadersToRemove {
			delete(i.Response.Headers, header)
		}

		i.Request.Body = replaceWellKnownValues(i.Request.Body)
		i.Response.Body = replaceWellKnownValues(i.Response.Body)
		i.Request.URL = replaceWellKnownValues(i.Request.URL)

		return nil
	}
	h.VCRRecorderNonTF.AddHook(hook, recorder.BeforeSaveHook)
	h.VCRRecorderTF.AddHook(hook, recorder.BeforeSaveHook)
	h.VCRRecorderOauth.AddHook(hook, recorder.BeforeSaveHook)

	matcher := func(r *http.Request, i cassette.Request) bool {
		if r.Method != i.Method || r.URL.String() != i.URL {
			return false
		}

		// Default matcher only checks the request URL and Method. If request body exists, check the body as well.
		// This guarantees that the replayed response matches what the real service would return for that particular request.
		if r.Body != nil && r.Body != http.NoBody {
			var reqBody []byte
			var err error
			reqBody, err = io.ReadAll(r.Body)
			if err != nil {
				t.Fatal("FAIL: [VCR] Failed to read request body")
			}
			r.Body.Close()
			r.Body = ioutil.NopCloser(bytes.NewBuffer(reqBody))
			if string(reqBody) == i.Body {
				return true
			}

			// If body contains JSON, it might be reordered
			contentType := r.Header.Get("Content-Type")
			if strings.Contains(contentType, "application/json") {
				sortedReqBody, err := sortJSON(string(reqBody))
				if err != nil {
					return false
				}
				sortedBody, err := sortJSON(i.Body)
				if err != nil {
					return false
				}
				return sortedReqBody == sortedBody
			}
		}
		return true
	}
	h.VCRRecorderNonTF.SetMatcher(matcher)
	h.VCRRecorderTF.SetMatcher(matcher)
	h.VCRRecorderOauth.SetMatcher(matcher)
}

func containsCCOrCCC(resources []*unstructured.Unstructured) bool {
	for _, resource := range resources {
		gvk := resource.GroupVersionKind()
		switch gvk.GroupKind() {
		case schema.GroupKind{Group: "core.cnrm.cloud.google.com", Kind: "ConfigConnector"},
			schema.GroupKind{Group: "core.cnrm.cloud.google.com", Kind: "ConfigConnectorContext"}:
			return true
		}
	}
	return false
}

func buildCRDFilter(keepCRDs map[schema.GroupKind]bool) create.HarnessOption {
	return create.FilterCRDs(func(gk schema.GroupKind) bool {
		// Allow core CRDs
		if gk.Group == "core.cnrm.cloud.google.com" {
			return true
		}
		// Otherwise only allow the specified CRDs
		return keepCRDs[gk]
	})
}

// allInSeriesContext returns the context and per-fixture timeout for
// testIAMPoliciesInSeries, or skips the test if RUN_E2E is not set.
func allInSeriesContext(t *testing.T) (context.Context, time.Duration) {
	if os.Getenv("RUN_E2E") == "" {
		t.Skip("RUN_E2E not set; skipping")
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	subtestTimeout := time.Hour
	if targetGCP := os.Getenv("E2E_GCP_TARGET"); targetGCP == "mock" {
		subtestTimeout = 1 * time.Minute
	}
	return ctx, subtestTimeout
}

// TestIAMPolicies_AllInSeries runs the IAM policy fixtures under
// testdata/iampolicies/: IAMPolicy, IAMPartialPolicy and IAMPolicyMember on
// each resource kind, plus memberFrom and external-only references. The IAM API
// resources under testdata/basic/iam (IAMServiceAccount, ...) run in
// TestAllInSeries.
func TestIAMPolicies_AllInSeries(t *testing.T) {
	testIAMPoliciesInSeries(t, ScenarioOptions{TestPause: false})
}

// TestIAMPoliciesPauseInSeries checks that the IAM policy controllers do not
// call GCP when the ConfigConnector pauses actuation (actuationMode: Paused),
// like TestPauseInSeries does for the other resources. It relies on the golden
// files, so it needs GOLDEN_REQUEST_CHECKS.
func TestIAMPoliciesPauseInSeries(t *testing.T) {
	if os.Getenv("GOLDEN_REQUEST_CHECKS") == "" {
		t.Skip("GOLDEN_REQUEST_CHECKS not set; skipping as this test relies on the golden files.")
	}
	testIAMPoliciesInSeries(t, ScenarioOptions{TestPause: true})
}

func testIAMPoliciesInSeries(t *testing.T, options ScenarioOptions) {
	ctx, subtestTimeout := allInSeriesContext(t)

	t.Run("fixtures", func(t *testing.T) {
		fixtures := resourcefixture.LoadWithPathFilter(t, func(path string) bool {
			return strings.Contains(path, "testdata/iampolicies/") &&
				// todo kcc team: need to implement GetIAM/ SetIAM for mock
				!strings.Contains(path, "computeimage") &&
				// todo kcc team: "Failed to get server metadata from context" for some reason
				!strings.Contains(path, "storagebucket") &&
				// todo acpana exclude failing tests for now; needs setup validation
				!strings.Contains(path, "cloudfunctionsfunction") &&
				!strings.Contains(path, "computedisk") &&
				!strings.Contains(path, "computeinstance") &&
				!strings.Contains(path, "computesubnetwork") &&
				!strings.Contains(path, "dataproccluster") &&
				!strings.Contains(path, "folder") &&
				!strings.Contains(path, "iamserviceaccount") &&
				!strings.Contains(path, "servicedirectoryservice") &&
				!strings.Contains(path, "spannerdatabase") &&
				// todo kcc team: network security API rejects non-existent IAM principals and ClientTLSPolicy lacks mock support (#18670)
				!strings.Contains(path, "networksecurity") &&
				// todo kcc team: recording needs organization- and billing-level permissions in the test environment (issue #18669)
				!strings.Contains(path, "accesscontextmanageraccesspolicy") &&
				!strings.Contains(path, "iamworkforcepool") &&
				!strings.Contains(path, "resources/billingaccount") &&
				!strings.Contains(path, "resources/organization") &&
				// todo: mockgcp does not implement BinaryAuthorizationPolicy
				!strings.Contains(path, "binaryauthorizationpolicy") &&
				// todo: mockgcp compute does not support IAM operations on backend buckets
				!strings.Contains(path, "computebackendbucket") &&
				// todo: mockgcp compute does not implement standard ComputeSnapshot CRUD
				!strings.Contains(path, "computesnapshot") &&
				// todo: fixture requires DCL-based service account reference support
				!strings.Contains(path, "dclbasedresourceserviceaccountref") &&
				// todo: mockgcp dns does not implement IAM operations on managed zones
				!strings.Contains(path, "dnsmanagedzone") &&
				// todo: mockgcp run does not implement GetIamPolicy or SetIamPolicy for jobs
				!strings.Contains(path, "runjob") &&
				// todo: mockgcp run does not implement GetIamPolicy or SetIamPolicy for services
				!strings.Contains(path, "runservice") &&
				// todo: Cloud Source Repositories is discontinued and not supported in mockgcp
				!strings.Contains(path, "sourcereporepository")
		}, nil, nil)
		for _, fixture := range fixtures {
			fixture := fixture
			group := fixture.GVK.Group

			targetFilter := os.Getenv("IAM_TARGET_APIGROUPS")
			if targetFilter == "" {
				targetFilter = os.Getenv("IAM_TARGET_GROUPS")
			}
			if targetFilter != "" && targetFilter != "all" {
				targetGroup, err := iamTargetAPIGroup(fixture)
				if err != nil {
					t.Fatalf("failed to determine IAM target group for %s: %v", fixture.TestKey, err)
				}
				if !matchesIAMTargetGroup(targetGroup, targetFilter) {
					continue
				}
			}

			skipTestReason := ""

			if s := os.Getenv("SKIP_TEST_APIGROUP"); s != "" {
				skippedGroups := strings.Split(s, ",")
				if slice.StringSliceContains(skippedGroups, group) {
					skipTestReason = fmt.Sprintf("skipping test %s because group %q matched entries in SKIP_TEST_APIGROUP=%s", fixture.TestKey, group, s)
				}
			}
			if s := os.Getenv("ONLY_TEST_APIGROUPS"); s != "" {
				groups := strings.Split(s, ",")
				if !slice.StringSliceContains(groups, group) {
					skipTestReason = fmt.Sprintf("skipping test %s because group %q did not match ONLY_TEST_APIGROUPS=%s", fixture.TestKey, group, s)
				}
			}
			// The same resource can appear under several IAM kinds (e.g.
			// iampolicy/resources/privatecacapool and
			// iampartialpolicy/resources/privatecacapool), so allow unique names.
			testName := fixture.Name
			if os.Getenv("USE_FULL_TEST_NAMES") == "true" {
				testName = "pkg/test/resourcefixture/testdata/" + fixture.TestKey
			}
			t.Run(testName, func(t *testing.T) {
				if os.Getenv("SKIP_ALL") != "" {
					t.Skip("SKIP_ALL is set")
				}
				if skipTestReason != "" {
					t.Skip(skipTestReason)
				}
				// TODO: generate _http_mock.log (hack/compare-mock) for the IAM
				// fixtures that don't have one yet, then drop this skip. CI sets
				// SKIP_FIXTURES_WITHOUT_HTTP_MOCK_LOG so it only runs fixtures
				// whose mock golden log exists.
				if !options.TestPause && os.Getenv("SKIP_FIXTURES_WITHOUT_HTTP_MOCK_LOG") == "true" && os.Getenv("E2E_GCP_TARGET") != "real" {
					if _, err := os.Stat(filepath.Join(fixture.AbsoluteSourceDir, "_http_mock.log")); errors.Is(err, os.ErrNotExist) {
						t.Skipf("skipping %s: no _http_mock.log yet", fixture.TestKey)
					}
				}

				ctx := addTestTimeout(ctx, t, subtestTimeout, fixture.TestKey)

				loadFixture := func(project testgcp.GCPProject, uniqueID string) (*unstructured.Unstructured, create.CreateDeleteTestOptions) {
					primaryResource := bytesToUnstructured(t, fixture.Create, uniqueID, project)

					opt := create.CreateDeleteTestOptions{CleanupResources: true}

					if fixture.Dependencies != nil {
						dependencyYamls := testyaml.SplitYAML(t, fixture.Dependencies)
						for _, dependBytes := range dependencyYamls {
							depUnstruct := bytesToUnstructured(t, dependBytes, uniqueID, project)
							opt.Create = append(opt.Create, depUnstruct)
						}
					}

					opt.Create = append(opt.Create, primaryResource)
					opt.PrimaryResource = primaryResource

					if fixture.Update != nil {
						u := bytesToUnstructured(t, fixture.Update, uniqueID, project)
						opt.Updates = append(opt.Updates, u)
					}

					return primaryResource, opt
				}

				runScenario(ctx, t, options, fixture, loadFixture)
			})
		}
	})
}

func iamTargetAPIGroup(fixture resourcefixture.ResourceFixture) (string, error) {
	var u unstructured.Unstructured
	if err := yaml.Unmarshal(fixture.Create, &u); err != nil {
		return "", fmt.Errorf("parsing create.yaml: %w", err)
	}
	apiVersion, found, err := unstructured.NestedString(u.Object, "spec", "resourceRef", "apiVersion")
	if err != nil {
		return "", fmt.Errorf("reading spec.resourceRef.apiVersion: %w", err)
	}
	if !found || apiVersion == "" {
		return "", fmt.Errorf("spec.resourceRef.apiVersion not found or empty")
	}
	gv, err := schema.ParseGroupVersion(apiVersion)
	if err != nil {
		return "", fmt.Errorf("parsing apiVersion %q: %w", apiVersion, err)
	}
	return gv.Group, nil
}

func matchesIAMTargetGroup(targetGroup string, filter string) bool {
	if filter == "" || filter == "all" {
		return true
	}
	targetService := strings.TrimSuffix(targetGroup, ".cnrm.cloud.google.com")
	for _, entry := range strings.Split(filter, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		entryService := strings.TrimSuffix(entry, ".cnrm.cloud.google.com")
		if entry == targetGroup || entry == targetService || entryService == targetGroup || entryService == targetService {
			return true
		}
	}
	return false
}

func buildControllerOverrides(t *testing.T, scenario create.CreateDeleteTestOptions, options ScenarioOptions) map[string]k8scontrollertype.ReconcilerType {
	controllerOverrides := make(map[string]k8scontrollertype.ReconcilerType)

	primaryResource := scenario.PrimaryResource
	primaryGK := primaryResource.GroupVersionKind().GroupKind()

	if options.FallbackToOldController {
		config, err := resourceconfig.LoadConfig().GetControllersForGVK(primaryResource.GroupVersionKind())
		if err != nil {
			t.Fatalf("error getting controller config for GVK %v: %v", primaryResource.GroupVersionKind(), err)
		}
		var oldController k8scontrollertype.ReconcilerType
		for _, c := range config.SupportedControllers {
			if c != k8scontrollertype.ReconcilerTypeDirect {
				if oldController != "" {
					t.Fatalf("multiple old controllers found for GVK %v: %v and %v", primaryResource.GroupVersionKind(), oldController, c)
				}
				oldController = c
				break
			}
		}
		if oldController == "" {
			t.Fatalf("no old controller found for GVK %v", primaryResource.GroupVersionKind())
		}
		controllerOverrides[fmt.Sprintf("%s.%s", primaryGK.Kind, primaryGK.Group)] = oldController
	} else if options.ForceDirectController {
		// Use the direct controller if it is available
		config, err := resourceconfig.LoadConfig().GetControllersForGVK(primaryResource.GroupVersionKind())
		if err != nil {
			t.Fatalf("error getting controller config for GVK %v: %v", primaryResource.GroupVersionKind(), err)
		}
		if config.DefaultController != k8scontrollertype.ReconcilerTypeDirect {
			if slices.Contains(config.SupportedControllers, k8scontrollertype.ReconcilerTypeDirect) {
				controllerOverrides[fmt.Sprintf("%s.%s", primaryGK.Kind, primaryGK.Group)] = k8scontrollertype.ReconcilerTypeDirect
			}
		}
	}
	return controllerOverrides
}
