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

package create

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-logr/logr"
	transport_tpg "github.com/hashicorp/terraform-provider-google-beta/google-beta/transport"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	cloudbilling "google.golang.org/api/cloudbilling/v1"
	cloudresourcemanagerv1 "google.golang.org/api/cloudresourcemanager/v1"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"gopkg.in/dnaeon/go-vcr.v3/recorder"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/rest"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	"sigs.k8s.io/controller-runtime/pkg/webhook"
	"sigs.k8s.io/kubebuilder-declarative-pattern/mockkubeapiserver"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mockgcpregistry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	exportparameters "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cli/cmd/export/parameters"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller"
	directregistry "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/kccmanager"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/kccmanager/nocache"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/registration"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/resourceconfig"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/logging"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test"
	testenvironment "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/environment"
	testgcp "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/teststatus"
	testwebhook "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/webhook"
	cnrmwebhook "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/webhook"
)

type defaultQuotaProjectRoundTripper struct {
	quotaProject string
	inner        http.RoundTripper
}

func (r *defaultQuotaProjectRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	if r.quotaProject != "" && req.Header.Get("X-Goog-User-Project") == "" {
		req = req.Clone(req.Context())
		req.Header.Set("X-Goog-User-Project", r.quotaProject)
	}
	inner := r.inner
	if inner == nil {
		inner = http.DefaultTransport
	}
	return inner.RoundTrip(req)
}

type Harness struct {
	*testing.T
	Ctx context.Context

	registeredServices mockgcpregistry.Normalizer

	Events     *test.MemoryEventSink
	KubeEvents *test.MemoryEventSink

	Project testgcp.GCPProject

	VCRRecorderNonTF *recorder.Recorder
	VCRRecorderTF    *recorder.Recorder
	VCRRecorderOauth *recorder.Recorder

	client     client.Client
	restConfig *rest.Config

	// gcpAccessToken is set to the oauth2 token to use for GCP, primarily when GCP is mocked.
	gcpAccessToken string
	kccConfig      kccmanager.Config

	// goldenFiles tracks the golden files we checked, so we can look for "extra" golden files.
	goldenFiles []string

	// MockGCP holds our mockgcp instance, if we are running against mockgcp
	MockGCP mockgcp.Interface

	// some fields that can be set by options
	vcrPath    string
	filterCRDs func(gk schema.GroupKind) bool

	// KubeTarget is the kube-emulation mode to use
	// If not set, will use the E2E_KUBE_TARGET env var
	KubeTarget string

	// GCPTarget is the GCP mode to use (real, mock, vcr)
	// If not set, will use the E2E_GCP_TARGET env var
	GCPTarget GCPTargetMode

	// Manager is the controller-runtime manager used by this harness
	Manager manager.Manager

	// installedGVKs is the list of GVKs of the CRDs installed by this harness
	installedGVKs []schema.GroupVersionKind

	// preGenerations maps a resource key to its generation before an update.
	// This is used to detect metadata-only updates that do not increment generation.
	preGenerations map[string]int64

	// withoutManager is set by WithoutManager.
	withoutManager bool

	// gcpFrom is set by WithGCPFrom.
	gcpFrom *Harness

	// webhooks are the webhooks that the harness installed in the API server.
	webhooks []cnrmwebhook.Config
}

type httpRoundTripperKeyType int

// httpRoundTripperKey is the key value for http.RoundTripper in a context.Context
var httpRoundTripperKey httpRoundTripperKeyType

// NewHarnessWithManager builds a Harness for an existing manager.
// deprecated: Prefer NewHarness, which can construct a manager and mock gcp etc.
func NewHarnessWithManager(ctx context.Context, t *testing.T, mgr manager.Manager) *Harness {
	h := &Harness{
		T:              t,
		Ctx:            ctx,
		client:         mgr.GetClient(),
		Manager:        mgr,
		preGenerations: make(map[string]int64),
	}
	return h
}

func (h *Harness) ClearPreGenerations() {
	if h.preGenerations != nil {
		clear(h.preGenerations)
	}
}

type HarnessOption func(*Harness)

func WithUserProjectOverride(userProjectOverride bool) HarnessOption {
	return func(h *Harness) {
		h.kccConfig.UserProjectOverride = userProjectOverride
	}
}

func FilterCRDs(filterCRDs func(gk schema.GroupKind) bool) HarnessOption {
	return func(h *Harness) {
		h.filterCRDs = filterCRDs
	}
}

func WithVCRPath(vcrPath string) HarnessOption {
	return func(h *Harness) {
		h.vcrPath = vcrPath
	}
}

func WithKubeTarget(kubeTarget string) HarnessOption {
	return func(h *Harness) {
		h.KubeTarget = kubeTarget
	}
}

// WithoutManager makes NewHarness set up the cluster, the CRDs and GCP, but not create or start
// the KCC manager. It is for tests that run the manager themselves, for example several of
// them under multi-cluster leader election. Such a test creates its managers from
// ManagerConfig, and serves the webhooks of Webhooks on WebhookServer.
func WithoutManager() HarnessOption {
	return func(h *Harness) {
		h.withoutManager = true
	}
}

// WithGCPFrom makes the harness use the mock GCP of another harness instead of creating its own,
// so that two clusters see the same cloud. Each harness still records the GCP requests of its
// own manager in its own Events.
func WithGCPFrom(other *Harness) HarnessOption {
	return func(h *Harness) {
		h.gcpFrom = other
	}
}

// envtestWebhookMutex prevents port collision races when running envtest in parallel.
// It locks the window between envtest allocating a free port and the manager binding it.
var envtestWebhookMutex sync.Mutex

// harnessGlobalMutex guards package-level globals initialized or mutated inside NewHarness.
var harnessGlobalMutex sync.Mutex

var (
	cachedCRDsOnce sync.Once
	cachedCRDs     []apiextensions.CustomResourceDefinition
	cachedCRDsErr  error
)

func loadAllCRDsCached() ([]apiextensions.CustomResourceDefinition, error) {
	cachedCRDsOnce.Do(func() {
		cachedCRDs, cachedCRDsErr = crdloader.LoadAllCRDs()
	})
	return cachedCRDs, cachedCRDsErr
}

type GCPTargetMode string

const (
	GCPTargetModeReal GCPTargetMode = "real"
	GCPTargetModeMock GCPTargetMode = "mock"
	GCPTargetModeVCR  GCPTargetMode = "vcr"
)

func WithGCPTarget(gcpTarget GCPTargetMode) HarnessOption {
	return func(h *Harness) {
		h.GCPTarget = gcpTarget
	}
}

