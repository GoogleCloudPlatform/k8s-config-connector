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
	"context"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"

	operatorv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/apis/core/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/kccstate"
	corekccv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/core/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/config"
	dclcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/dcl"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/directbase"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register" // Register all direct controller models
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/registry"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/iam/auditconfig"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/iam/partialpolicy"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/iam/policy"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/iam/policymember"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/jitter"
	kccpredicate "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/predicate"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/resourceconfig"
	tfcontroller "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/tf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/clientconfig"
	dclconversion "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/conversion"
	dclcontainer "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/extension/container"
	dclmetadata "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/metadata"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/schema/dclschemaloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/stateintospec"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	tfprovider "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/tf/provider"

	mmdcl "github.com/GoogleCloudPlatform/declarative-resource-client-library/dcl"
	tfschema "github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	transport_tpg "github.com/hashicorp/terraform-provider-google-beta/google-beta/transport"
	"golang.org/x/oauth2"
	"google.golang.org/grpc"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
)

// tfTransportHooksMu serializes access to package-global transport_tpg hooks and registry.Init.
var tfTransportHooksMu sync.Mutex

// LocalAdoptionOptions configures a clusterless single-pass local-manifest adoption preview.
type LocalAdoptionOptions struct {
	// Objects allows passing pre-parsed KRM objects directly (primarily for programmatic/test callers).
	// When empty, manifests are loaded from Files, Dir, and/or UseStdin.
	Objects []*unstructured.Unstructured

	// Input manifest sources when Objects is empty.
	Files    []string
	Dir      string
	UseStdin bool
	Stdin    io.Reader

	// Default Kubernetes namespace (defaults to "default") and optional default GCP project ID.
	Namespace string
	Project   string

	// Optional Cloud Asset Inventory resource name (e.g. //storage.googleapis.com/my-bucket)
	// to cross-check against a single target resource.
	CAIName string

	// GCP client and rate limiting configuration.
	UpstreamGCPAuthorization  oauth2.TokenSource
	UpstreamGCPHTTPClient     *http.Client
	UpstreamGCPGRPCConnection *grpc.ClientConn
	UpstreamGCPQPS            float64
	UpstreamGCPBurst          int
}

// adoptionStructuredListener captures structuredreporting callbacks directly for a single
// resource pass, preserving Diff.IsNewObject and Diff.Fields without lossy merging.
type adoptionStructuredListener struct {
	mu     sync.Mutex
	diffs  []*structuredreporting.Diff
	errors []error
}

var _ structuredreporting.Listener = &adoptionStructuredListener{}

func (l *adoptionStructuredListener) OnError(_ context.Context, err error, _ ...any) {
	if err == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.errors = append(l.errors, err)
}

func (l *adoptionStructuredListener) OnDiff(_ context.Context, diff *structuredreporting.Diff) {
	if diff == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	cp := &structuredreporting.Diff{
		Controller:  diff.Controller,
		IsNewObject: diff.IsNewObject,
		Fields:      make([]structuredreporting.DiffField, len(diff.Fields)),
	}
	copy(cp.Fields, diff.Fields)
	l.diffs = append(l.diffs, cp)
}

func (l *adoptionStructuredListener) OnReconcileStart(_ context.Context, _ *unstructured.Unstructured, _ k8s.ReconcilerType) {
}

func (l *adoptionStructuredListener) OnReconcileEnd(_ context.Context, _ *unstructured.Unstructured, _ reconcile.Result, _ error, _ k8s.ReconcilerType) {
}

func (l *adoptionStructuredListener) Diffs() []*structuredreporting.Diff {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]*structuredreporting.Diff, len(l.diffs))
	copy(out, l.diffs)
	return out
}

func (l *adoptionStructuredListener) Errors() []error {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]error, len(l.errors))
	copy(out, l.errors)
	return out
}

