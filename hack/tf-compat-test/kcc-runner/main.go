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

// kcc-runner connects a KCC controller manager (plus admission webhooks and
// deletion defender) to an existing kubeconfig (such as envtest-server),
// records every outgoing GCP HTTP and gRPC request to a JSONL log file, and
// optionally records structured controller reconciliation lifecycle events
// (OnReconcileStart / OnReconcileEnd / OnDiff) to a JSONL log file.
//
// Used by hack/tf-compat-test/run.sh to run the base-branch controller and the
// PR-branch controller sequentially against the same Kubernetes apiserver and
// verify zero mutating GCP API calls after CRD + controller upgrade.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/kccmanager"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/registration"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/logging"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/stateintospec"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/structuredreporting"
	testwebhook "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/webhook"
	cnrmwebhook "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/webhook"

	transport_tpg "github.com/hashicorp/terraform-provider-google-beta/google-beta/transport"
	"golang.org/x/oauth2/google"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/clientcmd"
	crlog "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/manager"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"
	"sigs.k8s.io/controller-runtime/pkg/webhook"

	// Ensure built-in direct types/controllers are registered (same as cmd/manager).
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"
)

const targetURLHeader = "X-Compat-Target-URL"

type jsonlWriter struct {
	mu   sync.Mutex
	file *os.File
}

func newJSONLWriter(path string) (*jsonlWriter, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &jsonlWriter{file: f}, nil
}