func NewHarness(ctx context.Context, t *testing.T, opts ...HarnessOption) *Harness {
	ctx, ctxCancel := context.WithCancel(ctx)
	t.Cleanup(func() {
		ctxCancel()
	})
	log := log.FromContext(ctx)

	h := &Harness{
		T:              t,
		Ctx:            ctx,
		preGenerations: make(map[string]int64),
	}

	for _, opt := range opts {
		opt(h)
	}

	kccConfig := h.kccConfig
	// Prevent manager from binding to a port to serve prometheus metrics
	// since creating multiple managers for tests will fail if more than
	// one manager tries to bind to the same port.
	kccConfig.ManagerOptions.Metrics.BindAddress = "0"
	// Prevent manager from binding to a port to serve health probes since
	// creating multiple managers for tests will fail if more than one
	// manager tries to bind to the same port.
	kccConfig.ManagerOptions.HealthProbeBindAddress = "0"
	// configure caching
	nocache.OnlyCacheCCAndCCC(&kccConfig.ManagerOptions)

	// We also only cache CRDs that have our label; this is what the webhook does
	{
		innerNewCache := kccConfig.ManagerOptions.NewCache
		if innerNewCache == nil {
			innerNewCache = cache.New
		}

		crdKind := &unstructured.Unstructured{}
		crdKind.SetGroupVersionKind(schema.GroupVersionKind{
			Group:   "apiextensions.k8s.io",
			Version: "v1",
			Kind:    "CustomResourceDefinition",
		})

		kccConfig.ManagerOptions.NewCache = func(config *rest.Config, opts cache.Options) (cache.Cache, error) {
			opts.ByObject = map[client.Object]cache.ByObject{
				crdKind: {
					Label: labels.Set{
						k8s.KCCSystemLabel: "true",
					}.AsSelector(),
				},
			}
			return innerNewCache(config, opts)
		}
	}

	var webhooks []cnrmwebhook.Config
	var envtestLocked bool

	loadCRDs := true
	if h.KubeTarget == "" {
		h.KubeTarget = os.Getenv("E2E_KUBE_TARGET")
	}
	if h.KubeTarget == "envtest" {
		// Lock the mutex to prevent parallel tests from stealing the port envtest is about to pick
		envtestWebhookMutex.Lock()
		envtestLocked = true
		defer func() {
			// Ensure we always unlock if something panics or t.Fatalf is called early
			if envtestLocked {
				envtestWebhookMutex.Unlock()
				envtestLocked = false
			}
		}()
		whCfgs, err := testwebhook.GetTestCommonWebhookConfigs()
		if err != nil {
			h.Fatalf("error getting common wehbook configs: %v", err)
		}
		webhooks = append(webhooks, whCfgs...)

		env := &envtest.Environment{
			ControlPlaneStartTimeout: time.Minute,
			ControlPlaneStopTimeout:  time.Minute,
		}

		testenvironment.ConfigureWebhookInstallOptions(env, whCfgs)

		h.Logf("starting envtest apiserver")
		restConfig, err := env.Start()
		if err != nil {
			h.Fatalf("error starting test environment: %v", err)
		}

		t.Cleanup(func() {
			if err := env.Stop(); err != nil {
				h.Errorf("error stopping envtest environment: %v", err)
			}
		})

		h.restConfig = restConfig

		webhookOptions := webhook.Options{
			Port:    env.WebhookInstallOptions.LocalServingPort,
			Host:    env.WebhookInstallOptions.LocalServingHost,
			CertDir: env.WebhookInstallOptions.LocalServingCertDir,
		}
		kccConfig.ManagerOptions.WebhookServer = webhook.NewServer(webhookOptions)

		if pprofPath := os.Getenv("KUBEAPISERVER_CAPTURE_PPROF"); pprofPath != "" {
			pprofDone := make(chan error)
			t.Cleanup(func() {
				err := <-pprofDone
				if err != nil {
					t.Errorf("pprof failed: %v", err)
				}
			})
			doPprof := func() error {
				url := env.ControlPlane.GetAPIServer().SecureServing.URL("https", "debug/pprof/profile")
				url.RawQuery = "seconds=30"
				t.Logf("profiling with url %v", url)
				httpClient, err := rest.HTTPClientFor(restConfig)
				if err != nil {
					return fmt.Errorf("building http client: %w", err)
				}
				req, err := http.NewRequest("GET", url.String(), nil)
				if err != nil {
					return fmt.Errorf("error building request: %w", err)
				}
				response, err := httpClient.Do(req)
				if err != nil {
					return fmt.Errorf("doing pprof request: %w", err)
				}
				defer response.Body.Close()

				if response.StatusCode != 200 {
					return fmt.Errorf("unexpected response from pprof: %v", response.Status)
				}
				b, err := io.ReadAll(response.Body)
				if err != nil {
					return fmt.Errorf("reading pprof response: %w", err)
				}
				pprofName := strings.ReplaceAll(t.Name(), "/", "-") + ".pprof"
				pprofPath := filepath.Join(pprofPath, pprofName)
				if err := os.WriteFile(pprofPath, b, 0644); err != nil {
					return fmt.Errorf("writing pprof file %q: %w", pprofPath, err)
				}
				return nil
			}
			go func() {
				err := doPprof()
				if err != nil {
					t.Logf("error from pprof: %v", err)
				}
				pprofDone <- err
			}()
		}
	} else if h.KubeTarget == "mock" {
		k8s, err := mockkubeapiserver.NewMockKubeAPIServer(":0")
		if err != nil {
			h.Fatalf("error building mock kube-apiserver: %v", err)
		}

		addr, err := k8s.StartServing()
		if err != nil {
			h.Fatalf("error starting mock kube-apiserver: %v", err)
		}

		t.Cleanup(func() {
			if err := k8s.Stop(); err != nil {
				h.Errorf("error stopping mock kube-apiserver: %v", err)
			}
		})

		h.restConfig = &rest.Config{
			Host: addr.String(),
			ContentConfig: rest.ContentConfig{
				ContentType: "application/json",
			},
			// gotta go fast during tests -- we don't really care about overwhelming our test API server
			QPS:   1000.0,
			Burst: 2000.0,
		}
	} else {
		t.Fatalf("E2E_KUBE_TARGET=%q not supported", h.KubeTarget)
	}

	// Set up eventSinks for logging GCP and kube requests
	eventSinks := test.EventSinksFromContext(ctx)

	// Set up event sink for logging to a file, if ARTIFACTS env var is set
	if artifacts := os.Getenv("ARTIFACTS"); artifacts != "" {
		outputDir := filepath.Join(artifacts, "http-logs")
		if os.Getenv("E2E_PARALLEL") == "true" {
			outputDir = filepath.Join(outputDir, strings.ReplaceAll(t.Name(), "/", "_"))
		}
		dirSink := test.NewDirectoryEventSink(outputDir)
		ctx = test.AddSinkToContext(ctx, dirSink)
		eventSinks = append(eventSinks, dirSink)
	} else {
		log.Info("env var ARTIFACTS is not set; will not record http log")
	}

	// Set up logging of k8s requests
	logKubeRequests := true
	if logKubeRequests {
		kubeEvents := test.NewMemoryEventSink()
		h.KubeEvents = kubeEvents

		// Don't log these to general events (for now)
		kubeEventSinks := append(eventSinks, kubeEvents)

		wrapTransport := func(rt http.RoundTripper) http.RoundTripper {
			t := test.NewHTTPRecorder(rt, kubeEventSinks...)
			return t
		}
		h.restConfig.Wrap(wrapTransport)
	}

	// Set up capture of GCP requests
	{
		eventSink := test.NewMemoryEventSink()
		ctx = test.AddSinkToContext(ctx, eventSink)
		eventSinks = append(eventSinks, eventSink)
		h.Ctx = ctx

		h.Events = eventSink
	}

	// Log structuredreporting messages
	{
		if _, ok := structuredreporting.GetListenerFromContext(ctx); !ok {
			ctx = structuredreporting.ContextWithListener(ctx, &structuredreporting.DebugLogListener{})
		}
		h.Ctx = ctx
	}

	if h.client == nil {
		client, err := client.New(h.restConfig, client.Options{})
		if err != nil {
			h.Fatalf("error building client: %v", err)
		}
		h.client = client
	}

	harnessGlobalMutex.Lock()
	logging.SetupLogger()
	harnessGlobalMutex.Unlock()

	if loadCRDs {
		crds, err := loadAllCRDsCached()
		if err != nil {
			h.Fatalf("error loading crds: %v", err)
		}
		if len(crds) > 0 {
			start := time.Now()
			var wg sync.WaitGroup
			var errsMutex sync.Mutex
			var errs []error
			var installedCount int

			for i := range crds {
				crd := &crds[i]
				if h.filterCRDs != nil {
					gk := k8s.GetGroupKindFromCRD(crd)
					if !h.filterCRDs(gk) {
						continue
					}
				}
				h.installedGVKs = append(h.installedGVKs, schema.GroupVersionKind{
					Group:   crd.Spec.Group,
					Version: crd.Spec.Versions[0].Name,
					Kind:    crd.Spec.Names.Kind,
				})
				installedCount++
				wg.Add(1)
				log.V(2).Info("loading crd", "name", crd.GetName())

				go func() {
					defer wg.Done()
					if err := h.client.Create(ctx, crd.DeepCopy()); err != nil {
						errsMutex.Lock()
						defer errsMutex.Unlock()
						errs = append(errs, fmt.Errorf("error creating crd %v: %w", crd.GroupVersionKind(), err))
						return
					}
					h.waitForCRDReady(crd)
				}()
			}
			wg.Wait()
			if len(errs) != 0 {
				h.Fatalf("error creating crds: %v", errors.Join(errs...))
			}

			duration := time.Since(start)
			h.Logf("Installed %d CRDs in %v", installedCount, duration.Round(time.Millisecond))
			log.Info("Installed CRDs", "count", installedCount, "duration", duration)
		}
	}

	var mockCloudGRPCClientConnection *grpc.ClientConn
	if h.GCPTarget == "" {
		h.GCPTarget = GCPTargetMode(os.Getenv("E2E_GCP_TARGET"))
	}
	if h.GCPTarget == GCPTargetModeMock {
		var mockCloud mockgcp.Interface
		if h.gcpFrom != nil {
			if h.gcpFrom.MockGCP == nil {
				t.Fatalf("WithGCPFrom needs a harness that runs against mock GCP")
			}
			t.Logf("sharing the mock gcp of another harness")
			mockCloud = h.gcpFrom.MockGCP
		} else {
			t.Logf("creating mock gcp")
			mockCloud = mockgcp.NewMockRoundTripperForTest(t, h.client, storage.NewInMemoryStorage())
		}

		mockCloudGRPCClientConnection = mockCloud.NewGRPCConnection(ctx)
		h.MockGCP = mockCloud

		roundTripper := http.RoundTripper(mockCloud)

		ctx = context.WithValue(ctx, httpRoundTripperKey, roundTripper)
		h.Ctx = ctx

		kccConfig.HTTPClient = &http.Client{Transport: roundTripper}

		// Also hook the oauth2 library
		ctx = context.WithValue(ctx, oauth2.HTTPClient, kccConfig.HTTPClient)
		h.Ctx = ctx

		h.gcpAccessToken = "dummytoken"
		kccConfig.GCPAccessToken = h.gcpAccessToken

		h.registeredServices = mockCloud.(mockgcpregistry.Normalizer)
	} else if h.GCPTarget == GCPTargetModeReal {
		t.Logf("targeting real GCP")

		// We create registered services, even though we only use it for replacements
		var kubeClient client.Client // TODO: We should replace this, it didn't work
		mockCloud := mockgcp.NewMockRoundTripperForTest(t, kubeClient, storage.NewInMemoryStorage())
		h.registeredServices = mockCloud.(mockgcpregistry.Normalizer)
	} else if h.GCPTarget == GCPTargetModeVCR {
		t.Logf("creating vcr test")
	} else {
		t.Fatalf("E2E_GCP_TARGET=%q not supported", h.GCPTarget)
	}

	if h.GCPTarget == GCPTargetModeMock {
		// Some fixed-value fake org-ids for testing.
		// We used fixed values so that the output is predictable (for golden testing)
		harnessGlobalMutex.Lock()
		testgcp.TestFolderID.Set("123451001")
		testgcp.TestFolder2ID.Set("123451002")
		testgcp.TestOrgID.Set("123450001")
		testgcp.IsolatedTestOrgName.Set("isolated-test-org.example.com")
		testgcp.TestBillingAccountID.Set("123456-777777-000001")
		testgcp.TestBillingAccountIDForBillingResources.Set("123456-777777-000003")
		testgcp.IAMIntegrationTestsOrganizationID.Set("123450002")
		testgcp.IAMIntegrationTestsBillingAccountID.Set("123456-777777-000002")
		testgcp.TestAttachedClusterName.Set("xks-cluster")
		testgcp.TestDependentNoNetworkProjectID.Set("mock-project")
		testgcp.TestDependentOrgProjectID.Set("example-project-01")
		testgcp.TestDependentFolderProjectID.Set("example-project-02")
		testgcp.IdentityPlatformTestProject.Set("kcc-identity-platform")
		testgcp.RecaptchaEnterpriseTestProject.Set("kcc-recaptcha-enterprise")
		testgcp.TestKCCAlloyDBProject.Set("mock-project")
		testgcp.TestKCCAlloyDBProjectNumber.Set("518915279")
		testgcp.TestKCCAttachedClusterProject.Set("mock-project")
		testgcp.TestKCCAttachedClusterPlatformVersion.Set("1.30.0-gke.1")
		testgcp.TestSharedReservationsProject.Set("shared-reservations-project")
		harnessGlobalMutex.Unlock()

		crm := h.getCloudResourceManagerClient(kccConfig.HTTPClient)
		createProject := func(projectID string) *cloudresourcemanagerv1.Project {
			if h.gcpFrom != nil {
				// The harness that created this GCP also created its projects.
				found, err := crm.Projects.Get(projectID).Context(ctx).Do()
				if err != nil {
					t.Fatalf("FAIL: error reading project %q of the shared mock gcp: %v", projectID, err)
				}
				return found
			}
			req := &cloudresourcemanagerv1.Project{
				ProjectId: projectID,
			}
			op, err := crm.Projects.Create(req).Context(ctx).Do()
			if err != nil {
				t.Fatalf("error creating project %q: %v", projectID, err)
			}

			// Wait for the project to be created, up to 10 seconds.
			for i := 0; i < 100; i++ {
				if op.Done {
					break
				}
				time.Sleep(100 * time.Millisecond)
				latest, err := crm.Operations.Get(op.Name).Context(ctx).Do()
				if err != nil {
					t.Fatalf("error getting operation %q: %v", op.Name, err)
				}
				op = latest
			}
			if !op.Done {
				t.Fatalf("FAIL: expected mock create project operation %q to be done (timed out after 10 seconds); operation state was %+v", projectID, op)
			}
			found, err := crm.Projects.Get(projectID).Context(ctx).Do()
			if err != nil {
				t.Fatalf("FAIL: error reading created project %q: %v", projectID, err)
			}
			return found
		}
		createProject("shared-reservations-project")
		createProject("kcc-identity-platform")
		createProject("kcc-recaptcha-enterprise")

		// Initialize IdentityPlatform for kcc-identity-platform so config exists
		{
			req, err := http.NewRequestWithContext(ctx, "POST", "https://identitytoolkit.googleapis.com/v2/projects/kcc-identity-platform/identityPlatform:initializeAuth", strings.NewReader("{}"))
			if err != nil {
				t.Fatalf("error creating initializeAuth request: %v", err)
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := kccConfig.HTTPClient.Do(req)
			if err != nil {
				t.Fatalf("error initializing identity platform for mock: %v", err)
			}
			resp.Body.Close()
		}

		mockProject := createProject("mock-project")
		if strings.Contains(t.Name(), "apihubruntimeprojectattachment") || strings.Contains(t.Name(), "accesscontextmanagerserviceperimeter") {
			harnessGlobalMutex.Lock()
			prev := testgcp.TestDependentOrgProjectID.Get()
			testgcp.TestDependentOrgProjectID.Set("cnrm-barni-2")
			harnessGlobalMutex.Unlock()
			t.Cleanup(func() {
				harnessGlobalMutex.Lock()
				testgcp.TestDependentOrgProjectID.Set(prev)
				harnessGlobalMutex.Unlock()
			})
			if h.gcpFrom == nil {
				p := &cloudresourcemanagerv1.Project{
					ProjectId: "cnrm-barni-2",
					Name:      "Dependent Project",
					Parent: &cloudresourcemanagerv1.ResourceId{
						Id:   "123450001",
						Type: "organization",
					},
					Labels: map[string]string{
						"cnrm-test":       "true",
						"managed-by-cnrm": "true",
					},
				}
				op, err := crm.Projects.Create(p).Context(ctx).Do()
				if err != nil {
					t.Fatalf("error creating project cnrm-barni-2: %v", err)
				}
				for i := 0; i < 100; i++ {
					if op.Done {
						break
					}
					time.Sleep(100 * time.Millisecond)
					latest, err := crm.Operations.Get(op.Name).Context(ctx).Do()
					if err != nil {
						t.Fatalf("error getting operation: %v", err)
					}
					op = latest
				}
				billingClient, err := cloudbilling.NewService(ctx, option.WithHTTPClient(kccConfig.HTTPClient))
				if err != nil {
					t.Fatalf("error creating billing service: %v", err)
				}
				_, err = billingClient.Projects.UpdateBillingInfo("projects/cnrm-barni-2", &cloudbilling.ProjectBillingInfo{
					BillingAccountName: "billingAccounts/123456-777777-000001",
				}).Context(ctx).Do()
				if err != nil {
					t.Fatalf("error updating billing info for cnrm-barni-2: %v", err)
				}
			}
		}
		h.Project = testgcp.GCPProject{
			ProjectID:     mockProject.ProjectId,
			ProjectNumber: mockProject.ProjectNumber,
		}
	} else if h.GCPTarget == GCPTargetModeVCR && os.Getenv("VCR_MODE") == "replay" {
		h.gcpAccessToken = "dummytoken"
		kccConfig.GCPAccessToken = h.gcpAccessToken

		h.Project = testgcp.GCPProject{
			ProjectID:     "example-project",
			ProjectNumber: 123456789,
		}
		harnessGlobalMutex.Lock()
		testgcp.TestDependentOrgProjectID.Set("example-project-01")
		testgcp.TestDependentFolderProjectID.Set("example-project-02")
		testgcp.IdentityPlatformTestProject.Set("kcc-identity-platform")
		testgcp.RecaptchaEnterpriseTestProject.Set("kcc-recaptcha-enterprise")
		testgcp.TestOrgID.Set("123450001")
		testgcp.TestBillingAccountID.Set("123456-777777-000001")
		testgcp.TestBillingAccountIDForBillingResources.Set("123456-777777-000003")
		harnessGlobalMutex.Unlock()
	} else {
		h.Project = testgcp.GetDefaultProject(t)
	}

	if h.GCPTarget == GCPTargetModeVCR {
		// Initialize VCR recorder
		inputMode := os.Getenv("VCR_MODE")
		var vcrMode recorder.Mode
		if inputMode == "record" {
			vcrMode = recorder.ModeRecordOnly
		} else if inputMode == "replay" {
			vcrMode = recorder.ModeReplayOnly
		} else {
			t.Fatalf("[VCR] VCR_MODE should be set to record or replay; value %q is not known", inputMode)
		}
		path := filepath.Join(h.vcrPath, "_vcr_cassettes")
		// In replay mode, RealTransport is unnecessary because we simply replay existing cassettes.
		opts := &recorder.Options{
			CassetteName: filepath.Join(path, "nontf"),
			Mode:         vcrMode,
		}
		// In record mode, use the real GCP HTTP client's transport as the recorder's transport.
		// This way, the recorder is able to capture the real request/response pairs.
		if inputMode == "record" {
			// Intercept (and log) DCL and direct(non TF) requests
			if kccConfig.HTTPClient == nil {
				httpClient, err := google.DefaultClient(ctx, gcp.ClientScopes...)
				if err != nil {
					t.Fatalf("error creating the http client to be not used by TF: %v", err)
				}
				kccConfig.HTTPClient = httpClient
			}
			opts.RealTransport = kccConfig.HTTPClient.Transport
		}
		r, err := recorder.NewWithOptions(opts)
		if err != nil {
			t.Fatalf("[VCR] Failed create non TF vcr recorder: %v", err)
		}
		h.VCRRecorderNonTF = r
		kccConfig.HTTPClient = &http.Client{Transport: h.VCRRecorderNonTF}

		harnessGlobalMutex.Lock()
		// Intercept (and log) TF requests
		transport_tpg.DefaultHTTPClientTransformer = func(ctx context.Context, inner *http.Client) *http.Client {
			ret := inner
			if t := ctx.Value(httpRoundTripperKey); t != nil {
				ret = &http.Client{Transport: t.(http.RoundTripper)}
			}
			opts := &recorder.Options{
				CassetteName:  filepath.Join(path, "tf"),
				Mode:          vcrMode,
				RealTransport: ret.Transport,
			}
			r, err := recorder.NewWithOptions(opts)
			if err != nil {
				t.Fatalf("[VCR] Failed create TF vcr recorder: %v", err)
			}
			h.VCRRecorderTF = r
			ret = &http.Client{Transport: h.VCRRecorderTF}
			return ret
		}
		// Intercept (and log) OAuth requests
		transport_tpg.OAuth2HTTPClientTransformer = func(ctx context.Context, inner *http.Client) *http.Client {
			ret := inner
			if t := ctx.Value(httpRoundTripperKey); t != nil {
				ret = &http.Client{Transport: t.(http.RoundTripper)}
			}
			opts := &recorder.Options{
				CassetteName:  filepath.Join(path, "oauth"),
				Mode:          vcrMode,
				RealTransport: ret.Transport,
			}
			r, err := recorder.NewWithOptions(opts)
			if err != nil {
				t.Fatalf("[VCR] Failed create Oauth vcr recorder: %v", err)
			}
			h.VCRRecorderOauth = r
			ret = &http.Client{Transport: h.VCRRecorderOauth}
			return ret
		}
		harnessGlobalMutex.Unlock()
	} else {
		// Intercept (and log) GRPC requests
		grpcUnaryInterceptor := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			entry := &test.LogEntry{}

			entry.Request.URL = method
			entry.Request.Method = "GRPC"

			if req != nil {
				requestBytes, _ := protojson.Marshal(req.(proto.Message))
				entry.Request.Body = string(requestBytes)
			}

			if mockCloudGRPCClientConnection != nil {
				cc = mockCloudGRPCClientConnection
			} else if h.GCPTarget == GCPTargetModeReal && h.Project.ProjectID != "" {
				md, _ := metadata.FromOutgoingContext(ctx)
				if len(md.Get("x-goog-user-project")) == 0 {
					ctx = metadata.AppendToOutgoingContext(ctx, "x-goog-user-project", h.Project.ProjectID)
				}
			}
			err := invoker(ctx, method, req, reply, cc, opts...)

			if reply != nil {
				replyBytes, _ := protojson.Marshal(reply.(proto.Message))
				entry.Response.Body = string(replyBytes)
			}

			if err != nil {
				entry.Response.Status = fmt.Sprintf("error: %v", err)
			} else {
				entry.Response.Status = "OK"
			}

			sinks := test.EventSinksFromContext(ctx)
			if len(sinks) == 0 {
				sinks = eventSinks
			}
			for _, eventSink := range sinks {
				eventSink.AddHTTPEvent(ctx, entry)
			}
			return err
		}

		kccConfig.GRPCUnaryClientInterceptor = grpcUnaryInterceptor

		// Intercept (and log) DCL and direct(non TF) requests
		if len(eventSinks) != 0 {
			if kccConfig.HTTPClient == nil {
				httpClient, err := google.DefaultClient(ctx, gcp.ClientScopes...)
				if err != nil {
					t.Fatalf("error creating the http client to be used by DCL: %v", err)
				}
				if h.GCPTarget == GCPTargetModeReal && h.Project.ProjectID != "" {
					httpClient.Transport = &defaultQuotaProjectRoundTripper{
						quotaProject: h.Project.ProjectID,
						inner:        httpClient.Transport,
					}
				}
				kccConfig.HTTPClient = httpClient
			}
			t := test.NewHTTPRecorder(kccConfig.HTTPClient.Transport, eventSinks...)
			kccConfig.HTTPClient = &http.Client{Transport: t}
		}

		harnessGlobalMutex.Lock()
		transport_tpg.GRPCUnaryClientInterceptor = grpcUnaryInterceptor

		// Intercept (and log) TF requests
		transport_tpg.DefaultHTTPClientTransformer = func(ctx context.Context, inner *http.Client) *http.Client {
			ret := inner
			if t := ctx.Value(httpRoundTripperKey); t != nil {
				ret = &http.Client{Transport: t.(http.RoundTripper)}
			} else if h.GCPTarget == GCPTargetModeReal && h.Project.ProjectID != "" {
				copied := *ret
				copied.Transport = &defaultQuotaProjectRoundTripper{
					quotaProject: h.Project.ProjectID,
					inner:        ret.Transport,
				}
				ret = &copied
			}
			sinks := test.EventSinksFromContext(ctx)
			if len(sinks) == 0 {
				sinks = eventSinks
			}
			if len(sinks) != 0 {
				t := test.NewHTTPRecorder(ret.Transport, sinks...)
				ret = &http.Client{Transport: t}
			}
			return ret
		}

		// Intercept (and log) TF oauth requests
		transport_tpg.OAuth2HTTPClientTransformer = func(ctx context.Context, inner *http.Client) *http.Client {
			ret := inner
			if t := ctx.Value(httpRoundTripperKey); t != nil {
				ret = &http.Client{Transport: t.(http.RoundTripper)}
			}
			sinks := test.EventSinksFromContext(ctx)
			if len(sinks) == 0 {
				sinks = eventSinks
			}
			if len(sinks) != 0 {
				t := test.NewHTTPRecorder(ret.Transport, sinks...)
				ret = &http.Client{Transport: t}
			}
			return ret
		}
		harnessGlobalMutex.Unlock()
	}

	kccConfig.ManagerOptions.Logger = filterLogs(log)
	kccConfig.ManagerOptions.Controller.SkipNameValidation = ptr.To(true)
	kccConfig.SkipNameValidation = true

	harnessGlobalMutex.Lock()
	krmtotf.SetUserAgentForTerraformProvider()
	harnessGlobalMutex.Unlock()

	h.kccConfig = kccConfig
	h.webhooks = webhooks

	if h.withoutManager {
		// The test runs the manager, and serves the webhooks, itself.
		return h
	}

	// We must cancel the manager Context before cancelling the envtest Context
	// Create a context specifically for this, and register the test cleanup function
	// after the envtest cleanup function (these run last-in, first-out).
	// See https://github.com/kubernetes-sigs/controller-runtime/issues/1571#issuecomment-945535598
	var ctrlManagerShutdown sync.WaitGroup
	mgrContext, mgrContextCancel := context.WithCancel(ctx)
	t.Cleanup(func() {
		mgrContextCancel()
		// Wait for the manager to exit, cancel doesn't wait for the exist.
		// Otherwise the manager may still connect to kube-apiserver
		// during its shutdown, blocking the shutdown of kube-apiserver.
		t.Log("waiting for controller-runtime manager shutdown")
		ctrlManagerShutdown.Wait()
		t.Log("controller-runtime manager is shutdown")
	})

	mgr, err := kccmanager.New(mgrContext, h.restConfig, kccConfig)
	if err != nil {
		t.Fatalf("error creating new manager: %v", err)
	}
	h.Manager = mgr
	if len(webhooks) > 0 {
		server := mgr.GetWebhookServer()
		for _, cfg := range webhooks {
			handler := cfg.HandlerFunc(mgr)
			server.Register(cfg.Path, &webhook.Admission{Handler: handler})
		}
	}

	// Register the deletion defender controller.
	if err := registration.AddDeletionDefender(mgr, &controller.Deps{SkipNameValidation: kccConfig.SkipNameValidation}); err != nil {
		t.Fatalf("error adding registration controller for deletion defender controllers: %v", err)
	}
	// Start the manager, Start(...) is a blocking operation so it needs to be done asynchronously.
	ctrlManagerShutdown.Add(1)
	go func() {
		defer ctrlManagerShutdown.Done()

		err := mgr.Start(mgrContext)
		if err != nil {
			t.Errorf("error from mgr.Start: %v", err)
		}
	}()

	// Wait for the webhook server to start (mgr.Start runs asynchronously)
	if len(webhooks) > 0 {
		webhookWaitStart := time.Now()
		webhookTimeout := 90 * time.Second
		for {
			webhookStarted := mgr.GetWebhookServer().StartedChecker()
			req := &http.Request{}
			err := webhookStarted(req)
			if err == nil {
				break
			}
			if time.Since(webhookWaitStart) > webhookTimeout {
				t.Fatalf("webhook did not start within %v timeout", webhookTimeout)
			}
			t.Logf("waiting for webhook to start (%v)", err)
			time.Sleep(100 * time.Millisecond)
		}
	}

	// Wait for all controllers to register and their caches to sync before proceeding to avoid CPU starvation or starting tasks prematurely
	t.Log("waiting for controllers to register and cache to sync")
	cacheSyncCtx, cacheSyncCancel := context.WithTimeout(mgrContext, 2*time.Minute)
	defer cacheSyncCancel()
	if err := WaitUntilControllersAreRegistered(cacheSyncCtx, t, mgr, h.installedGVKs); err != nil {
		t.Fatalf("FAIL: error waiting for controllers to register and cache to sync: %v", err)
	}
	t.Log("controllers are registered and cache is synced")

	// The port is now successfully bound by the manager. We can safely release
	// the lock so other parallel tests can provision their own environments.
	if envtestLocked {
		envtestWebhookMutex.Unlock()
		envtestLocked = false
	}

	return h
}