// RunLocalAdoption executes a clusterless, strictly read-only single-pass adoption preview
// comparing local KRM YAML manifests against live GCP state (or MockGCP in tests).
func RunLocalAdoption(ctx context.Context, opts LocalAdoptionOptions) (*AdoptionReport, error) {
	if opts.CAIName != "" {
		if err := ValidateCAIName(opts.CAIName); err != nil {
			return nil, err
		}
	}

	rawObjects := opts.Objects
	if len(rawObjects) == 0 {
		var err error
		rawObjects, err = LoadManifestsFromInputs(opts.Files, opts.Dir, opts.UseStdin, opts.Stdin)
		if err != nil {
			return nil, err
		}
	}

	targets, supporting := SplitManifestEntries(rawObjects)
	if len(targets) == 0 {
		return nil, fmt.Errorf("no Config Connector resource manifests found in input")
	}
	if opts.CAIName != "" && len(targets) > 1 {
		return nil, fmt.Errorf("--cai-name can only be used when previewing a single resource manifest, found %d resources", len(targets))
	}

	scheme, err := newAdoptionScheme()
	if err != nil {
		return nil, err
	}
	kubeClient := newInMemoryKubeClient(scheme)
	defaultNS := opts.Namespace
	if defaultNS == "" {
		defaultNS = "default"
	}

	// Seed supporting Kubernetes objects (Namespace, Secret, ConfigMap, ConfigConnector, ConfigConnectorContext).
	hasCC := false
	cccNamespaces := make(map[string]bool)
	for _, s := range supporting {
		gvk := s.GroupVersionKind()
		if gvk.Group == "core.cnrm.cloud.google.com" && gvk.Kind == "ConfigConnector" {
			hasCC = true
		}
		isClusterScoped := (gvk.Group == "" && gvk.Kind == "Namespace") ||
			(gvk.Group == "core.cnrm.cloud.google.com" && gvk.Kind == "ConfigConnector")
		if !isClusterScoped && s.GetNamespace() == "" {
			s.SetNamespace(defaultNS)
		}
		if gvk.Group == "core.cnrm.cloud.google.com" && gvk.Kind == "ConfigConnectorContext" {
			cccNamespaces[s.GetNamespace()] = true
		}
		kubeClient.Seed(s)
	}

	// Normalize target namespaces and seed initial objects into memory so cross-resource
	// references can resolve during reconciliation. Synthetic managedFields are applied per-target
	// AFTER clusterless container defaulting to mirror kube-apiserver webhook-before-SSA ordering.
	targetNamespaces := make(map[string]bool)
	for _, target := range targets {
		if target.GetNamespace() == "" {
			target.SetNamespace(defaultNS)
		}
		targetNamespaces[target.GetNamespace()] = true
		kubeClient.Seed(target)
	}

	// Synthesize missing Namespace objects and apply --project as default Namespace annotation
	// (so explicit manifest spec.projectRef or resource annotations always take precedence).
	nsGVK := schema.GroupVersionKind{Group: "", Version: "v1", Kind: "Namespace"}
	for nsName := range targetNamespaces {
		existingNS, ok := kubeClient.GetStored(nsGVK, types.NamespacedName{Name: nsName})
		if !ok {
			nsObj := &unstructured.Unstructured{}
			nsObj.SetGroupVersionKind(nsGVK)
			nsObj.SetName(nsName)
			if opts.Project != "" {
				nsObj.SetAnnotations(map[string]string{
					k8s.ProjectIDAnnotation: opts.Project,
				})
			}
			kubeClient.Seed(nsObj)
		} else if opts.Project != "" {
			ann := existingNS.GetAnnotations()
			if ann == nil {
				ann = make(map[string]string)
			}
			if ann[k8s.ProjectIDAnnotation] == "" {
				ann[k8s.ProjectIDAnnotation] = opts.Project
				existingNS.SetAnnotations(ann)
				kubeClient.Seed(existingNS)
			}
		}
	}

	// If the user supplied a ConfigConnectorContext without a ConfigConnector, synthesize a
	// namespaced ConfigConnector so kccstate.FetchLiveKCCState loads the ConfigConnectorContext.
	if !hasCC && len(cccNamespaces) > 0 {
		ccObj := &unstructured.Unstructured{
			Object: map[string]any{
				"apiVersion": "core.cnrm.cloud.google.com/v1beta1",
				"kind":       "ConfigConnector",
				"metadata": map[string]any{
					"name": operatorv1beta1.ConfigConnectorAllowedName,
				},
				"spec": map[string]any{
					"mode": "namespaced",
				},
			},
		}
		kubeClient.Seed(ccObj)
		// Ensure every target namespace has a ConfigConnectorContext so FetchLiveKCCState succeeds.
		for nsName := range targetNamespaces {
			if !cccNamespaces[nsName] {
				cccObj := &unstructured.Unstructured{
					Object: map[string]any{
						"apiVersion": "core.cnrm.cloud.google.com/v1beta1",
						"kind":       "ConfigConnectorContext",
						"metadata": map[string]any{
							"name":      operatorv1beta1.ConfigConnectorContextAllowedName,
							"namespace": nsName,
						},
						"spec": map[string]any{},
					},
				}
				kubeClient.Seed(cccObj)
			}
		}
	}

	// Build strict read-only GCP interceptor with transport-level call recording.
	upstreamHTTP := opts.UpstreamGCPHTTPClient
	if upstreamHTTP == nil {
		upstreamHTTP = http.DefaultClient
	}
	hookGCP := newInterceptingGCPClient(upstreamHTTP, opts.UpstreamGCPAuthorization, opts.UpstreamGCPQPS, opts.UpstreamGCPBurst)
	hookGCP.SetAllowGRPCReads(true)
	hookGCP.SetUpstreamGRPCConn(opts.UpstreamGCPGRPCConnection)
	callRecorder := NewGCPCallRecorder()
	hookGCP.SetCallRecorder(callRecorder)

	gcpHTTPClient := hookGCP.HTTPClient()
	grpcUnaryInterceptor := hookGCP.GRPCUnaryClientInterceptor()

	// CRITICAL ORDERING: Attach httpRoundTripperKey and oauth2.HTTPClient to ctx BEFORE tfprovider.New!
	ctx = context.WithValue(ctx, httpRoundTripperKey, hookGCP.HTTPRoundTripper())
	ctx = context.WithValue(ctx, oauth2.HTTPClient, gcpHTTPClient)

	// Guard package-global transport_tpg hooks and direct registry initialization.
	tfTransportHooksMu.Lock()
	origGRPC := transport_tpg.GRPCUnaryClientInterceptor
	origDefaultHTTP := transport_tpg.DefaultHTTPClientTransformer
	origOAuth2HTTP := transport_tpg.OAuth2HTTPClientTransformer

	transport_tpg.GRPCUnaryClientInterceptor = grpcUnaryInterceptor
	transport_tpg.DefaultHTTPClientTransformer = func(reqCtx context.Context, inner *http.Client) *http.Client {
		if t := reqCtx.Value(httpRoundTripperKey); t != nil {
			if ic, ok := t.(*interceptingGCPClient); ok {
				return ic.HTTPClient()
			}
			return &http.Client{
				Transport:     t.(http.RoundTripper),
				CheckRedirect: rejectCrossHostRedirect,
			}
		}
		return gcpHTTPClient
	}
	transport_tpg.OAuth2HTTPClientTransformer = func(reqCtx context.Context, inner *http.Client) *http.Client {
		if t := reqCtx.Value(httpRoundTripperKey); t != nil {
			if ic, ok := t.(*interceptingGCPClient); ok {
				return ic.HTTPClient()
			}
			return &http.Client{
				Transport:     t.(http.RoundTripper),
				CheckRedirect: rejectCrossHostRedirect,
			}
		}
		return gcpHTTPClient
	}
	defer func() {
		transport_tpg.GRPCUnaryClientInterceptor = origGRPC
		transport_tpg.DefaultHTTPClientTransformer = origDefaultHTTP
		transport_tpg.OAuth2HTTPClientTransformer = origOAuth2HTTP
		tfTransportHooksMu.Unlock()
	}()

	// Initialize TF provider with EnableMetricsTransport=false (prevents overwriting hooks) and
	// GCPAccessToken="dummytoken" as a defense-in-depth failsafe so no TF request that somehow
	// bypasses HTTPClient transformers can authenticate to GCP. All TF HTTP reads have their real
	// Authorization header injected by interceptingGCPClient.RoundTrip. Note that TF's Bigtable
	// gRPC client factory (BigtableInstance, BigtableTable, and TF-mode BigtableGCPolicy) uses
	// this token as dial-level PerRPCCredentials (evaluated after UnaryClientInterceptor), so
	// live-GCP TF Bigtable gRPC reads intentionally fail closed with Unauthenticated rather than
	// weakening the TF dummytoken failsafe; Direct gRPC controllers (such as BigtableCluster,
	// BigtableBackup, or BigtableGCPolicy with cnrm.cloud.google.com/reconciler: direct) use
	// directTokenSource below guarded by GRPCUnaryClientInterceptor.
	tfCfg := tfprovider.NewConfig()
	tfCfg.EnableMetricsTransport = false
	tfCfg.GCPAccessToken = "dummytoken"
	tfProvider, err := tfprovider.New(ctx, tfCfg)
	if err != nil {
		return nil, fmt.Errorf("initializing Terraform provider: %w", err)
	}

	smLoader, err := servicemappingloader.New()
	if err != nil {
		return nil, fmt.Errorf("loading service mappings: %w", err)
	}

	// Initialize DCL schema loader, converter, and client config with strict read-only HTTPClient.
	dclSchemaLoader, err := dclschemaloader.New()
	if err != nil {
		return nil, fmt.Errorf("initializing DCL schema loader: %w", err)
	}
	serviceMetaLoader := dclmetadata.New()
	dclConverter := dclconversion.New(dclSchemaLoader, serviceMetaLoader)

	if gcpHTTPClient == nil {
		return nil, fmt.Errorf("internal error: read-only GCP HTTP client is nil")
	}
	dclOptions := clientconfig.Options{}
	dclOptions.HTTPClient = gcpHTTPClient
	dclOptions.UserAgent = gcp.KCCUserAgent()
	dclOptions.EnableMetricsTransport = false
	dclConfig, err := clientconfig.New(ctx, dclOptions)
	if err != nil {
		return nil, fmt.Errorf("initializing DCL client config: %w", err)
	}

	// Initialize Direct controller registry with strict read-only HTTPClient and gRPC interceptor.
	directTokenSource := oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "dummytoken"})
	if opts.UpstreamGCPGRPCConnection == nil && opts.UpstreamGCPAuthorization != nil {
		// Real GCP gRPC reads require valid credentials; mutating/unknown gRPC methods are
		// hard-blocked in GRPCUnaryClientInterceptor before invoker is ever called.
		directTokenSource = opts.UpstreamGCPAuthorization
	}
	directCfg := &config.ControllerConfig{
		HTTPClient:                 gcpHTTPClient,
		GRPCUnaryClientInterceptor: grpcUnaryInterceptor,
		GCPTokenSource:             directTokenSource,
		UserAgent:                  gcp.KCCUserAgent(),
		EnableMetricsTransport:     false,
		SkipNameValidation:         true,
	}
	if err := directCfg.Init(ctx); err != nil {
		return nil, fmt.Errorf("initializing direct controller config: %w", err)
	}
	if err := registry.Init(ctx, directCfg); err != nil {
		return nil, fmt.Errorf("initializing direct controller registry: %w", err)
	}

	crdSynth := newInMemoryCRDSynthesizer(smLoader, dclSchemaLoader, serviceMetaLoader)
	jitterGen := jitter.NewDefaultGenerator(smLoader, serviceMetaLoader)
	defaulters := []k8s.Defaulter{stateintospec.NewStateIntoSpecDefaulter(kubeClient)}
	eventRecorder := &capturingEventRecorder{}
	mgr := newInMemoryManager(ctx, kubeClient, eventRecorder)

	runtimeDeps := &adoptionRuntimeDeps{
		mgr:          mgr,
		kubeClient:   kubeClient,
		tfProvider:   tfProvider,
		smLoader:     smLoader,
		dclConverter: dclConverter,
		dclConfig:    dclConfig,
		crdSynth:     crdSynth,
		jitterGen:    jitterGen,
		defaulters:   defaulters,
	}

	report := &AdoptionReport{
		Resources: make([]ResourceAdoptionResult, 0, len(targets)),
	}

	for _, target := range targets {
		callRecorder.Reset()
		eventRecorder.Reset()

		// Replicate KCC's container-annotation admission webhook defaulting BEFORE synthesizing
		// Server-Side Apply managedFields so defaulted spec.projectRef / container annotations
		// are captured in FieldsV1 identically to kube-apiserver mutating-webhook-before-SSA ordering.
		nsTyped := &corev1.Namespace{}
		if err := kubeClient.Get(ctx, types.NamespacedName{Name: target.GetNamespace()}, nsTyped); err == nil {
			if err := applyClusterlessContainerDefaults(target, nsTyped, scheme, smLoader, dclSchemaLoader, serviceMetaLoader); err != nil {
				res := EvaluateAdoption(AdoptionEvalInput{
					Object:         target,
					DefaultProject: opts.Project,
					CAIName:        opts.CAIName,
					ReconcileErr:   err,
				})
				report.Resources = append(report.Resources, res)
				continue
			}
		}
		if err := EnsureSyntheticManagedFields(target); err != nil {
			res := EvaluateAdoption(AdoptionEvalInput{
				Object:         target,
				DefaultProject: opts.Project,
				CAIName:        opts.CAIName,
				ReconcileErr:   fmt.Errorf("synthesizing managedFields for %s %s/%s: %w", target.GetKind(), target.GetNamespace(), target.GetName(), err),
			})
			report.Resources = append(report.Resources, res)
			continue
		}
		kubeClient.Seed(target)

		nn := types.NamespacedName{
			Namespace: target.GetNamespace(),
			Name:      target.GetName(),
		}
		seededTarget, ok := kubeClient.GetStored(target.GroupVersionKind(), nn)
		if !ok {
			seededTarget = target.DeepCopy()
		}

		listener := &adoptionStructuredListener{}
		resCtx := structuredreporting.ContextWithListener(ctx, listener)
		resCtx = k8s.ContextWithUnstructured(resCtx, seededTarget)

		ctrlType, err := determineAdoptionControllerType(resCtx, kubeClient, seededTarget)
		if err != nil {
			res := EvaluateAdoption(AdoptionEvalInput{
				Object:         seededTarget,
				DefaultProject: opts.Project,
				CAIName:        opts.CAIName,
				ReconcileErr:   err,
			})
			report.Resources = append(report.Resources, res)
			continue
		}

		resCtx = structuredreporting.ContextWithReconcilerType(resCtx, ctrlType)

		reconciler, err := runtimeDeps.buildReconciler(seededTarget, ctrlType)
		if err != nil {
			res := EvaluateAdoption(AdoptionEvalInput{
				Object:         seededTarget,
				ControllerType: ctrlType,
				DefaultProject: opts.Project,
				CAIName:        opts.CAIName,
				ReconcileErr:   err,
			})
			report.Resources = append(report.Resources, res)
			continue
		}

		_, reconcileErr := reconciler.Reconcile(resCtx, reconcile.Request{NamespacedName: nn})

		finalStored, _ := kubeClient.GetStored(seededTarget.GroupVersionKind(), nn)
		res := EvaluateAdoption(AdoptionEvalInput{
			Object:            seededTarget,
			ControllerType:    ctrlType,
			DefaultProject:    opts.Project,
			CAIName:           opts.CAIName,
			Reads:             callRecorder.Reads(),
			BlockedWrites:     callRecorder.BlockedWrites(),
			StructuredDiffs:   listener.Diffs(),
			ReportedErrors:    listener.Errors(),
			ReconcileErr:      reconcileErr,
			FinalStoredObject: finalStored,
			Events:            eventRecorder.Events(),
		})
		report.Resources = append(report.Resources, res)
	}

	report.ComputeSummary()
	return report, nil
}

