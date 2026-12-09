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
	"errors"
	"flag"
	"fmt"
	"io"
	golog "log"
	"os"
	"sync"
	"time"

	corepreview "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cli/preview"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/resourceconfig"
	"github.com/go-logr/logr"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/klog/v2"
	"k8s.io/klog/v2/klogr"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

const (
	defaultScope   = "https://www.googleapis.com/auth/cloud-platform"
	defaultTimeout = 15
)

// IOStreams binds stdin, stdout, and stderr for preview command execution.
type IOStreams struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
}

var (
	// processLoggingMu serializes mutations to process-global klog, stdlib log,
	// and controller-runtime logger state.
	processLoggingMu sync.Mutex

	// stdoutGuardMu serializes reads and temporary redirection of os.Stdout.
	stdoutGuardMu sync.Mutex
)

type executeDeps struct {
	runLocalAdoption func(ctx context.Context, opts corepreview.LocalAdoptionOptions) (*corepreview.AdoptionReport, error)
	getGCPAuth       func(ctx context.Context, opts *Options) (oauth2.TokenSource, error)
	configureLogging func(opts *Options, errWriter io.Writer) func()
}

func defaultExecuteDeps() executeDeps {
	return executeDeps{
		runLocalAdoption: corepreview.RunLocalAdoption,
		getGCPAuth:       getGCPAuthorization,
		configureLogging: configureLocalLogging,
	}
}

func currentStdout() *os.File {
	stdoutGuardMu.Lock()
	defer stdoutGuardMu.Unlock()
	return os.Stdout
}

func Execute(ctx context.Context, opts *Options) error {
	return ExecuteWithIO(ctx, opts, IOStreams{
		In:  os.Stdin,
		Out: currentStdout(),
		Err: os.Stderr,
	})
}

// ExecuteWithIO runs preview using explicit I/O streams, routing cleanly between clusterless
// local-manifest adoption preview mode and live-cluster controller-migration preview mode.
func ExecuteWithIO(ctx context.Context, opts *Options, streams IOStreams) error {
	return executeWithDeps(ctx, opts, streams, defaultExecuteDeps())
}

func executeWithDeps(ctx context.Context, opts *Options, streams IOStreams, deps executeDeps) error {
	if opts == nil {
		opts = NewOptions()
	}
	if streams.In == nil {
		streams.In = os.Stdin
	}
	if streams.Out == nil {
		streams.Out = currentStdout()
	}
	if streams.Err == nil {
		streams.Err = os.Stderr
	}
	defaults := defaultExecuteDeps()
	if deps.runLocalAdoption == nil {
		deps.runLocalAdoption = defaults.runLocalAdoption
	}
	if deps.getGCPAuth == nil {
		deps.getGCPAuth = defaults.getGCPAuth
	}
	if deps.configureLogging == nil {
		deps.configureLogging = defaults.configureLogging
	}
	if err := opts.Validate(); err != nil {
		return err
	}

	if opts.IsLocalMode() {
		return executeLocal(ctx, opts, streams, deps)
	}
	return executeCluster(ctx, opts, streams, deps)
}