func (w *jsonlWriter) Write(v any) {
	if w == nil || w.file == nil {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = w.file.Write(append(data, '\n'))
	_ = w.file.Sync()
}

func (w *jsonlWriter) Close() {
	if w != nil && w.file != nil {
		_ = w.file.Close()
	}
}

type trafficRecord struct {
	Timestamp string `json:"timestamp"`
	Protocol  string `json:"protocol"` // "HTTP" or "GRPC"
	Method    string `json:"method"`
	URL       string `json:"url"`
	Status    string `json:"status"`
}

type reconcileRecord struct {
	Timestamp       string   `json:"timestamp"`
	Event           string   `json:"event"` // "reconcile_start", "reconcile_end", "diff", "error"
	Kind            string   `json:"kind,omitempty"`
	Namespace       string   `json:"namespace,omitempty"`
	Name            string   `json:"name,omitempty"`
	ResourceVersion string   `json:"resourceVersion,omitempty"`
	Reconciler      string   `json:"reconciler,omitempty"`
	Requeue         bool     `json:"requeue,omitempty"`
	DiffFields      []string `json:"diffFields,omitempty"`
	Error           string   `json:"error,omitempty"`
}

type reconcileListener struct {
	writer *jsonlWriter
}

func (l *reconcileListener) OnError(_ context.Context, err error, _ ...any) {
	if l == nil || l.writer == nil || err == nil {
		return
	}
	l.writer.Write(reconcileRecord{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Event:     "error",
		Error:     err.Error(),
	})
}

func (l *reconcileListener) OnDiff(_ context.Context, diff *structuredreporting.Diff) {
	if l == nil || l.writer == nil || diff == nil {
		return
	}
	rec := reconcileRecord{
		Timestamp:  time.Now().UTC().Format(time.RFC3339Nano),
		Event:      "diff",
		Reconciler: string(diff.Controller),
	}
	if diff.Object != nil {
		rec.Kind = diff.Object.GetKind()
		rec.Namespace = diff.Object.GetNamespace()
		rec.Name = diff.Object.GetName()
		rec.ResourceVersion = diff.Object.GetResourceVersion()
	}
	for _, f := range diff.Fields {
		rec.DiffFields = append(rec.DiffFields, f.ID)
	}
	l.writer.Write(rec)
}

func (l *reconcileListener) OnReconcileStart(_ context.Context, u *unstructured.Unstructured, t k8s.ReconcilerType) {
	if l == nil || l.writer == nil {
		return
	}
	rec := reconcileRecord{
		Timestamp:  time.Now().UTC().Format(time.RFC3339Nano),
		Event:      "reconcile_start",
		Reconciler: string(t),
	}
	if u != nil {
		rec.Kind = u.GetKind()
		rec.Namespace = u.GetNamespace()
		rec.Name = u.GetName()
		rec.ResourceVersion = u.GetResourceVersion()
	}
	l.writer.Write(rec)
}

func (l *reconcileListener) OnReconcileEnd(_ context.Context, u *unstructured.Unstructured, result reconcile.Result, err error, t k8s.ReconcilerType) {
	if l == nil || l.writer == nil {
		return
	}
	rec := reconcileRecord{
		Timestamp:  time.Now().UTC().Format(time.RFC3339Nano),
		Event:      "reconcile_end",
		Reconciler: string(t),
		Requeue:    !result.IsZero(),
	}
	if u != nil {
		rec.Kind = u.GetKind()
		rec.Namespace = u.GetNamespace()
		rec.Name = u.GetName()
		rec.ResourceVersion = u.GetResourceVersion()
	}
	if err != nil {
		rec.Error = err.Error()
	}
	l.writer.Write(rec)
}

type recordingTransport struct {
	inner  http.RoundTripper
	logger *jsonlWriter
}

func (t *recordingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	inner := t.inner
	if inner == nil {
		inner = http.DefaultTransport
	}
	resp, err := inner.RoundTrip(req)
	status := ""
	if err != nil {
		status = fmt.Sprintf("error: %v", err)
	} else if resp != nil {
		status = fmt.Sprintf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	t.logger.Write(trafficRecord{
		Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Protocol:  "HTTP",
		Method:    req.Method,
		URL:       req.URL.String(),
		Status:    status,
	})
	return resp, err
}

// mockProxyTransport forwards any outgoing GCP HTTP request to mockgcp-server
// over plain HTTP, passing the full target URL in X-Compat-Target-URL.
type mockProxyTransport struct {
	proxyBaseURL string
	client       *http.Client
}

func (t *mockProxyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	proxyReq, err := http.NewRequestWithContext(req.Context(), req.Method, t.proxyBaseURL, req.Body)
	if err != nil {
		return nil, err
	}
	proxyReq.Header = req.Header.Clone()
	proxyReq.Header.Set(targetURLHeader, req.URL.String())
	proxyReq.ContentLength = req.ContentLength
	return t.client.Do(proxyReq)
}

func main() {
	var kubeconfigFlag *string
	if flag.CommandLine.Lookup("kubeconfig") == nil {
		kubeconfigFlag = flag.String("kubeconfig", "", "path to existing kubeconfig (required)")
	}
	readyFile := flag.String("ready-file", "", "optional path written once webhooks and manager are up")
	httpLogOut := flag.String("http-log-out", "", "optional path to record all outgoing GCP HTTP/gRPC requests as JSONL")
	reconcileLogOut := flag.String("reconcile-log-out", "", "optional path to record structured controller reconciliation events as JSONL")
	enableWebhooks := flag.Bool("webhooks", true, "serve KCC admission webhooks")
	webhookHost := flag.String("webhook-host", "", "webhook server listen host (from envtest-server)")
	webhookPort := flag.Int("webhook-port", 0, "webhook server listen port (from envtest-server)")
	webhookCertDir := flag.String("webhook-cert-dir", "", "webhook TLS cert directory (from envtest-server)")
	mockHTTPURL := flag.String("mock-http-url", "", "optional mockgcp-server HTTP proxy URL (enables mock mode)")
	mockGRPCAddr := flag.String("mock-grpc-addr", "", "optional mockgcp-server gRPC address (for mock mode)")
	flag.Parse()

	var kubeconfigPath string
	if kubeconfigFlag != nil {
		kubeconfigPath = *kubeconfigFlag
	} else if f := flag.CommandLine.Lookup("kubeconfig"); f != nil {
		kubeconfigPath = f.Value.String()
	}
	if kubeconfigPath == "" {
		log.Fatal("--kubeconfig is required")
	}

	// Same as cmd/manager: Terraform may log sensitive data to the std logger.
	stdlog := log.New(os.Stderr, "kcc-runner: ", log.LstdFlags)
	log.SetOutput(io.Discard)
	logging.SetupLogger()
	logger := crlog.Log.WithName("kcc-runner")

	tlog, err := newJSONLWriter(*httpLogOut)
	if err != nil {
		stdlog.Fatalf("opening http log %s: %v", *httpLogOut, err)
	}
	defer tlog.Close()

	rlog, err := newJSONLWriter(*reconcileLogOut)
	if err != nil {
		stdlog.Fatalf("opening reconcile log %s: %v", *reconcileLogOut, err)
	}
	defer rlog.Close()

	restCfg, err := clientcmd.BuildConfigFromFlags("", kubeconfigPath)
	if err != nil {
		stdlog.Fatalf("loading kubeconfig %s: %v", kubeconfigPath, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if rlog != nil {
		ctx = structuredreporting.ContextWithListener(ctx, &reconcileListener{writer: rlog})
	}

	var mockGRPCConn *grpc.ClientConn
	if *mockGRPCAddr != "" {
		mockGRPCConn, err = grpc.DialContext(ctx, *mockGRPCAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			stdlog.Fatalf("dialing mock grpc %s: %v", *mockGRPCAddr, err)
		}
		defer mockGRPCConn.Close()
	}

	grpcInterceptor := func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		if mockGRPCConn != nil {
			cc = mockGRPCConn
		}
		err := invoker(ctx, method, req, reply, cc, opts...)
		status := "OK"
		if err != nil {
			status = fmt.Sprintf("error: %v", err)
		}
		tlog.Write(trafficRecord{
			Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			Protocol:  "GRPC",
			Method:    "GRPC",
			URL:       method,
			Status:    status,
		})
		return err
	}

	var proxyRT http.RoundTripper
	if *mockHTTPURL != "" {
		proxyRT = &mockProxyTransport{
			proxyBaseURL: *mockHTTPURL,
			client:       &http.Client{},
		}
	}

	// Hook TF provider HTTP and gRPC clients.
	transport_tpg.GRPCUnaryClientInterceptor = grpcInterceptor
	wrapTFClient := func(_ context.Context, inner *http.Client) *http.Client {
		base := inner.Transport
		if proxyRT != nil {
			base = proxyRT
		}
		if base == nil {
			base = http.DefaultTransport
		}
		return &http.Client{
			Transport: &recordingTransport{
				inner:  base,
				logger: tlog,
			},
			Timeout: inner.Timeout,
		}
	}
	transport_tpg.DefaultHTTPClientTransformer = wrapTFClient
	transport_tpg.OAuth2HTTPClientTransformer = wrapTFClient

	krmtotf.SetUserAgentForTerraformProvider()
	cfg := kccmanager.Config{
		ManagerOptions: manager.Options{
			Metrics: metricsserver.Options{BindAddress: "0"},
		},
		StateIntoSpecDefaultValue:  stateintospec.StateIntoSpecDefaultValueV1Beta1,
		GRPCUnaryClientInterceptor: grpcInterceptor,
	}

	if *mockHTTPURL != "" {
		cfg.GCPAccessToken = "dummytoken"
		cfg.HTTPClient = &http.Client{
			Transport: &recordingTransport{
				inner:  proxyRT,
				logger: tlog,
			},
		}
	} else {
		defaultClient, err := google.DefaultClient(ctx, gcp.ClientScopes...)
		if err != nil {
			stdlog.Fatalf("creating default GCP HTTP client (ADC): %v", err)
		}
		cfg.HTTPClient = &http.Client{
			Transport: &recordingTransport{
				inner:  defaultClient.Transport,
				logger: tlog,
			},
		}
	}

	var whCfgs []cnrmwebhook.Config
	if *enableWebhooks {
		if *webhookHost == "" || *webhookPort == 0 || *webhookCertDir == "" {
			stdlog.Fatalf("--webhook-host, --webhook-port, and --webhook-cert-dir are required when --webhooks=true")
		}
		whCfgs, err = testwebhook.GetTestCommonWebhookConfigs()
		if err != nil {
			stdlog.Fatalf("getting webhook configs: %v", err)
		}
		cfg.ManagerOptions.WebhookServer = webhook.NewServer(webhook.Options{
			Port:    *webhookPort,
			Host:    *webhookHost,
			CertDir: *webhookCertDir,
		})
	}

	mgr, err := kccmanager.New(ctx, restCfg, cfg)
	if err != nil {
		stdlog.Fatalf("creating manager: %v", err)
	}
	for _, wh := range whCfgs {
		mgr.GetWebhookServer().Register(wh.Path, &webhook.Admission{Handler: wh.HandlerFunc(mgr)})
	}
	if err := registration.AddDeletionDefender(mgr, &controller.Deps{}); err != nil {
		stdlog.Fatalf("adding deletion defender: %v", err)
	}

	mgrDone := make(chan error, 1)
	go func() { mgrDone <- mgr.Start(ctx) }()

	if *enableWebhooks {
		started := mgr.GetWebhookServer().StartedChecker()
		deadline := time.Now().Add(90 * time.Second)
		for {
			req, _ := http.NewRequest(http.MethodGet, "/", nil)
			if err := started(req); err == nil {
				break
			} else if time.Now().After(deadline) {
				stdlog.Fatalf("webhook server did not start: %v", err)
			}
			time.Sleep(500 * time.Millisecond)
		}
		stdlog.Printf("webhooks serving on %s:%d (%d configs)", *webhookHost, *webhookPort, len(whCfgs))
	}

	logger.Info("kcc-runner is up", "kubeconfig", kubeconfigPath, "mock", *mockHTTPURL != "")
	stdlog.Printf("ready; kubeconfig=%s mock=%t http_log=%s reconcile_log=%s", kubeconfigPath, *mockHTTPURL != "", *httpLogOut, *reconcileLogOut)
	if *readyFile != "" {
		if err := os.WriteFile(*readyFile, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
			stdlog.Fatalf("writing ready file: %v", err)
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case s := <-sig:
		stdlog.Printf("received %v; shutting down manager", s)
		cancel()
		<-mgrDone
	case err := <-mgrDone:
		if err != nil {
			stdlog.Fatalf("manager exited: %v", err)
		}
	}
}