type adoptionRuntimeDeps struct {
	mgr          *inMemoryManager
	kubeClient   *inMemoryKubeClient
	tfProvider   *tfschema.Provider
	smLoader     *servicemappingloader.ServiceMappingLoader
	dclConverter *dclconversion.Converter
	dclConfig    *mmdcl.Config
	crdSynth     *inMemoryCRDSynthesizer
	jitterGen    jitter.Generator
	defaulters   []k8s.Defaulter
}

func (d *adoptionRuntimeDeps) buildReconciler(u *unstructured.Unstructured, ctrlType k8s.ReconcilerType) (reconcile.Reconciler, error) {
	gvk := u.GroupVersionKind()

	if gvk.Group == "iam.cnrm.cloud.google.com" {
		switch gvk.Kind {
		case "IAMPolicy":
			return policy.NewReconciler(d.mgr, d.tfProvider, d.smLoader, d.dclConverter, d.dclConfig, nil, nil, d.defaulters, d.jitterGen)
		case "IAMPolicyMember":
			return policymember.NewReconciler(d.mgr, d.tfProvider, d.smLoader, d.dclConverter, d.dclConfig, nil, nil, d.defaulters, d.jitterGen)
		case "IAMPartialPolicy":
			return partialpolicy.NewReconciler(d.mgr, d.tfProvider, d.smLoader, d.dclConverter, d.dclConfig, nil, nil, d.defaulters, d.jitterGen, nil)
		case "IAMAuditConfig":
			return auditconfig.NewReconciler(d.mgr, d.tfProvider, d.smLoader, d.dclConverter, d.dclConfig, nil, nil, d.defaulters, d.jitterGen)
		}
	}

	switch ctrlType {
	case k8s.ReconcilerTypeDirect:
		model, err := registry.GetModel(gvk.GroupKind())
		if err != nil {
			return nil, fmt.Errorf("looking up direct controller model for %s: %w", gvk.String(), err)
		}
		deps := directbase.Deps{
			Defaulters:         d.defaulters,
			JitterGenerator:    d.jitterGen,
			SkipNameValidation: true,
		}
		return directbase.NewReconciler(d.mgr, nil, nil, gvk, model, deps)

	case k8s.ReconcilerTypeTerraform:
		crd, err := d.crdSynth.SynthesizeTFCRD(u)
		if err != nil {
			return nil, fmt.Errorf("synthesizing TF CRD for %s: %w", gvk.String(), err)
		}
		return tfcontroller.NewReconciler(d.mgr, crd, d.tfProvider, d.smLoader, nil, nil, d.defaulters, d.jitterGen)

	case k8s.ReconcilerTypeDCL:
		crd, err := d.crdSynth.SynthesizeDCLCRD(gvk)
		if err != nil {
			return nil, fmt.Errorf("synthesizing DCL CRD for %s: %w", gvk.String(), err)
		}
		return dclcontroller.NewReconciler(d.mgr, crd, d.dclConverter, d.dclConfig, d.smLoader, nil, nil, d.defaulters, d.jitterGen)

	default:
		return nil, fmt.Errorf("unsupported controller type %q for %s", ctrlType, gvk.String())
	}
}