func configureLocalLogging(opts *Options, errWriter io.Writer) func() {
	if errWriter == nil {
		errWriter = os.Stderr
	}
	processLoggingMu.Lock()
	locked := true
	defer func() {
		if locked {
			processLoggingMu.Unlock()
		}
	}()

	// Configure klog cleanly without alsologtostderr (avoids stray /tmp log files)
	// and never allow diagnostics onto stdout.
	klogFlags := flag.NewFlagSet("klog", flag.ContinueOnError)
	klogFlags.SetOutput(errWriter)
	klog.InitFlags(klogFlags)
	if err := klogFlags.Set("logtostderr", "false"); err != nil {
		fmt.Fprintf(errWriter, "Failed to set -logtostderr flag: %v\n", err)
	}
	if err := klogFlags.Set("alsologtostderr", "false"); err != nil {
		fmt.Fprintf(errWriter, "Failed to set -alsologtostderr flag: %v\n", err)
	}
	if err := klogFlags.Set("v", fmt.Sprintf("%d", opts.Verbose)); err != nil {
		fmt.Fprintf(errWriter, "Failed to set -v flag: %v\n", err)
	}
	if opts.Verbose == 0 {
		klog.SetOutput(io.Discard)
		golog.SetOutput(io.Discard)
		log.SetLogger(logr.Discard())
	} else {
		klog.SetOutput(errWriter)
		golog.SetOutput(errWriter)
		log.SetLogger(klogr.New())
	}

	locked = false
	return func() {
		defer processLoggingMu.Unlock()
		klog.Flush()
		// Detach caller-provided buffers (e.g. bytes.Buffer in tests) before unlocking.
		if opts.Verbose > 0 && errWriter != os.Stderr {
			klog.SetOutput(io.Discard)
			golog.SetOutput(io.Discard)
		}
	}
}

func configureClusterLogging(opts *Options, errWriter io.Writer) func() {
	if errWriter == nil {
		errWriter = os.Stderr
	}
	processLoggingMu.Lock()
	locked := true
	defer func() {
		if locked {
			processLoggingMu.Unlock()
		}
	}()

	// Use a custom FlagSet for klog to avoid conflicts with global flag.CommandLine
	klogFlags := flag.NewFlagSet("klog", flag.ExitOnError)
	klog.InitFlags(klogFlags)
	if err := klogFlags.Set("v", fmt.Sprintf("%d", opts.Verbose)); err != nil {
		fmt.Fprintf(errWriter, "Failed to set -v flag: %v\n", err)
	}
	if err := klogFlags.Set("alsologtostderr", "true"); err != nil {
		fmt.Fprintf(errWriter, "Failed to set -alsologtostderr flag: %v\n", err)
	}
	log.SetLogger(klogr.New())

	locked = false
	return func() {
		defer processLoggingMu.Unlock()
		klog.Flush()
	}
}

func executeLocal(ctx context.Context, opts *Options, streams IOStreams, deps executeDeps) error {
	if cleanupLogging := deps.configureLogging(opts, streams.Err); cleanupLogging != nil {
		defer cleanupLogging()
	}

	authorization, err := deps.getGCPAuth(ctx, opts)
	if err != nil {
		return fmt.Errorf("error building GCP authorization: %w", err)
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Minute)
	defer cancel()

	// Guard os.Stdout while running controllers so stray fmt.Printf calls in vendored
	// providers (e.g. Terraform storage bucket create error logging) never corrupt
	// structured text/json/yaml output written to stdout.
	outWriter := streams.Out
	report, err := runWithGuardedStdout(outWriter, streams.Err, opts.Verbose, func() (*corepreview.AdoptionReport, error) {
		return deps.runLocalAdoption(runCtx, corepreview.LocalAdoptionOptions{
			Files:                    opts.Files,
			Dir:                      opts.Dir,
			UseStdin:                 opts.Stdin,
			Stdin:                    streams.In,
			Namespace:                opts.Namespace,
			Project:                  opts.Project,
			CAIName:                  opts.CAIName,
			UpstreamGCPAuthorization: authorization,
			UpstreamGCPQPS:           opts.GCPQPS,
			UpstreamGCPBurst:         opts.GCPBurst,
		})
	})
	if err != nil {
		return err
	}

	rendered, err := corepreview.FormatAdoptionReport(report, opts.Format)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(outWriter, rendered); err != nil {
		return fmt.Errorf("writing preview report: %w", err)
	}

	if report.HasErrors() {
		return fmt.Errorf("adoption preview completed with %d resource error(s)", report.Summary.Error)
	}
	return nil
}