func (t *Harness) FolderID() string {
	return testgcp.TestFolderID.Get()
}

func (h *Harness) RegisteredServices() mockgcpregistry.Normalizer {
	return h.registeredServices
}

// ExportParams returns the default parameters.Parameters to use for an export
func (h *Harness) ExportParams() exportparameters.Parameters {
	var exportParams exportparameters.Parameters
	exportParams.GCPAccessToken = h.gcpAccessToken
	exportParams.HTTPClient = h.kccConfig.HTTPClient
	exportParams.GRPCUnaryClientInterceptor = h.kccConfig.GRPCUnaryClientInterceptor
	return exportParams
}

func (h *Harness) CreateMockProject(ctx context.Context, projectID string) testgcp.GCPProject {
	crm := h.getCloudResourceManagerClient(h.kccConfig.HTTPClient)
	req := &cloudresourcemanagerv1.Project{
		ProjectId: projectID,
	}
	op, err := crm.Projects.Create(req).Context(ctx).Do()
	if err != nil {
		h.Fatalf("error creating project: %v", err)
	}
	for i := 0; i < 100; i++ {
		if op.Done {
			break
		}
		time.Sleep(100 * time.Millisecond)
		latest, err := crm.Operations.Get(op.Name).Context(ctx).Do()
		if err != nil {
			h.Fatalf("error getting operation %q: %v", op.Name, err)
		}
		op = latest
	}
	if !op.Done {
		h.Fatalf("FAIL: expected mock create project operation to be done; operation state was %+v", op)
	}
	found, err := crm.Projects.Get(req.ProjectId).Context(ctx).Do()
	if err != nil {
		h.Fatalf("FAIL: error reading created project: %v", err)
	}
	return testgcp.GCPProject{
		ProjectID:     found.ProjectId,
		ProjectNumber: found.ProjectNumber,
	}
}

func (h *Harness) getCloudResourceManagerClient(httpClient *http.Client) *cloudresourcemanagerv1.Service {
	s, err := cloudresourcemanagerv1.NewService(h.Ctx, option.WithHTTPClient(httpClient), option.WithUserAgent(gcp.KCCUserAgent()))
	if err != nil {
		h.Fatalf("error building cloudresourcemanagerv1 client: %v", err)
	}
	return s
}

func (h *Harness) GetClient() client.Client {
	return h.client
}

func (h *Harness) GetRESTConfig() *rest.Config {
	return h.restConfig
}

// ManagerConfig returns the configuration that NewHarness creates its KCC manager with. A
// manager created from it talks to this harness's GCP and records its requests in h.Events.
// It is for tests that use WithoutManager. The webhook server is not part of it: one manager
// per cluster serves the webhooks, see WebhookServer.
func (h *Harness) ManagerConfig() kccmanager.Config {
	cfg := h.kccConfig
	cfg.ManagerOptions.WebhookServer = nil
	return cfg
}

// WebhookServer returns the server that the API server calls for the webhooks of Webhooks, or
// nil if the harness installed none. With WithoutManager, the test adds it to a manager of
// its own and registers the webhooks on it.
func (h *Harness) WebhookServer() webhook.Server {
	return h.kccConfig.ManagerOptions.WebhookServer
}

// Webhooks returns the webhooks that the harness installed in the API server.
func (h *Harness) Webhooks() []cnrmwebhook.Config {
	return h.webhooks
}

func (h *Harness) GCPAuthorization() oauth2.TokenSource {
	return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: h.gcpAccessToken})
}

// GCPHTTPClient is the http.Client to use when talking to GCP
// It is wired up to our mocks for tests.
func (h *Harness) GCPHTTPClient() *http.Client {
	return h.kccConfig.HTTPClient
}