func hasNonNilNestedField(obj map[string]any, fields ...string) bool {
	val, found, err := unstructured.NestedFieldNoCopy(obj, fields...)
	return err == nil && found && val != nil
}

// determineAdoptionControllerType matches ParentReconciler.determineControllerType rules so
// local-manifest adoption previews execute the exact same controller a live KCC cluster selects.
func determineAdoptionControllerType(ctx context.Context, kubeClient *inMemoryKubeClient, u *unstructured.Unstructured) (k8s.ReconcilerType, error) {
	gvk := u.GroupVersionKind()
	if gvk.Group == "iam.cnrm.cloud.google.com" {
		switch gvk.Kind {
		case "IAMPolicy":
			return k8s.ReconcilerTypeIAMPolicy, nil
		case "IAMPolicyMember":
			return k8s.ReconcilerTypeIAMPolicyMember, nil
		case "IAMPartialPolicy":
			return k8s.ReconcilerTypeIAMPartialPolicy, nil
		case "IAMAuditConfig":
			return k8s.ReconcilerTypeIAMAuditConfig, nil
		}
	}

	var candidate k8s.ReconcilerType
	annotations := u.GetAnnotations()
	if annotations[k8s.AlphaReconcilerAnnotation] == "direct" || annotations[k8s.ReconcilerAnnotation] == "direct" {
		candidate = k8s.ReconcilerTypeDirect
	}

	// Parity with ParentReconciler special-case direct overrides.
	if candidate == "" {
		switch gvk.Kind {
		case "BigQueryTable":
			if _, ok := annotations[kccpredicate.AnnotationUnmanaged]; ok || hasNonNilNestedField(u.Object, "spec", "labels") {
				candidate = k8s.ReconcilerTypeDirect
			}
		case "ComputeForwardingRule":
			if hasNonNilNestedField(u.Object, "spec", "target", "googleAPIsBundle") {
				candidate = k8s.ReconcilerTypeDirect
			}
		case "ComputeTargetTCPProxy":
			if loc, found, err := unstructured.NestedString(u.Object, "spec", "location"); err == nil && found && loc != "" && loc != "global" {
				candidate = k8s.ReconcilerTypeDirect
			}
		case "SecretManagerSecret":
			if hasNonNilNestedField(u.Object, "spec", "labels") {
				candidate = k8s.ReconcilerTypeDirect
			}
		case "SpannerInstance":
			for _, f := range []string{"defaultBackupScheduleType", "labels", "edition", "autoscalingConfig"} {
				if hasNonNilNestedField(u.Object, "spec", f) {
					candidate = k8s.ReconcilerTypeDirect
					break
				}
			}
		}
	}

	// Check ConfigConnectorContext.Spec.Experiments.ControllerOverrides if present.
	if candidate == "" {
		_, ccc, err := kccstate.FetchLiveKCCState(ctx, kubeClient, types.NamespacedName{
			Namespace: u.GetNamespace(),
			Name:      u.GetName(),
		})
		if err != nil {
			return "", fmt.Errorf("fetching ConfigConnectorContext state: %w", err)
		}
		if ccc.Spec.Experiments != nil {
			if override, ok := ccc.Spec.Experiments.ControllerOverrides[gvk.GroupKind().String()]; ok {
				candidate = override
			}
		}
	}

	// Validate candidate against resourceconfig.IsControllerSupported and fall back to
	// DefaultController when unsupported, matching ParentReconciler.Reconcile.
	cfg, cfgErr := resourceconfig.LoadConfig().GetControllersForGVK(gvk)
	if candidate != "" {
		if resourceconfig.IsControllerSupported(gvk, candidate) {
			return candidate, nil
		}
		if cfgErr == nil && cfg != nil && cfg.DefaultController != "" {
			return cfg.DefaultController, nil
		}
		if candidate == k8s.ReconcilerTypeDirect && registry.IsDirectByGK(gvk.GroupKind()) {
			return candidate, nil
		}
	}

	if cfgErr == nil && cfg != nil && cfg.DefaultController != "" {
		return cfg.DefaultController, nil
	}
	if registry.IsDirectByGK(gvk.GroupKind()) {
		return k8s.ReconcilerTypeDirect, nil
	}
	return "", fmt.Errorf("no Config Connector controller configuration found for %s", gvk.String())
}