func runWithGuardedStdout(outWriter, errWriter io.Writer, verbose int, fn func() (*corepreview.AdoptionReport, error)) (*corepreview.AdoptionReport, error) {
	stdoutGuardMu.Lock()
	if outWriter != os.Stdout {
		stdoutGuardMu.Unlock()
		return fn()
	}
	origStdout := os.Stdout
	var devNull *os.File
	if verbose > 0 {
		if errFile, ok := errWriter.(*os.File); ok {
			os.Stdout = errFile
		}
	}
	if os.Stdout == origStdout {
		f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err == nil {
			devNull = f
			os.Stdout = devNull
		}
	}
	defer func() {
		os.Stdout = origStdout
		if devNull != nil {
			_ = devNull.Close()
		}
		stdoutGuardMu.Unlock()
	}()
	return fn()
}

func executeCluster(ctx context.Context, opts *Options, streams IOStreams, deps executeDeps) error {
	cleanupLogging := configureClusterLogging(opts, streams.Err)
	defer cleanupLogging()

	klog.V(0).Info("Starting preview tool.")
	upstreamRESTConfig, err := getRESTConfig(ctx, opts)
	if err != nil {
		return fmt.Errorf("error building kubeconfig: %w", err)
	}
	recorder := corepreview.NewRecorder()
	if err := recorder.PreloadGKNN(ctx, upstreamRESTConfig, opts.Namespace); err != nil {
		return fmt.Errorf("error preloading the list of resources to reconcile: %w", err)
	}

	if recorder.RemainResourcesCount == 0 {
		klog.V(0).Info("No resources found to reconcile")
		return nil
	}

	authorization, err := deps.getGCPAuth(ctx, opts)
	if err != nil {
		return fmt.Errorf("error building GCP authorization: %w", err)
	}
	instanceOptions := corepreview.PreviewInstanceOptions{
		UpstreamRESTConfig:       upstreamRESTConfig,
		UpstreamGCPAuthorization: authorization,
		UpstreamGCPHTTPClient:    nil,
		UpstreamGCPQPS:           opts.GCPQPS,
		UpstreamGCPBurst:         opts.GCPBurst,
		Namespace:                opts.Namespace,
	}
	if opts.Timeout == 0 {
		opts.Timeout = defaultTimeout
	}

	// First run: execute the KCC Manager configuring resources strictly under their default controller type
	// This generates baseline preview results reflecting standard reconciliation behavior.
	defaultRunRecorder, err := runKCCManagerPreview(ctx, recorder, instanceOptions, opts.Timeout)
	if err != nil {
		var timeoutErr *TimeoutError
		if errors.As(err, &timeoutErr) {
			// Log out the timeout error and the number of resources not fully reconciled, then continue the run.
			klog.Errorf("Timeout reached during default controller preview run. Number of resources not fully reconciled: %d. Error: %v", defaultRunRecorder.GetRemainResourcesCount(), err)
		} else {
			return fmt.Errorf("error running KCC manager preview with default controller type: %w", err)
		}
	}
	defaultRunResult := defaultRunRecorder.GetOrCreateReconciledResults()

	// Second run: inject an ObjectTransformer into the instance options that explicitly overrides the
	// target controller execution flag for the collected resources, then launch the manager again.
	// This captures and isolates the results from alternative controller reconciliation pathways.
	instanceOptions.ObjectTransformers = []corepreview.ObjectTransformer{corepreview.NewSetAlternativeOverrideTransformer(opts.Namespace)}
	alternativeRunRecorder, err := runKCCManagerPreview(ctx, recorder, instanceOptions, opts.Timeout)
	if err != nil {
		var timeoutErr *TimeoutError
		if errors.As(err, &timeoutErr) {
			// Log out the timeout error and the number of resources not fully reconciled, then continue the run.
			klog.Errorf("Timeout reached during alternative controller preview run. Number of resources not fully reconciled: %d. Error: %v", alternativeRunRecorder.GetRemainResourcesCount(), err)
		} else {
			return fmt.Errorf("error running KCC manager preview with alternative controller type: %w", err)
		}
	}
	alternativeRunResult := alternativeRunRecorder.GetOrCreateReconciledResults()

	return printCapturedObjects(defaultRunRecorder, alternativeRunRecorder, defaultRunResult, alternativeRunResult, opts)
}