func MaybeSkip(t *testing.T, testKey string, resources []*unstructured.Unstructured) {
	// Note: we don't have the harness yet, we have to look to the env var
	gcpTarget := os.Getenv("E2E_GCP_TARGET")

	if gcpTarget == "mock" {
		for _, resource := range resources {
			gvk := resource.GroupVersionKind()

			// Special fake types for testing
			if gvk.Group == "" && gvk.Kind == "RunCLI" {
				continue
			}
			if gvk.Group == "" && gvk.Kind == "MockGCPBackdoor" {
				continue
			}
			if gvk.Group == "" && gvk.Kind == "SystemRun" {
				continue
			}
			if gvk.Group == "" && gvk.Kind == "HTTPRequest" {
				continue
			}
			if strings.Contains(testKey, "dclbasedresourceserviceaccountref") {
				t.Skip()
			}
			if strings.Contains(testKey, "networkservicesedgecacheoriginautogen") ||
				strings.Contains(testKey, "networkservicesedgecachekeysetautogen") ||
				strings.Contains(testKey, "iam/v1beta1/iamworkloadidentitypool") ||
				strings.Contains(testKey, "/dlpinspecttemplate/") ||
				strings.Contains(testKey, "bigquery/v1beta1/bigqueryjob") ||
				strings.Contains(testKey, "dlpstoredinfotype/bigqueryfieldstoredinfotype") ||
				strings.Contains(testKey, "dlpstoredinfotype/cloudstoragefilesetstoredinfotype") ||
				strings.Contains(testKey, "networksecurity/v1beta1/networksecurityclienttlspolicy") ||
				strings.Contains(testKey, "computebackendservice/globalcomputebackendservicesecuritysettings") {
				t.Skip("fixture does not have golden logs recorded against real GCP")
			}
			if strings.HasSuffix(testKey, "basic/compute/v1beta1/computenetworkendpointgroup") {
				t.Skip("skipping computenetworkendpointgroup fixture as it is not part of this test suite")
			}

			switch gvk.Group {
			case "core.cnrm.cloud.google.com":
				continue
			case "certificatemanager.cnrm.cloud.google.com":
				continue
			}

			switch gvk.GroupKind() {
			case schema.GroupKind{Group: "", Kind: "Secret"}:

			case schema.GroupKind{Group: "accessapproval.cnrm.cloud.google.com", Kind: "AccessApprovalSetting"}:

			case schema.GroupKind{Group: "accesscontextmanager.cnrm.cloud.google.com", Kind: "AccessContextManagerAccessPolicy"}:
			case schema.GroupKind{Group: "accesscontextmanager.cnrm.cloud.google.com", Kind: "AccessContextManagerAccessLevel"}:
			case schema.GroupKind{Group: "accesscontextmanager.cnrm.cloud.google.com", Kind: "AccessContextManagerGCPUserAccessBinding"}:
			case schema.GroupKind{Group: "accesscontextmanager.cnrm.cloud.google.com", Kind: "AccessContextManagerServicePerimeter"}:

			case schema.GroupKind{Group: "advisorynotifications.cnrm.cloud.google.com", Kind: "AdvisoryNotificationsSetting"}:

			case schema.GroupKind{Group: "alloydb.cnrm.cloud.google.com", Kind: "AlloyDBCluster"}:
			case schema.GroupKind{Group: "alloydb.cnrm.cloud.google.com", Kind: "AlloyDBInstance"}:
			case schema.GroupKind{Group: "alloydb.cnrm.cloud.google.com", Kind: "AlloyDBUser"}:

			case schema.GroupKind{Group: "apigateway.cnrm.cloud.google.com", Kind: "APIGatewayAPI"}:
			case schema.GroupKind{Group: "apigateway.cnrm.cloud.google.com", Kind: "APIGatewayAPIConfig"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubAPI"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubAttribute"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubCuration"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubDependency"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubDeployment"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubExternalAPI"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubHostProjectRegistration"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubInstance"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubPlugin"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubPluginInstance"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubRuntimeProjectAttachment"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "ApihubSpec"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubSpec"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubStyleGuide"}:
			case schema.GroupKind{Group: "apihub.cnrm.cloud.google.com", Kind: "APIHubVersion"}:

			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeAddonsConfig"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeEndpointAttachment"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeEnvgroup"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeEnvgroupAttachment"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeEnvironment"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeInstance"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeInstanceAttachment"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeNATAddress"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeOrganization"}:
			case schema.GroupKind{Group: "apigee.cnrm.cloud.google.com", Kind: "ApigeeSyncAuthorization"}:

			case schema.GroupKind{Group: "apikeys.cnrm.cloud.google.com", Kind: "APIKeysKey"}:

			case schema.GroupKind{Group: "artifactregistry.cnrm.cloud.google.com", Kind: "ArtifactRegistryAttachment"}:
			case schema.GroupKind{Group: "artifactregistry.cnrm.cloud.google.com", Kind: "ArtifactRegistryProjectSettings"}:
			case schema.GroupKind{Group: "artifactregistry.cnrm.cloud.google.com", Kind: "ArtifactRegistryRepository"}:
			case schema.GroupKind{Group: "artifactregistry.cnrm.cloud.google.com", Kind: "ArtifactRegistryRule"}:
			case schema.GroupKind{Group: "artifactregistry.cnrm.cloud.google.com", Kind: "ArtifactRegistryVPCSCConfig"}:

			case schema.GroupKind{Group: "asset.cnrm.cloud.google.com", Kind: "AssetFeed"}:
			case schema.GroupKind{Group: "asset.cnrm.cloud.google.com", Kind: "AssetSavedQuery"}:

			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRAutoProtectionPolicy"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRBackupPlan"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRBackupVault"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRDataSource"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRManagementServer"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRBackupPlanAssociation"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRRestoreTemplate"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRRestoreVerificationPlan"}:
			case schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRRestoreVerificationPlanAssociation"}:

			case schema.GroupKind{Group: "batch.cnrm.cloud.google.com", Kind: "BatchJob"}:
			case schema.GroupKind{Group: "batch.cnrm.cloud.google.com", Kind: "CloudBatchResourceAllowance"}:

			case schema.GroupKind{Group: "beyondcorp.cnrm.cloud.google.com", Kind: "BeyondCorpAppGateway"}:

			case schema.GroupKind{Group: "gkebackup.cnrm.cloud.google.com", Kind: "GKEBackupBackup"}:
			case schema.GroupKind{Group: "gkebackup.cnrm.cloud.google.com", Kind: "GKEBackupBackupChannel"}:
			case schema.GroupKind{Group: "gkebackup.cnrm.cloud.google.com", Kind: "GKEBackupBackupPlan"}:
			case schema.GroupKind{Group: "gkebackup.cnrm.cloud.google.com", Kind: "GKEBackupRestore"}:
			case schema.GroupKind{Group: "gkebackup.cnrm.cloud.google.com", Kind: "GKEBackupRestoreChannel"}:
			case schema.GroupKind{Group: "gkebackup.cnrm.cloud.google.com", Kind: "GKEBackupRestorePlan"}:

			case schema.GroupKind{Group: "beyondcorp.cnrm.cloud.google.com", Kind: "BeyondCorpAppConnector"}:

			case schema.GroupKind{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryDataset"}:
			case schema.GroupKind{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryDatasetAccess"}:
			case schema.GroupKind{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryJob"}:
			case schema.GroupKind{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryModel"}:
			case schema.GroupKind{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryTable"}:
			case schema.GroupKind{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryRoutine"}:
			case schema.GroupKind{Group: "bigquery.cnrm.cloud.google.com", Kind: "BigQueryRowAccessPolicy"}:

			case schema.GroupKind{Group: "bigqueryanalyticshub.cnrm.cloud.google.com", Kind: "BigQueryAnalyticsHubDataExchange"}:
			case schema.GroupKind{Group: "bigqueryanalyticshub.cnrm.cloud.google.com", Kind: "BigQueryAnalyticsHubListing"}:
			case schema.GroupKind{Group: "bigqueryanalyticshub.cnrm.cloud.google.com", Kind: "BigQueryAnalyticsHubQueryTemplate"}:
			case schema.GroupKind{Group: "bigqueryanalyticshub.cnrm.cloud.google.com", Kind: "BigQueryAnalyticsHubSubscription"}:

			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeCatalog"}:
			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeHiveCatalog"}:
			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeHiveDatabase"}:
			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeHiveTable"}:
			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeTable"}:
			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeDatabase"}:
			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeIcebergCatalog"}:
			case schema.GroupKind{Group: "bigquerybiglake.cnrm.cloud.google.com", Kind: "BigLakeIcebergNamespace"}:

			case schema.GroupKind{Group: "bigqueryconnection.cnrm.cloud.google.com", Kind: "BigQueryConnectionConnection"}:

			case schema.GroupKind{Group: "bigquerymigration.cnrm.cloud.google.com", Kind: "BigQueryMigrationMigrationWorkflow"}:

			case schema.GroupKind{Group: "bigquerydatatransfer.cnrm.cloud.google.com", Kind: "BigQueryDataTransferConfig"}:
			case schema.GroupKind{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationReservation"}:
			case schema.GroupKind{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationAssignment"}:
			case schema.GroupKind{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationCapacityCommitment"}:
			case schema.GroupKind{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationReservationGroup"}:
			case schema.GroupKind{Group: "bigqueryreservation.cnrm.cloud.google.com", Kind: "BigQueryReservationBIReservation"}:

			case schema.GroupKind{Group: "colab.cnrm.cloud.google.com", Kind: "ColabRuntime"}:
			case schema.GroupKind{Group: "colab.cnrm.cloud.google.com", Kind: "ColabRuntimeTemplate"}:

			case schema.GroupKind{Group: "gkehub.cnrm.cloud.google.com", Kind: "GKEHubFeature"}:
			case schema.GroupKind{Group: "gkehub.cnrm.cloud.google.com", Kind: "GKEHubMembership"}:
			case schema.GroupKind{Group: "gkehub.cnrm.cloud.google.com", Kind: "GKEHubFeatureMembership"}:
			case schema.GroupKind{Group: "gkehub.cnrm.cloud.google.com", Kind: "GKEHubFleet"}:

			case schema.GroupKind{Group: "gkemulticloud.cnrm.cloud.google.com", Kind: "GKEMulticloudAttachedCluster"}:

			case schema.GroupKind{Group: "cloudbuild.cnrm.cloud.google.com", Kind: "CloudBuildWorkerPool"}:
			case schema.GroupKind{Group: "cloudbuild.cnrm.cloud.google.com", Kind: "CloudBuildConnection"}:
			case schema.GroupKind{Group: "cloudbuild.cnrm.cloud.google.com", Kind: "CloudBuildBuild"}:
			case schema.GroupKind{Group: "cloudbuild.cnrm.cloud.google.com", Kind: "CloudBuildRepository"}:

			case schema.GroupKind{Group: "clouddeploy.cnrm.cloud.google.com", Kind: "CloudDeployDeliveryPipeline"}:
			case schema.GroupKind{Group: "clouddeploy.cnrm.cloud.google.com", Kind: "CloudDeployTarget"}:
			case schema.GroupKind{Group: "clouddeploy.cnrm.cloud.google.com", Kind: "CloudDeployDeployPolicy"}:
			case schema.GroupKind{Group: "clouddeploy.cnrm.cloud.google.com", Kind: "CloudDeployAutomation"}:
			case schema.GroupKind{Group: "clouddeploy.cnrm.cloud.google.com", Kind: "CloudDeployCustomTargetType"}:
			case schema.GroupKind{Group: "clouddeploy.cnrm.cloud.google.com", Kind: "CloudDeployRelease"}:
			case schema.GroupKind{Group: "clouddeploy.cnrm.cloud.google.com", Kind: "CloudDeployRollout"}:

			case schema.GroupKind{Group: "clouddms.cnrm.cloud.google.com", Kind: "CloudDMSConnectionProfile"}:

			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableAppProfile"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableAuthorizedView"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableBackup"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableCluster"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableInstance"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableTable"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableLogicalView"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableMaterializedView"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableGCPolicy"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableMemoryLayer"}:
			case schema.GroupKind{Group: "bigtable.cnrm.cloud.google.com", Kind: "BigtableSchemaBundle"}:

			case schema.GroupKind{Group: "billing.cnrm.cloud.google.com", Kind: "BillingAccount"}:
			case schema.GroupKind{Group: "billing.cnrm.cloud.google.com", Kind: "BillingProjectBillingInfo"}:
			case schema.GroupKind{Group: "billingbudgets.cnrm.cloud.google.com", Kind: "BillingBudgetsBudget"}:
			case schema.GroupKind{Group: "binaryauthorization.cnrm.cloud.google.com", Kind: "BinaryAuthorizationAttestor"}:

			case schema.GroupKind{Group: "cloudfunctions.cnrm.cloud.google.com", Kind: "CloudFunctionsFunction"}:
			case schema.GroupKind{Group: "cloudids.cnrm.cloud.google.com", Kind: "CloudIDSEndpoint"}:

			case schema.GroupKind{Group: "cloudidentity.cnrm.cloud.google.com", Kind: "CloudIdentityGroup"}:
			case schema.GroupKind{Group: "cloudidentity.cnrm.cloud.google.com", Kind: "CloudIdentityMembership"}:

			case schema.GroupKind{Group: "cloudnumberregistry.cnrm.cloud.google.com", Kind: "CloudNumberRegistryRegistryBook"}:

			case schema.GroupKind{Group: "cloudsecuritycompliance.cnrm.cloud.google.com", Kind: "CloudSecurityComplianceCloudControl"}:
			case schema.GroupKind{Group: "cloudsecuritycompliance.cnrm.cloud.google.com", Kind: "CloudSecurityComplianceFramework"}:
			case schema.GroupKind{Group: "cloudsecuritycompliance.cnrm.cloud.google.com", Kind: "CloudSecurityComplianceFrameworkDeployment"}:

			case schema.GroupKind{Group: "cloudquota.cnrm.cloud.google.com", Kind: "APIQuotaAdjusterSettings"}:
			case schema.GroupKind{Group: "cloudquota.cnrm.cloud.google.com", Kind: "APIQuotaPreference"}:

			case schema.GroupKind{Group: "containerattached.cnrm.cloud.google.com", Kind: "ContainerAttachedCluster"}:

			case schema.GroupKind{Group: "composer.cnrm.cloud.google.com", Kind: "ComposerEnvironment"}:
			case schema.GroupKind{Group: "composer.cnrm.cloud.google.com", Kind: "ComposerUserWorkloadsSecret"}:
			case schema.GroupKind{Group: "composer.cnrm.cloud.google.com", Kind: "ComposerUserWorkloadsConfigMap"}:

			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeAddress"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeBackendService"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeBackendServiceSignedURLKey"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeBackendBucket"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeBackendBucketSignedURLKey"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeDisk"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeFirewall"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeFirewallPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeFirewallPolicyRule"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNetworkFirewallPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNetworkFirewallPolicyRule"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeForwardingRule"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeFutureReservation"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeHealthCheck"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeHTTPHealthCheck"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeHTTPSHealthCheck"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInstantSnapshot"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInstantSnapshotGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInterconnectGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInterconnectAttachmentGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInterconnect"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInstance"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInstanceSetting"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInstanceGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInstanceGroupManager"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeInstanceTemplate"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeImage"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeMachineImage"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNetwork"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNetworkEdgeSecurityService"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeOrganizationSecurityPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeOrganizationSecurityPolicyAssociation"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeSecurityPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNodeGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNodeTemplate"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeManagedSSLCertificate"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeProjectMetadata"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRegionNetworkEndpointGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRegionPerInstanceConfig"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNetworkEndpointGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNetworkEndpoint"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeCommitment"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeReservation"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRouter"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRouterInterface"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRouterNAT"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeServiceAttachment"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeSSLCertificate"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeSSLPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRoute"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeSubnetwork"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeTargetGRPCProxy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeTargetHTTPProxy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeTargetHTTPSProxy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeTargetVPNGateway"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeVPNGateway"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeTargetHTTPProxy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeTargetSSLProxy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeTargetTCPProxy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeURLMap"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNetworkAttachment"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeExternalVPNGateway"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeResourcePolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeDiskResourcePolicyAttachment"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRegionDiskResourcePolicyAttachment"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeVMExtensionPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeGlobalVMExtensionPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeStoragePool"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeHealthAggregationPolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeHealthSource"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeCompositeHealthCheck"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeCrossSiteNetwork"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeWireGroup"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRolloutPlan"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeLicense"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputePublicAdvertisedPrefix"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputePublicDelegatedPrefix"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeRoutePolicy"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeSnapshotSetting"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeGlobalFrontendSetting"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputeNamedSet"}:
			case schema.GroupKind{Group: "compute.cnrm.cloud.google.com", Kind: "ComputePreviewFeature"}:

			case schema.GroupKind{Group: "container.cnrm.cloud.google.com", Kind: "ContainerCluster"}:
			case schema.GroupKind{Group: "container.cnrm.cloud.google.com", Kind: "ContainerNodePool"}:

			case schema.GroupKind{Group: "containeranalysis.cnrm.cloud.google.com", Kind: "ContainerAnalysisNote"}:

			case schema.GroupKind{Group: "datacatalog.cnrm.cloud.google.com", Kind: "DataCatalogEntry"}:
			case schema.GroupKind{Group: "datacatalog.cnrm.cloud.google.com", Kind: "DataCatalogEntryGroup"}:
			case schema.GroupKind{Group: "datacatalog.cnrm.cloud.google.com", Kind: "DataCatalogTag"}:
			case schema.GroupKind{Group: "datacatalog.cnrm.cloud.google.com", Kind: "DataCatalogTagTemplate"}:

			case schema.GroupKind{Group: "dataflow.cnrm.cloud.google.com", Kind: "DataflowFlexTemplateJob"}:
			case schema.GroupKind{Group: "dataflow.cnrm.cloud.google.com", Kind: "DataflowJob"}:

			case schema.GroupKind{Group: "dataform.cnrm.cloud.google.com", Kind: "DataformConfig"}:
			case schema.GroupKind{Group: "dataform.cnrm.cloud.google.com", Kind: "DataformFolder"}:
			case schema.GroupKind{Group: "dataform.cnrm.cloud.google.com", Kind: "DataformReleaseConfig"}:
			case schema.GroupKind{Group: "dataform.cnrm.cloud.google.com", Kind: "DataformRepository"}:
			case schema.GroupKind{Group: "dataform.cnrm.cloud.google.com", Kind: "DataformTeamFolder"}:
			case schema.GroupKind{Group: "dataform.cnrm.cloud.google.com", Kind: "DataformWorkflowConfig"}:
			case schema.GroupKind{Group: "dataform.cnrm.cloud.google.com", Kind: "DataformWorkspace"}:

			case schema.GroupKind{Group: "datamigration.cnrm.cloud.google.com", Kind: "DatabaseMigrationConversionWorkspace"}:
			case schema.GroupKind{Group: "datamigration.cnrm.cloud.google.com", Kind: "DatabaseMigrationMigrationJob"}:
			case schema.GroupKind{Group: "datamigration.cnrm.cloud.google.com", Kind: "DataMigrationMappingRule"}:
			case schema.GroupKind{Group: "datamigration.cnrm.cloud.google.com", Kind: "DatabaseMigrationPrivateConnection"}:

			case schema.GroupKind{Group: "datastream.cnrm.cloud.google.com", Kind: "DatastreamConnectionProfile"}:
			case schema.GroupKind{Group: "datastream.cnrm.cloud.google.com", Kind: "DatastreamPrivateConnection"}:
			case schema.GroupKind{Group: "datastream.cnrm.cloud.google.com", Kind: "DatastreamRoute"}:

			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexEntryGroup"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexEntryType"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexEntry"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexEntryLink"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexLake"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexMetadataJob"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexMetadataFeed"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexZone"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexAsset"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexEntity"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexPartition"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexTask"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexAspectType"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexDataProduct"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexDataAsset"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexDataScan"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexGlossary"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexGlossaryCategory"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexGlossaryTerm"}:
			case schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexEncryptionConfig"}:

			case schema.GroupKind{Group: "documentai.cnrm.cloud.google.com", Kind: "DocumentAIProcessorDefaultVersion"}:
			case schema.GroupKind{Group: "documentai.cnrm.cloud.google.com", Kind: "DocumentAIProcessorVersion"}:

			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocCluster"}:
			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocNodeGroup"}:
			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocJob"}:
			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocBatch"}:
			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocSession"}:
			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocSessionTemplate"}:
			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocAutoscalingPolicy"}:
			case schema.GroupKind{Group: "dataproc.cnrm.cloud.google.com", Kind: "DataprocWorkflowTemplate"}:

			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterSpace"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterCatalog"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterCatalogTemplate"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterCatalogTemplateRevision"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterApplicationTemplate"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterComponent"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterConnection"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterPolicy"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterApplication"}:
			case schema.GroupKind{Group: "designcenter.cnrm.cloud.google.com", Kind: "DesignCenterShare"}:

			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineDataStore"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineDataStoreTargetSite"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineSession"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineLicenseConfig"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineEngine"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineConversation"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineUserStore"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineServingConfig"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineSampleQuerySet"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineControl"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineSitemap"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineSchema"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineWidgetConfig"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineACLConfig"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineAssistant"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineDataConnector"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineCMEKConfig"}:
			case schema.GroupKind{Group: "discoveryengine.cnrm.cloud.google.com", Kind: "DiscoveryEngineIdentityMappingStore"}:

			case schema.GroupKind{Group: "dns.cnrm.cloud.google.com", Kind: "DNSManagedZone"}:
			case schema.GroupKind{Group: "dns.cnrm.cloud.google.com", Kind: "DNSPolicy"}:
			case schema.GroupKind{Group: "dns.cnrm.cloud.google.com", Kind: "DNSResponsePolicy"}:
			case schema.GroupKind{Group: "dns.cnrm.cloud.google.com", Kind: "DNSRecordSet"}:

			case schema.GroupKind{Group: "domains.cnrm.cloud.google.com", Kind: "DomainsRegistration"}:

			case schema.GroupKind{Group: "essentialcontacts.cnrm.cloud.google.com", Kind: "EssentialContactsContact"}:

			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMPartialPolicy"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMPolicy"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMPolicyMember"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMServiceAccount"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMServiceAccountKey"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMDenyPolicy"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMPolicyBinding"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMPrincipalAccessBoundaryPolicy"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMAccessPolicy"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMWorkloadIdentityPool"}:
			case schema.GroupKind{Group: "iam.cnrm.cloud.google.com", Kind: "IAMWorkforcePool"}:

			case schema.GroupKind{Group: "orgpolicy.cnrm.cloud.google.com", Kind: "OrgPolicyCustomConstraint"}:
			case schema.GroupKind{Group: "orgpolicy.cnrm.cloud.google.com", Kind: "OrgPolicyPolicy"}:

			case schema.GroupKind{Group: "osconfig.cnrm.cloud.google.com", Kind: "OSConfigGuestPolicy"}:

			case schema.GroupKind{Group: "oslogin.cnrm.cloud.google.com", Kind: "OSLoginSSHPublicKey"}:

			case schema.GroupKind{Group: "edgecontainer.cnrm.cloud.google.com", Kind: "EdgeContainerCluster"}:
			case schema.GroupKind{Group: "edgecontainer.cnrm.cloud.google.com", Kind: "EdgeContainerNodePool"}:

			case schema.GroupKind{Group: "edgenetwork.cnrm.cloud.google.com", Kind: "EdgeNetworkNetwork"}:
			case schema.GroupKind{Group: "edgenetwork.cnrm.cloud.google.com", Kind: "EdgeNetworkSubnet"}:

			case schema.GroupKind{Group: "eventarc.cnrm.cloud.google.com", Kind: "EventarcChannel"}:
			case schema.GroupKind{Group: "eventarc.cnrm.cloud.google.com", Kind: "EventarcChannelConnection"}:
			case schema.GroupKind{Group: "eventarc.cnrm.cloud.google.com", Kind: "EventarcEnrollment"}:
			case schema.GroupKind{Group: "eventarc.cnrm.cloud.google.com", Kind: "EventarcGoogleChannelConfig"}:
			case schema.GroupKind{Group: "eventarc.cnrm.cloud.google.com", Kind: "EventarcGoogleAPISource"}:
			case schema.GroupKind{Group: "eventarc.cnrm.cloud.google.com", Kind: "EventarcMessageBus"}:
			case schema.GroupKind{Group: "eventarc.cnrm.cloud.google.com", Kind: "EventarcPipeline"}:

			case schema.GroupKind{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreBackupSchedule"}:
			case schema.GroupKind{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreDatabase"}:
			case schema.GroupKind{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreDocument"}:
			case schema.GroupKind{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreField"}:
			case schema.GroupKind{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreIndex"}:
			case schema.GroupKind{Group: "firestore.cnrm.cloud.google.com", Kind: "FirestoreUserCred"}:

			case schema.GroupKind{Group: "filestore.cnrm.cloud.google.com", Kind: "FilestoreInstance"}:

			case schema.GroupKind{Group: "geminidataanalytics.cnrm.cloud.google.com", Kind: "GeminiDataAnalyticsConversation"}:
			case schema.GroupKind{Group: "geminidataanalytics.cnrm.cloud.google.com", Kind: "GeminiDataAnalyticsDataAgent"}:

			case schema.GroupKind{Group: "grafeas.cnrm.cloud.google.com", Kind: "GrafeasNote"}:

			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSKeyRing"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSCryptoKey"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSCryptoKeyVersion"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSAutokeyConfig"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSEKMConfig"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSEkmConnection"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSKeyHandle"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSImportJob"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSKeyRingImportJob"}:
			case schema.GroupKind{Group: "kms.cnrm.cloud.google.com", Kind: "KMSSecretCiphertext"}:

			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogMetric"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogBucket"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogSink"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogView"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLink"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogExclusion"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingLogScope"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingCMEKSetting"}:
			case schema.GroupKind{Group: "logging.cnrm.cloud.google.com", Kind: "LoggingSetting"}:

			case schema.GroupKind{Group: "memorystore.cnrm.cloud.google.com", Kind: "MemorystoreInstance"}:
			case schema.GroupKind{Group: "memorystore.cnrm.cloud.google.com", Kind: "MemorystoreInstanceEndpoint"}:
			case schema.GroupKind{Group: "memorystore.cnrm.cloud.google.com", Kind: "MemorystoreACLPolicy"}:
			case schema.GroupKind{Group: "memorystore.cnrm.cloud.google.com", Kind: "MemorystoreTokenAuthUser"}:
			case schema.GroupKind{Group: "memorystore.cnrm.cloud.google.com", Kind: "MemorystoreAuthToken"}:

			case schema.GroupKind{Group: "memcache.cnrm.cloud.google.com", Kind: "MemcacheInstance"}:
			case schema.GroupKind{Group: "metastore.cnrm.cloud.google.com", Kind: "MetastoreFederation"}:
			case schema.GroupKind{Group: "metastore.cnrm.cloud.google.com", Kind: "MetastoreBackup"}:
			case schema.GroupKind{Group: "metastore.cnrm.cloud.google.com", Kind: "MetastoreService"}:

			case schema.GroupKind{Group: "managedidentities.cnrm.cloud.google.com", Kind: "ManagedIdentitiesDomain"}:

			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaCluster"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaConsumerGroup"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaTopic"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaConnectCluster"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaConnector"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaACL"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaSchemaRegistry"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaSchemaConfig"}:
			case schema.GroupKind{Group: "managedkafka.cnrm.cloud.google.com", Kind: "ManagedKafkaSchemaMode"}:

			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringAlertPolicy"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringDashboard"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringGroup"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringMetricDescriptor"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringMonitoredProject"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringNotificationChannel"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringService"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringServiceLevelObjective"}:
			case schema.GroupKind{Group: "monitoring.cnrm.cloud.google.com", Kind: "MonitoringUptimeCheckConfig"}:

			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppActiveDirectory"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppBackup"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppBackupPolicy"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppBackupVault"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppHostGroup"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppKMSConfig"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppStoragePool"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppVolume"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetAppSnapshot"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetappQuotaRule"}:
			case schema.GroupKind{Group: "netapp.cnrm.cloud.google.com", Kind: "NetappReplication"}:

			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityServiceConnectionPolicy"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityInternalRange"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityRegionalEndpoint"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityHub"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityGroup"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivitySpoke"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityMulticloudDataTransferConfig"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityDestination"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityTransport"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityPolicyBasedRoute"}:
			case schema.GroupKind{Group: "networkconnectivity.cnrm.cloud.google.com", Kind: "NetworkConnectivityServiceConnectionToken"}:

			case schema.GroupKind{Group: "networkmanagement.cnrm.cloud.google.com", Kind: "NetworkManagementConnectivityTest"}:
			case schema.GroupKind{Group: "networkmanagement.cnrm.cloud.google.com", Kind: "NetworkManagementVPCFlowLogsConfig"}:

			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesMesh"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesServiceBinding"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesGateway"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesLBRouteExtension"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesLBTrafficExtension"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesLBEdgeExtension"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesWasmPlugin"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesHTTPRoute"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesAuthzExtension"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesServiceLBPolicy"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesEdgeCacheService"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesEdgeCacheOrigin"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesAgentGateway"}:
			case schema.GroupKind{Group: "networkservices.cnrm.cloud.google.com", Kind: "NetworkServicesEndpointPolicy"}:

			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityAddressGroup"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityAuthorizationPolicy"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityBackendAuthenticationConfig"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityAuthzPolicy"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityClientTLSPolicy"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityServerTLSPolicy"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityMirroringDeployment"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityMirroringDeploymentGroup"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityMirroringEndpointGroup"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityMirroringEndpointGroupAssociation"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityInterceptEndpointGroup"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityInterceptDeployment"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityInterceptDeploymentGroup"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityInterceptEndpointGroupAssociation"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecuritySACRealm"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityFirewallEndpoint"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityFirewallEndpointAssociation"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityTLSInspectionPolicy"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityGatewaySecurityPolicy"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityGatewaySecurityPolicyRule"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityDNSThreatDetector"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecuritySecurityProfileGroup"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecuritySecurityProfile"}:
			case schema.GroupKind{Group: "networksecurity.cnrm.cloud.google.com", Kind: "NetworkSecurityURLList"}:

			case schema.GroupKind{Group: "notebooks.cnrm.cloud.google.com", Kind: "NotebooksEnvironment"}:
			case schema.GroupKind{Group: "notebooks.cnrm.cloud.google.com", Kind: "NotebookInstance"}:
			case schema.GroupKind{Group: "notebooks.cnrm.cloud.google.com", Kind: "NotebookInstanceV2"}:
			case schema.GroupKind{Group: "notebooks.cnrm.cloud.google.com", Kind: "NotebooksExecution"}:
			case schema.GroupKind{Group: "notebooks.cnrm.cloud.google.com", Kind: "NotebooksSchedule"}:

			case schema.GroupKind{Group: "parametermanager.cnrm.cloud.google.com", Kind: "ParameterManagerParameter"}:
			case schema.GroupKind{Group: "parametermanager.cnrm.cloud.google.com", Kind: "ParameterManagerParameterVersion"}:
			case schema.GroupKind{Group: "parametermanager.cnrm.cloud.google.com", Kind: "ParameterManagerTemplate"}:

			case schema.GroupKind{Group: "privateca.cnrm.cloud.google.com", Kind: "PrivateCACAPool"}:
			case schema.GroupKind{Group: "privateca.cnrm.cloud.google.com", Kind: "PrivateCACertificateAuthority"}:
			case schema.GroupKind{Group: "privateca.cnrm.cloud.google.com", Kind: "PrivateCACertificateTemplate"}:

			case schema.GroupKind{Group: "privilegedaccessmanager.cnrm.cloud.google.com", Kind: "PrivilegedAccessManagerEntitlement"}:

			case schema.GroupKind{Group: "pubsub.cnrm.cloud.google.com", Kind: "PubSubSchema"}:
			case schema.GroupKind{Group: "pubsub.cnrm.cloud.google.com", Kind: "PubSubSnapshot"}:
			case schema.GroupKind{Group: "pubsub.cnrm.cloud.google.com", Kind: "PubSubSubscription"}:
			case schema.GroupKind{Group: "pubsub.cnrm.cloud.google.com", Kind: "PubSubTopic"}:

			case schema.GroupKind{Group: "redis.cnrm.cloud.google.com", Kind: "RedisInstance"}:
			case schema.GroupKind{Group: "redis.cnrm.cloud.google.com", Kind: "RedisCluster"}:
			case schema.GroupKind{Group: "redis.cnrm.cloud.google.com", Kind: "RedisClusterEndpoint"}:
			case schema.GroupKind{Group: "redis.cnrm.cloud.google.com", Kind: "RedisACLPolicy"}:
			case schema.GroupKind{Group: "redis.cnrm.cloud.google.com", Kind: "RedisTokenAuthUser"}:
			case schema.GroupKind{Group: "redis.cnrm.cloud.google.com", Kind: "RedisAuthToken"}:

			case schema.GroupKind{Group: "resourcemanager.cnrm.cloud.google.com", Kind: "Folder"}:
			case schema.GroupKind{Group: "resourcemanager.cnrm.cloud.google.com", Kind: "Project"}:
			case schema.GroupKind{Group: "resourcemanager.cnrm.cloud.google.com", Kind: "ResourceManagerTagHold"}:

			case schema.GroupKind{Group: "run.cnrm.cloud.google.com", Kind: "RunInstance"}:
			case schema.GroupKind{Group: "run.cnrm.cloud.google.com", Kind: "RunJob"}:
			case schema.GroupKind{Group: "run.cnrm.cloud.google.com", Kind: "RunService"}:
			case schema.GroupKind{Group: "run.cnrm.cloud.google.com", Kind: "RunWorkerPool"}:

			case schema.GroupKind{Group: "pubsublite.cnrm.cloud.google.com", Kind: "PubSubLiteReservation"}:
			case schema.GroupKind{Group: "pubsublite.cnrm.cloud.google.com", Kind: "PubSubLiteSubscription"}:
			case schema.GroupKind{Group: "pubsublite.cnrm.cloud.google.com", Kind: "PubSubLiteTopic"}:

			case schema.GroupKind{Group: "secretmanager.cnrm.cloud.google.com", Kind: "SecretManagerSecret"}:
			case schema.GroupKind{Group: "secretmanager.cnrm.cloud.google.com", Kind: "SecretManagerSecretVersion"}:
			case schema.GroupKind{Group: "secretmanager.cnrm.cloud.google.com", Kind: "SecretManagerBackup"}:

			case schema.GroupKind{Group: "securesourcemanager.cnrm.cloud.google.com", Kind: "SecureSourceManagerBranchRule"}:
			case schema.GroupKind{Group: "securesourcemanager.cnrm.cloud.google.com", Kind: "SecureSourceManagerHook"}:
			case schema.GroupKind{Group: "securesourcemanager.cnrm.cloud.google.com", Kind: "SecureSourceManagerInstance"}:
			case schema.GroupKind{Group: "securesourcemanager.cnrm.cloud.google.com", Kind: "SecureSourceManagerRepository"}:

			case schema.GroupKind{Group: "servicedirectory.cnrm.cloud.google.com", Kind: "ServiceDirectoryNamespace"}:
			case schema.GroupKind{Group: "servicedirectory.cnrm.cloud.google.com", Kind: "ServiceDirectoryService"}:
			case schema.GroupKind{Group: "servicedirectory.cnrm.cloud.google.com", Kind: "ServiceDirectoryEndpoint"}:

			case schema.GroupKind{Group: "servicenetworking.cnrm.cloud.google.com", Kind: "ServiceNetworkingConnection"}:
			case schema.GroupKind{Group: "servicenetworking.cnrm.cloud.google.com", Kind: "ServiceNetworkingPeeredDnsDomain"}:

			case schema.GroupKind{Group: "serviceusage.cnrm.cloud.google.com", Kind: "Service"}:

			case schema.GroupKind{Group: "serviceusage.cnrm.cloud.google.com", Kind: "ServiceIdentity"}:

			case schema.GroupKind{Group: "sql.cnrm.cloud.google.com", Kind: "SQLBlueGreenDeployment"}:
			case schema.GroupKind{Group: "sql.cnrm.cloud.google.com", Kind: "SQLDatabase"}:
			case schema.GroupKind{Group: "sql.cnrm.cloud.google.com", Kind: "SQLInstance"}:
			case schema.GroupKind{Group: "sql.cnrm.cloud.google.com", Kind: "SQLSSLCert"}:
			case schema.GroupKind{Group: "sql.cnrm.cloud.google.com", Kind: "SQLUser"}:
			case schema.GroupKind{Group: "sqladmin.cnrm.cloud.google.com", Kind: "SQLAdminBackup"}:
			case schema.GroupKind{Group: "sqladmin.cnrm.cloud.google.com", Kind: "SQLAdminCustomerManagedCertificateConfig"}:

			case schema.GroupKind{Group: "spanner.cnrm.cloud.google.com", Kind: "SpannerBackup"}:
			case schema.GroupKind{Group: "spanner.cnrm.cloud.google.com", Kind: "SpannerBackupSchedule"}:
			case schema.GroupKind{Group: "spanner.cnrm.cloud.google.com", Kind: "SpannerDatabase"}:
			case schema.GroupKind{Group: "spanner.cnrm.cloud.google.com", Kind: "SpannerInstance"}:
			case schema.GroupKind{Group: "spanner.cnrm.cloud.google.com", Kind: "SpannerInstanceConfig"}:
			case schema.GroupKind{Group: "spanner.cnrm.cloud.google.com", Kind: "SpannerInstancePartition"}:

			case schema.GroupKind{Group: "storage.cnrm.cloud.google.com", Kind: "StorageBucket"}:
			case schema.GroupKind{Group: "storage.cnrm.cloud.google.com", Kind: "StorageAnywhereCache"}:
			case schema.GroupKind{Group: "storage.cnrm.cloud.google.com", Kind: "StorageIntelligenceConfig"}:
			case schema.GroupKind{Group: "storage.cnrm.cloud.google.com", Kind: "StorageNotification"}:

			case schema.GroupKind{Group: "storage.cnrm.cloud.google.com", Kind: "StorageManagedFolder"}:

			case schema.GroupKind{Group: "tags.cnrm.cloud.google.com", Kind: "TagsLocationTagBinding"}:
			case schema.GroupKind{Group: "tags.cnrm.cloud.google.com", Kind: "TagsTagBinding"}:
			case schema.GroupKind{Group: "tags.cnrm.cloud.google.com", Kind: "TagsTagKey"}:
			case schema.GroupKind{Group: "tags.cnrm.cloud.google.com", Kind: "TagsTagValue"}:

			case schema.GroupKind{Group: "cloudtasks.cnrm.cloud.google.com", Kind: "TasksQueue"}:
			case schema.GroupKind{Group: "cloudtasks.cnrm.cloud.google.com", Kind: "TasksCMEKConfig"}:

			case schema.GroupKind{Group: "configdeployment.cnrm.cloud.google.com", Kind: "ConfigAutoMigrationConfig"}:
			case schema.GroupKind{Group: "configdeployment.cnrm.cloud.google.com", Kind: "ConfigDeployment"}:
			case schema.GroupKind{Group: "configdeployment.cnrm.cloud.google.com", Kind: "ConfigDeploymentGroup"}:
			case schema.GroupKind{Group: "configdeployment.cnrm.cloud.google.com", Kind: "ConfigPreview"}:

			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsQAScorecard"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsQAScorecardRevision"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsQaQuestion"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsPhraseMatcher"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsView"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsConversation"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsAnalysisRule"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsEncryptionSpec"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsSetting"}:
			case schema.GroupKind{Group: "contactcenterinsights.cnrm.cloud.google.com", Kind: "CCInsightsIssueModel"}:

			case schema.GroupKind{Group: "developerconnect.cnrm.cloud.google.com", Kind: "DevConnectInsightsConfig"}:
			case schema.GroupKind{Group: "developerconnect.cnrm.cloud.google.com", Kind: "DevConnectAccountConnector"}:
			case schema.GroupKind{Group: "developerconnect.cnrm.cloud.google.com", Kind: "DevConnectConnection"}:
			case schema.GroupKind{Group: "developerconnect.cnrm.cloud.google.com", Kind: "DeveloperConnectGitRepositoryLink"}:

			case schema.GroupKind{Group: "cloudtalentsolution.cnrm.cloud.google.com", Kind: "CloudTalentSolutionCompany"}:
			case schema.GroupKind{Group: "cloudtalentsolution.cnrm.cloud.google.com", Kind: "CloudTalentSolutionTenant"}:

			case schema.GroupKind{Group: "licensemanager.cnrm.cloud.google.com", Kind: "LicenseManagerConfiguration"}:

			case schema.GroupKind{Group: "workflows.cnrm.cloud.google.com", Kind: "WorkflowsWorkflow"}:
			case schema.GroupKind{Group: "workflowexecutions.cnrm.cloud.google.com", Kind: "WorkflowsExecution"}:

			case schema.GroupKind{Group: "workstations.cnrm.cloud.google.com", Kind: "WorkstationCluster"}:
			case schema.GroupKind{Group: "workstations.cnrm.cloud.google.com", Kind: "WorkstationConfig"}:
			case schema.GroupKind{Group: "workstations.cnrm.cloud.google.com", Kind: "Workstation"}:

			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIDataset"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAITensorboard"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAITensorboardExperiment"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIEndpoint"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIIndex"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIMetadataStore"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIFeatureGroup"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIFeaturestore"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIFeaturestoreEntityType"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIFeaturestoreEntityTypeFeature"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIExampleStore"}:
			case schema.GroupKind{Group: "vertexai.cnrm.cloud.google.com", Kind: "VertexAIDeploymentResourcePool"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "VertexAIFeatureOnlineStore"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformFeatureView"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformPipelineJob"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformSchedule"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "VertexAITrainingPipeline"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformModel"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformPersistentResource"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformReasoningEngine"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformOnlineEvaluator"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformCustomJob"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformHyperparameterTuningJob"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformModelDeploymentMonitoringJob"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformCachedContent"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformExecution"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformRAGCorpus"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformRAGEngineConfig"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformRAGFile"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformContext"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformArtifact"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformMetadataSchema"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformNotebookExecutionJob"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformModelMonitor"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformBatchPredictionJob"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformNasJob"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "VertexAIStudy"}:
			case schema.GroupKind{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformAgentAnomalyDetectionScope"}:

			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineCluster"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineDNSBindPermission"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineDNSForwarding"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineExternalAddress"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineHCXActivationKey"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineLoggingServer"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineManagementDNSZoneBinding"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineNetwork"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineNetworkPolicy"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineNetworkPeering"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEnginePrivateCloud"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineExternalAccessRule"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEnginePrivateConnection"}:
			case schema.GroupKind{Group: "vmwareengine.cnrm.cloud.google.com", Kind: "VMwareEngineSubnet"}:

			case schema.GroupKind{Group: "vpcaccess.cnrm.cloud.google.com", Kind: "VPCAccessConnector"}:

			case schema.GroupKind{Group: "agentregistry.cnrm.cloud.google.com", Kind: "AgentRegistryBinding"}:
			case schema.GroupKind{Group: "agentregistry.cnrm.cloud.google.com", Kind: "AgentRegistryService"}:
			case schema.GroupKind{Group: "agentregistry.cnrm.cloud.google.com", Kind: "AgentRegistrySkill"}:
			case schema.GroupKind{Group: "agentregistry.cnrm.cloud.google.com", Kind: "AgentRegistrySkillEncryptionSpec"}:
			case schema.GroupKind{Group: "agentregistry.cnrm.cloud.google.com", Kind: "AgentRegistrySkillRevision"}:

			case schema.GroupKind{Group: "apphub.cnrm.cloud.google.com", Kind: "AppHubApplication"}:
			case schema.GroupKind{Group: "apphub.cnrm.cloud.google.com", Kind: "AppHubBoundary"}:
			case schema.GroupKind{Group: "apphub.cnrm.cloud.google.com", Kind: "AppHubService"}:
			case schema.GroupKind{Group: "apphub.cnrm.cloud.google.com", Kind: "AppHubServiceProjectAttachment"}:
			case schema.GroupKind{Group: "apphub.cnrm.cloud.google.com", Kind: "AppHubWorkload"}:

			case schema.GroupKind{Group: "recaptchaenterprise.cnrm.cloud.google.com", Kind: "ReCAPTCHAEnterpriseFirewallPolicy"}:
			case schema.GroupKind{Group: "recaptchaenterprise.cnrm.cloud.google.com", Kind: "RecaptchaEnterpriseKey"}:
			case schema.GroupKind{Group: "recaptchaenterprise.cnrm.cloud.google.com", Kind: "ReCAPTCHAEnterprisePolicy"}:

			case schema.GroupKind{Group: "speech.cnrm.cloud.google.com", Kind: "SpeechConfig"}:
			case schema.GroupKind{Group: "speech.cnrm.cloud.google.com", Kind: "SpeechCustomClass"}:
			case schema.GroupKind{Group: "speech.cnrm.cloud.google.com", Kind: "SpeechPhraseSet"}:
			case schema.GroupKind{Group: "speech.cnrm.cloud.google.com", Kind: "SpeechRecognizer"}:

			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterGroup"}:
			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterImportDataFile"}:
			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterImportJob"}:
			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterPreferenceSet"}:
			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterReport"}:
			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterReportConfig"}:
			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterSetting"}:
			case schema.GroupKind{Group: "migrationcenter.cnrm.cloud.google.com", Kind: "MigrationCenterSource"}:
			case schema.GroupKind{Group: "modelarmor.cnrm.cloud.google.com", Kind: "ModelArmorTemplate"}:
			case schema.GroupKind{Group: "modelarmor.cnrm.cloud.google.com", Kind: "ModelArmorFloorSetting"}:
			case schema.GroupKind{Group: "billingbudgets.cnrm.cloud.google.com", Kind: "BillingBudgetsBudget"}:

			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowAgent"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowSipTrunk"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowGenerator"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowKnowledgeBase"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowConversationDataset"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowConversationModel"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowConversationProfile"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowCompanionAgent"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowGeneratorEvaluation"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowEncryptionSpec"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowAgent"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowEntityType"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowEnvironment"}:
			case schema.GroupKind{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowTool"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXAgent"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXEntityType"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXFlow"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXGenerator"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXPage"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXPlaybook"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXTransitionRouteGroup"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXWebhook"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXTool"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXGenerativeSetting"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXSecuritySetting"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXVersion"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXEnvironment"}:
			case schema.GroupKind{Group: "dialogflowcx.cnrm.cloud.google.com", Kind: "DialogflowCXIntent"}:

			case schema.GroupKind{Group: "securitycenter.cnrm.cloud.google.com", Kind: "SecurityCenterBigQueryExport"}:
			case schema.GroupKind{Group: "securitycenter.cnrm.cloud.google.com", Kind: "SecurityCenterMuteConfig"}:
			case schema.GroupKind{Group: "securitycenter.cnrm.cloud.google.com", Kind: "SecurityCenterResourceValueConfig"}:
			case schema.GroupKind{Group: "securitycenter.cnrm.cloud.google.com", Kind: "SecuritycenterEventThreatDetectionCustomModule"}:
			case schema.GroupKind{Group: "securitycenter.cnrm.cloud.google.com", Kind: "SecuritycenterSecurityHealthAnalyticsCustomModule"}:
			case schema.GroupKind{Group: "securitycentermanagement.cnrm.cloud.google.com", Kind: "SecurityCenterManagementEventThreatDetectionCustomModule"}:
			case schema.GroupKind{Group: "securitycentermanagement.cnrm.cloud.google.com", Kind: "SecurityCenterManagementSecurityHealthAnalyticsCustomModule"}:
			case schema.GroupKind{Group: "securitycentermanagement.cnrm.cloud.google.com", Kind: "SecurityCenterManagementSecurityCenterService"}:
			case schema.GroupKind{Group: "securityposture.cnrm.cloud.google.com", Kind: "SecurityposturePosture"}:
			case schema.GroupKind{Group: "securityposture.cnrm.cloud.google.com", Kind: "SecurityposturePostureDeployment"}:
			case schema.GroupKind{Group: "workloadmanager.cnrm.cloud.google.com", Kind: "WorkloadManagerEvaluation"}:
			case schema.GroupKind{Group: "devicestreaming.cnrm.cloud.google.com", Kind: "DeviceStreamingSession"}:
			case schema.GroupKind{Group: "hypercomputecluster.cnrm.cloud.google.com", Kind: "HypercomputeClusterCluster"}:
			case schema.GroupKind{Group: "ces.cnrm.cloud.google.com", Kind: "CESAgent"}:
			case schema.GroupKind{Group: "ces.cnrm.cloud.google.com", Kind: "CesAgent"}:
			case schema.GroupKind{Group: "ces.cnrm.cloud.google.com", Kind: "CESApp"}:
			case schema.GroupKind{Group: "ces.cnrm.cloud.google.com", Kind: "CESDeployment"}:
			case schema.GroupKind{Group: "ces.cnrm.cloud.google.com", Kind: "CESGuardrail"}:
			case schema.GroupKind{Group: "ces.cnrm.cloud.google.com", Kind: "CESTool"}:
			case schema.GroupKind{Group: "ces.cnrm.cloud.google.com", Kind: "CESToolset"}:

			case schema.GroupKind{Group: "vectorsearch.cnrm.cloud.google.com", Kind: "VectorSearchCollection"}:
			case schema.GroupKind{Group: "vectorsearch.cnrm.cloud.google.com", Kind: "VectorsearchIndex"}:

			case schema.GroupKind{Group: "configdelivery.cnrm.cloud.google.com", Kind: "ConfigDeliveryFleetPackage"}:
			case schema.GroupKind{Group: "configdelivery.cnrm.cloud.google.com", Kind: "ConfigDeliveryRelease"}:
			case schema.GroupKind{Group: "configdelivery.cnrm.cloud.google.com", Kind: "ConfigDeliveryResourceBundle"}:
			case schema.GroupKind{Group: "configdelivery.cnrm.cloud.google.com", Kind: "ConfigdeliveryVariant"}:

			case schema.GroupKind{Group: "saasservicemgmt.cnrm.cloud.google.com", Kind: "SaasServiceMgmtRelease"}:
			case schema.GroupKind{Group: "saasservicemgmt.cnrm.cloud.google.com", Kind: "SaaSServiceMgmtRollout"}:
			case schema.GroupKind{Group: "saasservicemgmt.cnrm.cloud.google.com", Kind: "SaaSServiceMgmtRolloutKind"}:
			case schema.GroupKind{Group: "saasservicemgmt.cnrm.cloud.google.com", Kind: "SaaSServiceMgmtSaaS"}:
			case schema.GroupKind{Group: "saasservicemgmt.cnrm.cloud.google.com", Kind: "SaaSServiceMgmtTenant"}:
			case schema.GroupKind{Group: "saasservicemgmt.cnrm.cloud.google.com", Kind: "SaaSServiceMgmtUnit"}:
			case schema.GroupKind{Group: "saasservicemgmt.cnrm.cloud.google.com", Kind: "SaaSServiceMgmtUnitKind"}:

			case schema.GroupKind{Group: "vmmigration.cnrm.cloud.google.com", Kind: "VMMigrationGroup"}:
			case schema.GroupKind{Group: "vmmigration.cnrm.cloud.google.com", Kind: "VMMigrationTargetProject"}:

			case schema.GroupKind{Group: "assuredworkloads.cnrm.cloud.google.com", Kind: "AssuredWorkloadsWorkload"}:

			case schema.GroupKind{Group: "storageinsights.cnrm.cloud.google.com", Kind: "StorageInsightsDatasetConfig"}:
			case schema.GroupKind{Group: "storageinsights.cnrm.cloud.google.com", Kind: "StorageInsightsReportConfig"}:

			case schema.GroupKind{Group: "servicemanagement.cnrm.cloud.google.com", Kind: "ServiceManagementManagedService"}:
			case schema.GroupKind{Group: "servicemanagement.cnrm.cloud.google.com", Kind: "ServiceManagementRollout"}:
			case schema.GroupKind{Group: "servicemanagement.cnrm.cloud.google.com", Kind: "ServiceManagementService"}:

			case schema.GroupKind{Group: "datalineage.cnrm.cloud.google.com", Kind: "DataLineageConfig"}:
			case schema.GroupKind{Group: "datalineage.cnrm.cloud.google.com", Kind: "DataLineageProcess"}:

			case schema.GroupKind{Group: "mapmanagement.cnrm.cloud.google.com", Kind: "MapManagementMapConfig"}:
			case schema.GroupKind{Group: "mapmanagement.cnrm.cloud.google.com", Kind: "MapManagementStyleConfig"}:

			case schema.GroupKind{Group: "livestream.cnrm.cloud.google.com", Kind: "LiveStreamAsset"}:
			case schema.GroupKind{Group: "livestream.cnrm.cloud.google.com", Kind: "LiveStreamChannel"}:
			case schema.GroupKind{Group: "livestream.cnrm.cloud.google.com", Kind: "LiveStreamClip"}:
			case schema.GroupKind{Group: "livestream.cnrm.cloud.google.com", Kind: "LiveStreamDVRSession"}:
			case schema.GroupKind{Group: "livestream.cnrm.cloud.google.com", Kind: "LiveStreamInput"}:
			case schema.GroupKind{Group: "livestream.cnrm.cloud.google.com", Kind: "LiveStreamPool"}:

			case schema.GroupKind{Group: "appengine.cnrm.cloud.google.com", Kind: "AppEngineApplication"}:
			case schema.GroupKind{Group: "appengine.cnrm.cloud.google.com", Kind: "AppEngineAuthorizedCertificate"}:
			case schema.GroupKind{Group: "appengine.cnrm.cloud.google.com", Kind: "AppEngineDomainMapping"}:
			case schema.GroupKind{Group: "appengine.cnrm.cloud.google.com", Kind: "AppEngineFirewallRule"}:
			case schema.GroupKind{Group: "appengine.cnrm.cloud.google.com", Kind: "AppEngineFlexibleAppVersion"}:
			case schema.GroupKind{Group: "appengine.cnrm.cloud.google.com", Kind: "AppEngineServiceSplitTraffic"}:
			case schema.GroupKind{Group: "appengine.cnrm.cloud.google.com", Kind: "AppEngineStandardAppVersion"}:

			case schema.GroupKind{Group: "financialservices.cnrm.cloud.google.com", Kind: "FinancialServicesBacktestResult"}:
			case schema.GroupKind{Group: "financialservices.cnrm.cloud.google.com", Kind: "FinancialServicesEngineConfig"}:
			case schema.GroupKind{Group: "financialservices.cnrm.cloud.google.com", Kind: "FinancialServicesInstance"}:
			case schema.GroupKind{Group: "financialservices.cnrm.cloud.google.com", Kind: "FinancialServicesModel"}:
			case schema.GroupKind{Group: "firebase.cnrm.cloud.google.com", Kind: "FirebaseProject"}:
			case schema.GroupKind{Group: "firebasehosting.cnrm.cloud.google.com", Kind: "FirebaseHostingSite"}:
			case schema.GroupKind{Group: "healthcare.cnrm.cloud.google.com", Kind: "HealthcareConsentStore"}:
			case schema.GroupKind{Group: "healthcare.cnrm.cloud.google.com", Kind: "HealthcareDataset"}:

			case schema.GroupKind{Group: "visionai.cnrm.cloud.google.com", Kind: "VisionAIApplication"}:

			case schema.GroupKind{Group: "connectors.cnrm.cloud.google.com", Kind: "ConnectorsConnection"}:

			case schema.GroupKind{Group: "dlp.cnrm.cloud.google.com", Kind: "DLPContentPolicy"}:
			case schema.GroupKind{Group: "dlp.cnrm.cloud.google.com", Kind: "DLPConnection"}:
			case schema.GroupKind{Group: "dlp.cnrm.cloud.google.com", Kind: "DLPJob"}:
			case schema.GroupKind{Group: "dlp.cnrm.cloud.google.com", Kind: "DLPDiscoveryConfig"}:
			case schema.GroupKind{Group: "dlp.cnrm.cloud.google.com", Kind: "DLPInspectTemplate"}:
			case schema.GroupKind{Group: "dlp.cnrm.cloud.google.com", Kind: "DLPStoredInfoType"}:

			case schema.GroupKind{Group: "websecurityscanner.cnrm.cloud.google.com", Kind: "WebSecurityScannerScanConfig"}:

			case schema.GroupKind{Group: "observability.cnrm.cloud.google.com", Kind: "ObservabilityTraceScope"}:
			case schema.GroupKind{Group: "observability.cnrm.cloud.google.com", Kind: "ObservabilityScope"}:
			case schema.GroupKind{Group: "observability.cnrm.cloud.google.com", Kind: "ObservabilityLink"}:
			case schema.GroupKind{Group: "observability.cnrm.cloud.google.com", Kind: "ObservabilitySetting"}:
			case schema.GroupKind{Group: "observability.cnrm.cloud.google.com", Kind: "ObservabilityBucket"}:

			case schema.GroupKind{Group: "ftp.cnrm.cloud.google.com", Kind: "FTPServer"}:
			case schema.GroupKind{Group: "ftp.cnrm.cloud.google.com", Kind: "FTPUser"}:

			case schema.GroupKind{Group: "agentidentity.cnrm.cloud.google.com", Kind: "AgentIdentityAuthProvider"}:

			case schema.GroupKind{Group: "auditmanager.cnrm.cloud.google.com", Kind: "AuditManagerAuditSchedule"}:

			case schema.GroupKind{Group: "iap.cnrm.cloud.google.com", Kind: "IAPTunnelDestGroup"}:

			case schema.GroupKind{Group: "lustre.cnrm.cloud.google.com", Kind: "LustreDirectoryPolicy"}:
			case schema.GroupKind{Group: "lustre.cnrm.cloud.google.com", Kind: "LustreInstance"}:
			case schema.GroupKind{Group: "lustre.cnrm.cloud.google.com", Kind: "LustreMirror"}:

			case schema.GroupKind{Group: "transcoder.cnrm.cloud.google.com", Kind: "TranscoderJobTemplate"}:

			case schema.GroupKind{Group: "translate.cnrm.cloud.google.com", Kind: "TranslateAdaptiveMTDataset"}:
			case schema.GroupKind{Group: "translate.cnrm.cloud.google.com", Kind: "TranslateDataset"}:
			case schema.GroupKind{Group: "translate.cnrm.cloud.google.com", Kind: "TranslateGlossary"}:
			case schema.GroupKind{Group: "translate.cnrm.cloud.google.com", Kind: "TranslateModel"}:

			case schema.GroupKind{Group: "retail.cnrm.cloud.google.com", Kind: "RetailCatalog"}:
			case schema.GroupKind{Group: "retail.cnrm.cloud.google.com", Kind: "RetailAttributesConfig"}:
			case schema.GroupKind{Group: "retail.cnrm.cloud.google.com", Kind: "RetailCompletionConfig"}:
			case schema.GroupKind{Group: "retail.cnrm.cloud.google.com", Kind: "RetailControl"}:
			case schema.GroupKind{Group: "retail.cnrm.cloud.google.com", Kind: "RetailGenerativeQuestionsFeatureConfig"}:
			case schema.GroupKind{Group: "retail.cnrm.cloud.google.com", Kind: "RetailModel"}:
			case schema.GroupKind{Group: "retail.cnrm.cloud.google.com", Kind: "RetailServingConfig"}:

			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseAutonomousDatabase"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseODBDNSZone"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseCloudExadataInfrastructure"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseCloudVMCluster"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseODBNetwork"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseODBSubnet"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseDatabaseConnection"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseGoldengateConnection"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseGoldengateConnectionAssignment"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseGoldengateDeployment"}:

			case schema.GroupKind{Group: "testing.cnrm.cloud.google.com", Kind: "TestingTestMatrix"}:

			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseExascaleDBStorageVault"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseExadbVMCluster"}:
			case schema.GroupKind{Group: "oracledatabase.cnrm.cloud.google.com", Kind: "OracleDatabaseDBSystem"}:

			case schema.GroupKind{Group: "cloudsupport.cnrm.cloud.google.com", Kind: "CloudSupportSupportEventSubscription"}:

			case schema.GroupKind{Group: "cloudcontrolspartner.cnrm.cloud.google.com", Kind: "CloudcontrolspartnerCustomer"}:

			case schema.GroupKind{Group: "tpu.cnrm.cloud.google.com", Kind: "TPUQueuedResource"}:

			case schema.GroupKind{Group: "identityplatform.cnrm.cloud.google.com", Kind: "IdentityPlatformConfig"}:

			default:
				t.Skipf("gk %v not suppported by mock gcp %v; skipping", gvk.GroupKind(), testKey)
			}
		}
	}
	if gcpTarget == "real" {
		if strings.Contains(testKey, "containercluster-databaseencryption-all") {
			t.Skip("skipping containercluster-databaseencryption-all on real GCP: All objects encryption is not supported in current GKE versions")
		}
		for _, resource := range resources {
			gvk := resource.GroupVersionKind()
			switch gvk.GroupKind() {
			case schema.GroupKind{Group: "cloudiot.cnrm.cloud.google.com", Kind: "CloudIoTDeviceRegistry"},
				schema.GroupKind{Group: "cloudiot.cnrm.cloud.google.com", Kind: "CloudIoTDevice"},
				schema.GroupKind{Group: "backupdr.cnrm.cloud.google.com", Kind: "BackupDRManagementServer"},
				schema.GroupKind{Group: "beyondcorp.cnrm.cloud.google.com", Kind: "BeyondCorpAppConnector"},
				schema.GroupKind{Group: "beyondcorp.cnrm.cloud.google.com", Kind: "BeyondCorpAppConnection"},
				schema.GroupKind{Group: "beyondcorp.cnrm.cloud.google.com", Kind: "BeyondCorpAppGateway"},
				schema.GroupKind{Group: "tpu.cnrm.cloud.google.com", Kind: "TPUNode"},
				schema.GroupKind{Group: "sourcerepo.cnrm.cloud.google.com", Kind: "SourceRepoRepository"},
				schema.GroupKind{Group: "mlengine.cnrm.cloud.google.com", Kind: "MLEngineModel"},
				schema.GroupKind{Group: "configcontroller.cnrm.cloud.google.com", Kind: "ConfigControllerInstance"},
				schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexDataTaxonomy"},
				schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexDataAttribute"},
				schema.GroupKind{Group: "dataplex.cnrm.cloud.google.com", Kind: "DataplexDataAttributeBinding"}:
				t.Skipf("gk %v uses a retired or discontinued GCP API/SKU on real GCP (%v); skipping", gvk.GroupKind(), testKey)
			}
		}
	}
	if gcpTarget == "vcr" {
		// TODO(yuhou): use a cleaner way(resource kind) to manage the allow list for vcr
		name := filepath.Base(testKey)
		switch name {
		// update test data requires regeneration of the vcr log, skip the test for now.
		// case "fullalloydbcluster":
		case "apikeyskeybasic":
		case "artifactregistryrepository":
		case "bigqueryconnectionconnection":
		case "bigqueryjob":
		case "certificatemanagercertificatemapentry":
		case "httpsfunction":
		case "cloudschedulerjob":
		case "globalcomputeforwardingrule":
		case "containernodepool":
		case "containeranalysisnote":
		case "dataproccluster":
		case "cloudstoragepathstoredinfotype":
		case "dnsrecordset":
		case "eventarctrigger":
		case "identityplatformoauthidpconfig":
		case "kmscryptokey":
		case "logginglogview":
		case "monitoringalertpolicy":
		case "networkconnectivityhub":
		case "networkservicesgrpcroute":
		case "osconfigguestpolicy":
		case "pubsublitereservation":
		case "androidrecaptchaenterprisekey":
		case "redisinstance":
		case "runservicebasic":
		case "secretmanagersecretversion":
		case "servicedirectorynamespace":
		case "servicenetworkingconnection":
		case "sourcereporepository":
		case "spannerdatabase":
		case "computenodegroup":
		case "computenodetemplate":
		case "privatecacapool":

		case "projectinorg":
		default:
			t.Skipf("test %v not suppported by vcr; skipping", testKey)
		}
	}
}

func (h *Harness) waitForCRDReady(obj client.Object) {
	start := time.Now()
	logger := log.FromContext(h.Ctx)

	apiVersion, kind := obj.GetObjectKind().GroupVersionKind().ToAPIVersionAndKind()
	name := obj.GetName()
	namespace := obj.GetNamespace()

	var lastStatus *teststatus.ObjectStatus

	id := types.NamespacedName{Name: name, Namespace: namespace}
	if err := wait.PollImmediate(2*time.Second, 2*time.Minute, func() (bool, error) {
		u := &unstructured.Unstructured{}
		u.SetAPIVersion(apiVersion)
		u.SetKind(kind)
		logger.V(2).Info("Testing to see if resource is ready", "kind", kind, "id", id)
		if err := h.GetClient().Get(h.Ctx, id, u); err != nil {
			logger.Info("Error getting resource", "kind", kind, "id", id, "error", err)
			return false, err
		}
		objectStatus := teststatus.GetObjectStatus(h.T, u)
		lastStatus = &objectStatus
		// CRDs do not have observedGeneration
		for _, condition := range objectStatus.Conditions {
			if condition.Type == "Established" && condition.Status == "True" {
				logger.V(2).Info("crd is ready", "kind", kind, "id", id)
				h.Logf("CRD %s ready in %v", name, time.Since(start).Round(time.Millisecond))
				return true, nil
			}
		}
		// This resource is not completely ready. Let's keep polling.
		logger.V(2).Info("CRD is not ready", "kind", kind, "id", id, "conditions", objectStatus.Conditions)
		return false, nil
	}); err != nil {
		u := &unstructured.Unstructured{}
		u.SetAPIVersion(apiVersion)
		u.SetKind(kind)
		if getErr := h.GetClient().Get(h.Ctx, id, u); getErr == nil {
			logger.Info("CRD status on timeout", "kind", kind, "id", id, "status", u.Object["status"])
		} else {
			logger.Info("Error retrieving CRD status on timeout", "kind", kind, "id", id, "error", getErr)
		}

		if lastStatus != nil {
			h.Fatalf("error while polling for ready on %v %v: %v (last status conditions: %v)", kind, id, err, lastStatus.Conditions)
		} else {
			h.Fatalf("error while polling for ready on %v %v: %v", kind, id, err)
		}
		return
	}
}

func (h *Harness) NoExtraGoldenFiles(glob string) {
	gotFiles, err := filepath.Glob(glob)
	if err != nil {
		h.Fatalf("error matching glob %q: %v", glob, err)
	}

	goldenFilesSet := sets.New(h.goldenFiles...)

	for _, gotFile := range gotFiles {
		abs, err := filepath.Abs(gotFile)
		if err != nil {
			h.Fatalf("error getting absolute path for %q: %v", gotFile, err)
		}
		if goldenFilesSet.Has(abs) {
			continue
		}

		h.Errorf("found extra file %q", gotFile)

		if os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
			if err := os.Remove(abs); err != nil {
				h.Errorf("error removing extra file %q", abs)
			}
		}
	}
}

func (h *Harness) AssertGoldenFileNotFound(path string) {
	if _, err := os.Stat(path); err == nil {
		h.Errorf("FAIL: found extra golden file %q", path)
		if os.Getenv("WRITE_GOLDEN_OUTPUT") != "" {
			if err := os.Remove(path); err != nil {
				h.Errorf("error removing extra file %q", path)
			}
		}
	}
}

func (h *Harness) CompareGoldenObject(p string, got []byte) {
	abs, err := filepath.Abs(p)
	if err != nil {
		h.Fatalf("error converting path %q to absolute path: %v", p, err)
	}
	h.goldenFiles = append(h.goldenFiles, abs)

	test.CompareGoldenObject(h.T, p, got)
}

func (h *Harness) CompareGoldenFile(p string, got string, normalizers ...func(s string) string) {
	abs, err := filepath.Abs(p)
	if err != nil {
		h.Fatalf("error converting path %q to absolute path: %v", p, err)
	}
	h.goldenFiles = append(h.goldenFiles, abs)

	test.CompareGoldenFile(h.T, p, got, normalizers...)
}

func (h *Harness) MustReadFile(p string) []byte {
	return test.MustReadFile(h.T, p)
}

func filterLogs(log logr.Logger) logr.Logger {
	f := &filterSink{sink: log.GetSink()}
	f.IgnoreMessages = sets.New[string]()
	f.IgnoreMessages.Insert("Registered controller")
	f.IgnoreMessages.Insert("Registered deletion-defender controller")
	f.IgnoreMessages.Insert("Starting Controller")
	f.IgnoreMessages.Insert("Starting EventSource")
	f.IgnoreMessages.Insert("Starting workers")
	f.IgnoreMessages.Insert("Shutdown signal received, waiting for all workers to finish")
	f.IgnoreMessages.Insert("All workers finished")
	return log.WithSink(f)
}

type filterSink struct {
	IgnoreMessages sets.Set[string]
	sink           logr.LogSink
}

// Init implements logr.LogSink
func (s *filterSink) Init(info logr.RuntimeInfo) {
	s.sink.Init(info)
}

// Enabled implements logr.LogSink
func (s *filterSink) Enabled(level int) bool {
	return s.sink.Enabled(level)
}

// Info implements logr.LogSink
func (s *filterSink) Info(level int, msg string, args ...any) {
	if s.IgnoreMessages.Has(msg) {
		return
	}
	s.sink.Info(level, msg, args...)
}

// WithValues implements logr.LogSink
func (s *filterSink) WithValues(keysAndValues ...any) logr.LogSink {
	return &filterSink{IgnoreMessages: s.IgnoreMessages, sink: s.sink.WithValues(keysAndValues...)}
}

// WithName implements logr.LogSink
func (s *filterSink) WithName(name string) logr.LogSink {
	return &filterSink{IgnoreMessages: s.IgnoreMessages, sink: s.sink.WithName(name)}
}

// Error implements logr.LogSink
func (s *filterSink) Error(err error, msg string, args ...any) {
	s.sink.Error(err, msg, args...)
}

func isGVKSupported(t *testing.T, gvk schema.GroupVersionKind) bool {
	if gvk.Kind == "IAMPolicy" || gvk.Kind == "IAMPolicyMember" || gvk.Kind == "IAMAuditConfig" {
		return true
	}
	config, err := resourceconfig.LoadConfig().GetControllersForGVK(gvk)
	if err != nil {
		t.Logf("warning: skipping GVK %v because error getting controller from static config: %v", gvk, err)
		return false
	}
	if config.DefaultController == k8s.ReconcilerTypeDirect {
		_, err := directregistry.GetModel(gvk.GroupKind())
		if err != nil {
			t.Logf("warning: skipping GVK %v because direct model has not been registered in directregistry (it might not be imported in register.go)", gvk)
			return false
		}
	}
	return true
}

type runnableGetter interface {
	GetRunnables() []manager.Runnable
	GetClient() client.Client
}

func WaitUntilControllersAreRegistered(ctx context.Context, t *testing.T, mgr manager.Manager, gvks []schema.GroupVersionKind) error {
	getter, ok := mgr.(runnableGetter)
	if !ok {
		t.Fatalf("FAIL: manager does not support retrieving runnables; cannot inspect runnables")
		return nil
	}

	if len(gvks) == 0 {
		// 1. Get all CRDs registered in the API server
		var crdList apiextensions.CustomResourceDefinitionList
		if err := getter.GetClient().List(ctx, &crdList); err != nil {
			return fmt.Errorf("failed to list CRDs: %w", err)
		}

		for _, crd := range crdList.Items {
			// Only check CRDs managed by KCC
			if crd.Labels != nil && crd.Labels["cnrm.cloud.google.com/managed-by-kcc"] == "true" {
				kind := crd.Spec.Names.Kind
				if kind == "ConfigConnector" || kind == "ConfigConnectorContext" {
					continue
				}
				gvks = append(gvks, schema.GroupVersionKind{
					Group:   crd.Spec.Group,
					Version: crd.Spec.Versions[0].Name,
					Kind:    kind,
				})
			} else {
				t.Logf("skipping CRD %s because it is not managed by KCC", crd.Name)
			}
		}
	}

	var expectedControllerNames []string
	for _, gvk := range gvks {
		kind := gvk.Kind
		if kind == "ConfigConnector" || kind == "ConfigConnectorContext" {
			continue
		}
		if !isGVKSupported(t, gvk) {
			continue
		}
		if kind == "IAMPolicy" {
			expectedControllerNames = append(expectedControllerNames, "iampolicy-controller")
		} else if kind == "IAMPolicyMember" {
			expectedControllerNames = append(expectedControllerNames, "iampolicymember-controller")
		} else if kind == "IAMAuditConfig" {
			expectedControllerNames = append(expectedControllerNames, "iamauditconfig-controller")
		} else {
			expectedControllerNames = append(expectedControllerNames, fmt.Sprintf("%s-parent-controller", strings.ToLower(kind)))
		}
	}

	// 2. Poll until we see all expected controllers in the manager's Runnables
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	unnamedLogged := make(map[reflect.Type]bool)
	var registeredNames map[string]bool

	for {
		runnables := getter.GetRunnables()
		registeredNames = make(map[string]bool)
		for _, r := range runnables {
			name := getRunnableName(r)
			if name != "" {
				registeredNames[name] = true
			} else {
				rt := reflect.TypeOf(r)
				if !unnamedLogged[rt] {
					unnamedLogged[rt] = true
					t.Logf("unable to get runnable name for runnable of type %T", r)
				}
			}
		}

		allRegistered := true
		var missing []string
		for _, expected := range expectedControllerNames {
			if !registeredNames[expected] {
				allRegistered = false
				missing = append(missing, expected)
			}
		}

		if allRegistered {
			break
		}

		select {
		case <-ctx.Done():
			var found []string
			for k := range registeredNames {
				found = append(found, k)
			}
			sort.Strings(found)
			return fmt.Errorf("timed out waiting for controllers to register. Missing: %v, Found: %v", missing, found)
		case <-ticker.C:
		}
	}

	// Log ready controllers on success
	var found []string
	for k := range registeredNames {
		found = append(found, k)
	}
	sort.Strings(found)
	t.Logf("all expected controllers registered: %v", found)

	// 3. Once all expected controllers are registered, wait for the cache/informer to sync
	if !mgr.GetCache().WaitForCacheSync(ctx) {
		return fmt.Errorf("timed out waiting for cache sync after controller registration")
	}

	return nil
}

func getRunnableName(r manager.Runnable) string {
	val := reflect.ValueOf(r)
	if val.Kind() == reflect.Ptr {
		val = val.Elem()
	}
	if val.Kind() != reflect.Struct {
		return ""
	}
	// Look for field named "Name" or "name"
	f := val.FieldByName("Name")
	if !f.IsValid() {
		f = val.FieldByName("name")
	}
	if f.IsValid() && f.Kind() == reflect.String {
		return f.String()
	}
	for i := 0; i < val.NumField(); i++ {
		field := val.Type().Field(i)
		if strings.ToLower(field.Name) == "name" {
			fv := val.Field(i)
			if fv.Kind() == reflect.String {
				return fv.String()
			}
		}
	}
	return ""
}