// applyClusterlessContainerDefaults mirrors pkg/webhook/container_annotation_handler.go
// in clusterless mode, copying Namespace container annotations (such as --project) onto
// target manifests that do not explicitly set a container annotation or hierarchical ref.
func applyClusterlessContainerDefaults(
	u *unstructured.Unstructured,
	ns *corev1.Namespace,
	scheme *runtime.Scheme,
	smLoader *servicemappingloader.ServiceMappingLoader,
	dclSchemaLoader dclschemaloader.DCLSchemaLoader,
	serviceMetaLoader dclmetadata.ServiceMetadataLoader,
) error {
	if u == nil || ns == nil {
		return nil
	}
	gvk := u.GroupVersionKind()
	if gvk.Group == "iam.cnrm.cloud.google.com" {
		switch gvk.Kind {
		case "IAMPolicy", "IAMPolicyMember", "IAMPartialPolicy", "IAMAuditConfig":
			return nil
		}
	}

	// Preserve existing managedFields across k8s.NewResource round-trips.
	origManagedFields := u.GetManagedFields()

	if dclmetadata.IsDCLBasedResourceKind(gvk, serviceMetaLoader) {
		r, found := serviceMetaLoader.GetResourceWithGVK(gvk)
		if !found {
			return fmt.Errorf("resource metadata not found for DCL resource %s", gvk.String())
		}
		containers, err := dclcontainer.GetContainersForGVK(gvk, serviceMetaLoader, dclSchemaLoader)
		if err != nil {
			return fmt.Errorf("getting containers for DCL resource %s: %w", gvk.String(), err)
		}
		if !r.SupportsHierarchicalReferences {
			return k8s.SetDefaultContainerAnnotation(u, ns, containers)
		}
		hierarchicalRefs, err := dcl.GetHierarchicalReferencesForGVK(gvk, serviceMetaLoader, dclSchemaLoader)
		if err != nil {
			return fmt.Errorf("getting hierarchical references for DCL resource %s: %w", gvk.String(), err)
		}
		res, err := k8s.NewResource(u)
		if err != nil {
			return err
		}
		if err := k8s.SetDefaultHierarchicalReference(res, ns, hierarchicalRefs, containers); err != nil {
			return err
		}
		updated, err := res.MarshalAsUnstructured()
		if err != nil {
			return err
		}
		u.Object = updated.Object
		u.SetManagedFields(origManagedFields)
		return nil
	}

	if rc, err := smLoader.GetResourceConfig(u); err == nil && rc != nil {
		if !krmtotf.SupportsHierarchicalReferences(rc) {
			if err := k8s.SetDefaultContainerAnnotation(u, ns, rc.Containers); err != nil {
				return err
			}
			return nil
		}
		res, err := k8s.NewResource(u)
		if err != nil {
			return err
		}
		if err := k8s.SetDefaultHierarchicalReference(res, ns, rc.HierarchicalReferences, rc.Containers); err != nil {
			return err
		}
		updated, err := res.MarshalAsUnstructured()
		if err != nil {
			return err
		}
		u.Object = updated.Object
		u.SetManagedFields(origManagedFields)
		// Also copy compatible namespace container annotation if still absent so Direct controllers
		// sharing a GVK with TF (e.g. BigQueryDataset with reconciler: direct) can resolve project.
		copyNamespaceContainerAnnotationFallback(u, ns, supportedContainersForRC(rc))
		return nil
	}

	// Direct-only resources without TF/DCL service mappings inherit container annotations from Namespace
	// only when the resource schema declares support for that container type.
	if allowed, known := inferDirectContainerTypes(scheme, gvk); known {
		copyNamespaceContainerAnnotationFallback(u, ns, allowed)
	}
	return nil
}