func getRESTConfig(ctx context.Context, opts *Options) (*rest.Config, error) {
	// TODO: Add rate limiting to Kube client.
	if opts.InCluster {
		return rest.InClusterConfig()
	}
	var loadingRules clientcmd.ClientConfigLoader
	if opts.Kubeconfig != "" {
		loadingRules = &clientcmd.ClientConfigLoadingRules{ExplicitPath: opts.Kubeconfig}
	} else {
		loadingRules = clientcmd.NewDefaultClientConfigLoadingRules()
	}
	return clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules,
		&clientcmd.ConfigOverrides{}).ClientConfig()
}

func getGCPAuthorization(ctx context.Context, opts *Options) (oauth2.TokenSource, error) {
	if opts != nil && opts.OAuth2Token != "" {
		return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: opts.OAuth2Token}), nil
	}
	scopes := []string{defaultScope}
	ts, err := google.DefaultTokenSource(ctx, scopes...)
	if err != nil {
		return nil, err
	}
	return ts, nil
}

func printCapturedObjects(defaultRunRecorder, alternativeRunRecorder *corepreview.Recorder, defaultRunResult, alternativeRunResult *corepreview.RecorderReconciledResults, opts *Options) error {
	now := time.Now()
	timestamp := now.Format("20060102-150405.000")
	summaryFile := fmt.Sprintf("%s-%s", opts.ReportNamePrefix, timestamp)
	altExpectedMap := corepreview.GetAlternativeControllerExpectedMap(resourceconfig.ControllerConfigStatic)
	if err := defaultRunResult.CombinedSummaryReport(summaryFile, alternativeRunResult, altExpectedMap); err != nil {
		return fmt.Errorf("error writing summary: %w", err)
	}

	if opts.FullReport {
		outputFile := fmt.Sprintf("%s-%s-full", opts.ReportNamePrefix, timestamp)
		if err := defaultRunRecorder.ExportDetailObjectsEvent(outputFile + "-default"); err != nil {
			return fmt.Errorf("error writing events: %w", err)
		}
		if err := alternativeRunRecorder.ExportDetailObjectsEvent(outputFile + "-alternative"); err != nil {
			return fmt.Errorf("error writing events: %w", err)
		}
	}
	return nil
}

func runKCCManagerPreview(ctx context.Context, recorder *corepreview.Recorder, instanceOptions corepreview.PreviewInstanceOptions, timeout int) (*corepreview.Recorder, error) {
	// Make a copy of the recorder to avoid modifying the original recorder.
	recorder = recorder.DeepCopy()

	instance, err := corepreview.NewPreviewInstance(recorder, instanceOptions)
	if err != nil {
		return nil, fmt.Errorf("building preview instance: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Minute)
	defer cancel()

	errChan := make(chan error, 1)
	go func() {
		// The manager runs in a background goroutine and continuously mutates the recorder.
		errChan <- instance.Start(ctx)
	}()

	select {
	case err := <-errChan:
		if err != nil {
			return nil, fmt.Errorf("error starting preview: %w", err)
		}
	case <-ctx.Done():
		// When a timeout occurs, the context is cancelled, signaling the manager to stop.
		// However, we must explicitly wait for the manager's goroutine to finish its graceful
		// shutdown before returning. This prevents a data race where the main thread reads
		// from the recorder (e.g., to generate reports) while the background manager is
		// still performing its final mutations.
		<-errChan
		return recorder, &TimeoutError{Err: ctx.Err()}
	}
	return recorder, nil
}

type TimeoutError struct {
	Err error
}

func (e *TimeoutError) Error() string {
	return fmt.Sprintf("timeout reached: %v", e.Err)
}

func (e *TimeoutError) Unwrap() error {
	return e.Err
}
