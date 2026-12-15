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

// envtest-server starts a standalone long-lived envtest Kubernetes control plane
// (etcd + kube-apiserver) with CRDs and KCC webhook registrations/TLS certs,
// writes an admin kubeconfig and webhook environment metadata, and blocks until
// SIGINT/SIGTERM.
//
// Separating envtest from the KCC controller manager allows upgrade and
// backward-compatibility tests to stop an old controller binary, apply new CRDs
// to the same live apiserver, and start a new controller binary against the
// existing KRM objects in etcd.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/operator/pkg/test/util/paths"
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"
	testenvironment "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/environment"
	testwebhook "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/test/webhook"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/util/repo"
	cnrmwebhook "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/webhook"

	// Ensure built-in direct types/controllers are registered for webhooks.
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"

	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

func main() {
	crdDirsFlag := flag.String("crd-dirs", "", "comma-separated directories of CRDs to install initially (defaults to repo CRDs + operator CRDs)")
	kubeconfigPath := flag.String("kubeconfig-out", "", "path to write the admin kubeconfig to (required)")
	envOutPath := flag.String("env-out", "", "optional path to write shell env vars (COMPAT_WEBHOOK_HOST, COMPAT_WEBHOOK_PORT, COMPAT_WEBHOOK_CERT_DIR)")
	readyFile := flag.String("ready-file", "", "optional path written once envtest apiserver is ready")
	enableWebhooks := flag.Bool("webhooks", true, "register KCC admission webhook configurations and generate TLS certs")
	flag.Parse()

	if *kubeconfigPath == "" {
		log.Fatal("--kubeconfig-out is required")
	}

	stdlog := log.New(os.Stderr, "envtest-server: ", log.LstdFlags)

	var crdDirs []string
	if strings.TrimSpace(*crdDirsFlag) != "" {
		for _, d := range strings.Split(*crdDirsFlag, ",") {
			d = strings.TrimSpace(d)
			if d != "" {
				crdDirs = append(crdDirs, d)
			}
		}
	} else {
		crdDirs = []string{repo.GetCRDsPath(), paths.GetOperatorCRDsPath()}
	}

	env := &envtest.Environment{
		ControlPlaneStartTimeout: 2 * time.Minute,
		ControlPlaneStopTimeout:  time.Minute,
		CRDDirectoryPaths:        crdDirs,
		ErrorIfCRDPathMissing:    true,
	}

	var whCfgs []cnrmwebhook.Config
	if *enableWebhooks {
		var err error
		// Excludes deny-immutable-field-updates, which can't distinguish the
		// controller from users under envtest (same as the e2e harness and kcc-local).
		whCfgs, err = testwebhook.GetTestCommonWebhookConfigs()
		if err != nil {
			stdlog.Fatalf("getting webhook configs: %v", err)
		}
		testenvironment.ConfigureWebhookInstallOptions(env, whCfgs)
	}

	stdlog.Printf("starting envtest control plane with CRD dirs: %v", crdDirs)
	if _, err := env.Start(); err != nil {
		stdlog.Fatalf("starting envtest: %v", err)
	}
	defer func() {
		stdlog.Printf("stopping envtest control plane...")
		if err := env.Stop(); err != nil {
			stdlog.Printf("stopping envtest: %v", err)
		}
	}()

	user, err := env.ControlPlane.AddUser(envtest.User{Name: "compat-test-admin", Groups: []string{"system:masters"}}, nil)
	if err != nil {
		stdlog.Fatalf("adding admin user: %v", err)
	}
	kubeconfig, err := user.KubeConfig()
	if err != nil {
		stdlog.Fatalf("building kubeconfig: %v", err)
	}
	if err := os.WriteFile(*kubeconfigPath, kubeconfig, 0o600); err != nil {
		stdlog.Fatalf("writing kubeconfig: %v", err)
	}

	if *envOutPath != "" {
		var b strings.Builder
		fmt.Fprintf(&b, "COMPAT_KUBECONFIG=%q\n", *kubeconfigPath)
		fmt.Fprintf(&b, "COMPAT_WEBHOOKS_ENABLED=%t\n", *enableWebhooks)
		if *enableWebhooks {
			fmt.Fprintf(&b, "COMPAT_WEBHOOK_HOST=%q\n", env.WebhookInstallOptions.LocalServingHost)
			fmt.Fprintf(&b, "COMPAT_WEBHOOK_PORT=%d\n", env.WebhookInstallOptions.LocalServingPort)
			fmt.Fprintf(&b, "COMPAT_WEBHOOK_CERT_DIR=%q\n", env.WebhookInstallOptions.LocalServingCertDir)
		}
		if err := os.WriteFile(*envOutPath, []byte(b.String()), 0o600); err != nil {
			stdlog.Fatalf("writing env file: %v", err)
		}
	}

	stdlog.Printf("envtest ready; kubeconfig=%s webhook=%s:%d (%d configs)",
		*kubeconfigPath, env.WebhookInstallOptions.LocalServingHost, env.WebhookInstallOptions.LocalServingPort, len(whCfgs))
	if *readyFile != "" {
		if err := os.WriteFile(*readyFile, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
			stdlog.Fatalf("writing ready file: %v", err)
		}
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	s := <-sig
	stdlog.Printf("received %v; shutting down envtest", s)
}