func orderedContainerTypes(seen map[corekccv1alpha1.ContainerType]bool) []corekccv1alpha1.ContainerType {
	var out []corekccv1alpha1.ContainerType
	for _, ct := range []corekccv1alpha1.ContainerType{
		corekccv1alpha1.ContainerTypeProject,
		corekccv1alpha1.ContainerTypeFolder,
		corekccv1alpha1.ContainerTypeOrganization,
	} {
		if seen[ct] {
			out = append(out, ct)
		}
	}
	return out
}

func supportedContainersForRC(rc *corekccv1alpha1.ResourceConfig) []corekccv1alpha1.ContainerType {
	seen := make(map[corekccv1alpha1.ContainerType]bool)
	for _, c := range rc.Containers {
		seen[c.Type] = true
	}
	for _, ct := range k8s.ContainerTypesFor(rc.HierarchicalReferences) {
		seen[ct] = true
	}
	return orderedContainerTypes(seen)
}

func inferDirectContainerTypes(scheme *runtime.Scheme, gvk schema.GroupVersionKind) ([]corekccv1alpha1.ContainerType, bool) {
	if scheme == nil {
		return nil, false
	}
	obj, err := scheme.New(gvk)
	if err != nil {
		return nil, false
	}
	t := reflect.TypeOf(obj)
	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return nil, true
	}
	specField, ok := t.FieldByName("Spec")
	if !ok {
		return nil, true
	}
	seen := make(map[corekccv1alpha1.ContainerType]bool)
	collectContainerTypesFromStruct(specField.Type, seen)
	return orderedContainerTypes(seen), true
}

