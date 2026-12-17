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

// mockgcp-server runs a persistent in-memory MockGCP instance behind a local
// HTTP proxy + gRPC listener so sequential old/new kcc-runner processes share
// the same simulated GCP state during backward-compatibility upgrade tests.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	cloudresourcemanagerv1 "google.golang.org/api/cloudresourcemanager/v1"
	"google.golang.org/api/option"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const targetURLHeader = "X-Compat-Target-URL"

func main() {
	var kubeconfigFlag *string
	if flag.CommandLine.Lookup("kubeconfig") == nil {
		kubeconfigFlag = flag.String("kubeconfig", "", "optional kubeconfig path for MockGCP services that read Kubernetes objects")
	}
	envOutPath := flag.String("env-out", "", "path to write MockGCP connection env vars (required)")
	readyFile := flag.String("ready-file", "", "optional path written once MockGCP server is ready")
	flag.Parse()

	var kubeconfigPath string
	if kubeconfigFlag != nil {
		kubeconfigPath = *kubeconfigFlag
	} else if f := flag.CommandLine.Lookup("kubeconfig"); f != nil {
		kubeconfigPath = f.Value.String()
	}

	if *envOutPath == "" {
		log.Fatal("--env-out is required")
	}

	stdlog := log.New(os.Stderr, "mockgcp-server: ", log.LstdFlags)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var k8sClient client.Client
	if kubeconfigPath != "" {
		restCfg, err := clientcmd.BuildConfigFromFlags("", kubeconfigPath)
		if err != nil {
			stdlog.Fatalf("loading kubeconfig %s: %v", kubeconfigPath, err)
		}
		k8sClient, err = client.New(restCfg, client.Options{})
		if err != nil {
			stdlog.Fatalf("building k8s client: %v", err)
		}
	}

	mockCloud, err := mockgcp.NewMockRoundTripper(ctx, k8sClient, storage.NewInMemoryStorage())
	if err != nil {
		stdlog.Fatalf("building mockgcp: %v", err)
	}

	go func() {
		if err := mockCloud.Run(ctx); err != nil {
			stdlog.Printf("mockgcp grpc server exited: %v", err)
		}
	}()

	mockProject, err := bootstrapProjects(ctx, mockCloud)
	if err != nil {
		stdlog.Fatalf("bootstrapping mock projects: %v", err)
	}

	grpcConn := mockCloud.NewGRPCConnection(ctx)
	grpcAddr := ""
	if grpcConn != nil {
		grpcAddr = grpcConn.Target()
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetRaw := r.Header.Get(targetURLHeader)
		if targetRaw == "" {
			http.Error(w, "missing "+targetURLHeader+" header", http.StatusBadRequest)
			return
		}
		targetURL, err := url.Parse(targetRaw)
		if err != nil {
			http.Error(w, fmt.Sprintf("invalid %s header: %v", targetURLHeader, err), http.StatusBadRequest)
			return
		}

		outReq := r.Clone(r.Context())
		outReq.URL = targetURL
		outReq.Host = targetURL.Host
		outReq.RequestURI = ""
		outReq.Header = r.Header.Clone()
		outReq.Header.Del(targetURLHeader)

		resp, err := mockCloud.RoundTrip(outReq)
		if err != nil {
			http.Error(w, fmt.Sprintf("mockgcp roundtrip error: %v", err), http.StatusBadGateway)
			return
		}
		defer resp.Body.Close()

		for k, vals := range resp.Header {
			for _, v := range vals {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(resp.StatusCode)
		if _, err := io.Copy(w, resp.Body); err != nil {
			stdlog.Printf("copying response body for %s %s: %v", r.Method, targetRaw, err)
		}
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		stdlog.Fatalf("listening for mockgcp http proxy: %v", err)
	}
	srv := &http.Server{Handler: handler}
	go func() {
		if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
			stdlog.Fatalf("serving mockgcp http proxy: %v", err)
		}
	}()

	httpURL := "http://" + listener.Addr().String()
	var b strings.Builder
	fmt.Fprintf(&b, "COMPAT_MOCK_HTTP_URL=%q\n", httpURL)
	fmt.Fprintf(&b, "COMPAT_MOCK_GRPC_ADDR=%q\n", grpcAddr)
	fmt.Fprintf(&b, "COMPAT_MOCK_PROJECT_ID=%q\n", mockProject.ProjectId)
	fmt.Fprintf(&b, "COMPAT_MOCK_PROJECT_NUMBER=%d\n", mockProject.ProjectNumber)
	if err := os.WriteFile(*envOutPath, []byte(b.String()), 0o600); err != nil {
		stdlog.Fatalf("writing env file: %v", err)
	}

	stdlog.Printf("mockgcp ready; http=%s grpc=%s project=%s (%d)", httpURL, grpcAddr, mockProject.ProjectId, mockProject.ProjectNumber)
	if *readyFile != "" {
		if err := os.WriteFile(*readyFile, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
			stdlog.Fatalf("writing ready file: %v", err)
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	s := <-sig
	stdlog.Printf("received %v; shutting down mockgcp-server", s)
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
	cancel()
}

func bootstrapProjects(ctx context.Context, rt http.RoundTripper) (*cloudresourcemanagerv1.Project, error) {
	httpClient := &http.Client{Transport: rt}
	crm, err := cloudresourcemanagerv1.NewService(ctx, option.WithHTTPClient(httpClient))
	if err != nil {
		return nil, fmt.Errorf("creating mock cloudresourcemanager client: %w", err)
	}
	createProject := func(projectID string) (*cloudresourcemanagerv1.Project, error) {
		op, err := crm.Projects.Create(&cloudresourcemanagerv1.Project{ProjectId: projectID}).Context(ctx).Do()
		if err != nil {
			return nil, fmt.Errorf("creating mock project %q: %w", projectID, err)
		}
		for i := 0; i < 100 && !op.Done; i++ {
			time.Sleep(100 * time.Millisecond)
			op, err = crm.Operations.Get(op.Name).Context(ctx).Do()
			if err != nil {
				return nil, fmt.Errorf("polling operation %q: %w", op.Name, err)
			}
		}
		if !op.Done {
			return nil, fmt.Errorf("timed out creating mock project %q", projectID)
		}
		return crm.Projects.Get(projectID).Context(ctx).Do()
	}

	for _, extra := range []string{"shared-reservations-project", "kcc-identity-platform", "kcc-recaptcha-enterprise"} {
		if _, err := createProject(extra); err != nil {
			return nil, err
		}
	}
	return createProject("mock-project")
}