func collectContainerTypesFromStruct(t reflect.Type, seen map[corekccv1alpha1.ContainerType]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		parts := strings.Split(f.Tag.Get("json"), ",")
		name := parts[0]
		if f.Anonymous || slices.Contains(parts[1:], "inline") {
			collectContainerTypesFromStruct(f.Type, seen)
			continue
		}
		switch name {
		case "projectRef":
			seen[corekccv1alpha1.ContainerTypeProject] = true
		case "folderRef":
			seen[corekccv1alpha1.ContainerTypeFolder] = true
		case "organizationRef":
			seen[corekccv1alpha1.ContainerTypeOrganization] = true
		case "parent":
			collectContainerTypesFromStruct(f.Type, seen)
		}
	}
}

func copyNamespaceContainerAnnotationFallback(u *unstructured.Unstructured, ns *corev1.Namespace, allowed []corekccv1alpha1.ContainerType) {
	if u == nil || ns == nil || len(ns.Annotations) == 0 || len(allowed) == 0 {
		return
	}
	// Do not override explicit hierarchical refs in spec (either top-level or under spec.parent).
	for _, path := range [][]string{
		{"spec", "projectRef"},
		{"spec", "folderRef"},
		{"spec", "organizationRef"},
		{"spec", "parent", "projectRef"},
		{"spec", "parent", "folderRef"},
		{"spec", "parent", "organizationRef"},
	} {
		if hasNonNilNestedField(u.Object, path...) {
			return
		}
	}
	// Do not override an explicit container annotation already on the resource.
	ann := u.GetAnnotations()
	for _, key := range []string{k8s.ProjectIDAnnotation, k8s.FolderIDAnnotation, k8s.OrgIDAnnotation} {
		if ann != nil && ann[key] != "" {
			return
		}
	}
	for _, ct := range allowed {
		key := k8s.GetAnnotationForContainerType(ct)
		if key == "" {
			continue
		}
		if val := ns.Annotations[key]; val != "" {
			if ann == nil {
				ann = make(map[string]string)
			}
			ann[key] = val
			u.SetAnnotations(ann)
			return
		}
	}
}
