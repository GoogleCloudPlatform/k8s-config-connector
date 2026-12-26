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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	corepreview "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cli/preview"
	"golang.org/x/oauth2"
	sigsyaml "sigs.k8s.io/yaml"
)

func noopLogging(_ *Options, _ io.Writer) func() {
	return func() {}
}

func sampleAdoptionReport() *corepreview.AdoptionReport {
	r := &corepreview.AdoptionReport{
		Resources: []corepreview.ResourceAdoptionResult{
			{
				APIVersion:     "storage.cnrm.cloud.google.com/v1beta1",
				Kind:           "StorageBucket",
				Namespace:      "default",
				Name:           "my-bucket",
				ControllerType: "tf",
				Action:         corepreview.AdoptionActionUpdate,
				LiveExists:     true,
				TargetResource: "https://storage.googleapis.com/storage/v1/b/my-bucket",
				Diffs: []corepreview.FieldDiff{
					{Op: corepreview.DiffOpAdd, Path: "labels.env", New: "prod"},
					{Op: corepreview.DiffOpRemove, Path: "labels.legacy", Old: "true"},
				},
			},
		},
	}
	r.ComputeSummary()
	return r
}

func TestExecuteLocal_PureStdoutFormatting(t *testing.T) {
	t.Parallel()

	staticAuth := func(_ context.Context, _ *Options) (oauth2.TokenSource, error) {
		return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "unit-test-token"}), nil
	}
	stubRunner := func(_ context.Context, opts corepreview.LocalAdoptionOptions) (*corepreview.AdoptionReport, error) {
		if opts.Project != "my-project" {
			t.Errorf("runner received Project=%q, want my-project", opts.Project)
		}
		return sampleAdoptionReport(), nil
	}

	t.Run("json format outputs pure parseable JSON to stdout", func(t *testing.T) {
		t.Parallel()
		opts := NewOptions()
		opts.Files = []string{"bucket.yaml"}
		opts.Project = "my-project"
		opts.Format = "json"

		var outBuf, errBuf bytes.Buffer
		err := executeWithDeps(context.Background(), opts, IOStreams{
			In:  strings.NewReader(""),
			Out: &outBuf,
			Err: &errBuf,
		}, executeDeps{runLocalAdoption: stubRunner, getGCPAuth: staticAuth, configureLogging: noopLogging})
		if err != nil {
			t.Fatalf("executeWithDeps failed: %v", err)
		}

		var decoded corepreview.AdoptionReport
		if err := json.Unmarshal(outBuf.Bytes(), &decoded); err != nil {
			t.Fatalf("stdout is not pure valid JSON: %v\nstdout:\n%s", err, outBuf.String())
		}
		if decoded.Summary.Update != 1 || len(decoded.Resources) != 1 || decoded.Resources[0].Name != "my-bucket" {
			t.Errorf("unexpected decoded JSON report: %+v", decoded)
		}
		if errBuf.Len() != 0 {
			t.Errorf("expected empty stderr at verbose=0, got: %q", errBuf.String())
		}
	})

	t.Run("yaml format outputs pure parseable YAML to stdout", func(t *testing.T) {
		t.Parallel()
		opts := NewOptions()
		opts.Files = []string{"bucket.yaml"}
		opts.Project = "my-project"
		opts.Format = "yaml"

		var outBuf, errBuf bytes.Buffer
		err := executeWithDeps(context.Background(), opts, IOStreams{
			In:  strings.NewReader(""),
			Out: &outBuf,
			Err: &errBuf,
		}, executeDeps{runLocalAdoption: stubRunner, getGCPAuth: staticAuth, configureLogging: noopLogging})
		if err != nil {
			t.Fatalf("executeWithDeps failed: %v", err)
		}

		var decoded corepreview.AdoptionReport
		if err := sigsyaml.Unmarshal(outBuf.Bytes(), &decoded); err != nil {
			t.Fatalf("stdout is not pure valid YAML: %v\nstdout:\n%s", err, outBuf.String())
		}
		if decoded.Summary.Update != 1 || decoded.Resources[0].Action != corepreview.AdoptionActionUpdate {
			t.Errorf("unexpected decoded YAML report: %+v", decoded)
		}
	})

	t.Run("text format renders plan output cleanly to stdout", func(t *testing.T) {
		t.Parallel()
		opts := NewOptions()
		opts.Files = []string{"bucket.yaml"}
		opts.Project = "my-project"
		opts.Format = "text"

		var outBuf, errBuf bytes.Buffer
		err := executeWithDeps(context.Background(), opts, IOStreams{
			In:  strings.NewReader(""),
			Out: &outBuf,
			Err: &errBuf,
		}, executeDeps{runLocalAdoption: stubRunner, getGCPAuth: staticAuth, configureLogging: noopLogging})
		if err != nil {
			t.Fatalf("executeWithDeps failed: %v", err)
		}
		got := outBuf.String()
		for _, want := range []string{
			"Config Connector Adoption Preview",
			"~ StorageBucket default/my-bucket [UPDATE]",
			`+ labels.env: "prod"`,
			`- labels.legacy: "true"`,
			"Plan: 0 no-op, 1 to update, 0 to create, 0 immutable conflict, 0 errors.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("text output missing %q\nfull output:\n%s", want, got)
			}
		}
	})
}

func TestExecuteLocal_ErrorExitSemantics(t *testing.T) {
	t.Parallel()

	staticAuth := func(_ context.Context, _ *Options) (oauth2.TokenSource, error) {
		return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "unit-test-token"}), nil
	}

	t.Run("resource ERROR still writes full report to stdout and returns error", func(t *testing.T) {
		t.Parallel()
		opts := NewOptions()
		opts.Files = []string{"broken.yaml"}
		opts.Format = "json"

		errReport := &corepreview.AdoptionReport{
			Resources: []corepreview.ResourceAdoptionResult{
				{
					Kind:   "StorageBucket",
					Name:   "broken-bucket",
					Action: corepreview.AdoptionActionError,
					Errors: []string{"permission denied"},
				},
			},
		}
		errReport.ComputeSummary()

		var outBuf, errBuf bytes.Buffer
		err := executeWithDeps(context.Background(), opts, IOStreams{
			In:  strings.NewReader(""),
			Out: &outBuf,
			Err: &errBuf,
		}, executeDeps{
			runLocalAdoption: func(_ context.Context, _ corepreview.LocalAdoptionOptions) (*corepreview.AdoptionReport, error) {
				return errReport, nil
			},
			getGCPAuth:       staticAuth,
			configureLogging: noopLogging,
		})
		if err == nil {
			t.Fatalf("expected non-nil error when report contains resource errors")
		}
		var decoded corepreview.AdoptionReport
		if uErr := json.Unmarshal(outBuf.Bytes(), &decoded); uErr != nil {
			t.Fatalf("expected full JSON report on stdout even on resource ERROR, got unmarshal err %v:\n%s", uErr, outBuf.String())
		}
		if decoded.Summary.Error != 1 {
			t.Errorf("expected Summary.Error=1, got %+v", decoded.Summary)
		}
	})

	t.Run("IMMUTABLE_CONFLICT exits cleanly (nil error)", func(t *testing.T) {
		t.Parallel()
		opts := NewOptions()
		opts.Files = []string{"immutable.yaml"}
		opts.Format = "json"

		immReport := &corepreview.AdoptionReport{
			Resources: []corepreview.ResourceAdoptionResult{
				{
					Kind:            "BigQueryDataset",
					Name:            "my-dataset",
					Action:          corepreview.AdoptionActionImmutableConflict,
					LiveExists:      true,
					ImmutableFields: []string{"location"},
				},
			},
		}
		immReport.ComputeSummary()

		var outBuf bytes.Buffer
		err := executeWithDeps(context.Background(), opts, IOStreams{
			In:  strings.NewReader(""),
			Out: &outBuf,
			Err: &bytes.Buffer{},
		}, executeDeps{
			runLocalAdoption: func(_ context.Context, _ corepreview.LocalAdoptionOptions) (*corepreview.AdoptionReport, error) {
				return immReport, nil
			},
			getGCPAuth:       staticAuth,
			configureLogging: noopLogging,
		})
		if err != nil {
			t.Fatalf("expected nil error for IMMUTABLE_CONFLICT preview report, got: %v", err)
		}
	})

	t.Run("auth failure returns error without writing to stdout", func(t *testing.T) {
		t.Parallel()
		opts := NewOptions()
		opts.Files = []string{"bucket.yaml"}
		opts.Format = "json"

		var outBuf bytes.Buffer
		err := executeWithDeps(context.Background(), opts, IOStreams{
			In:  strings.NewReader(""),
			Out: &outBuf,
			Err: &bytes.Buffer{},
		}, executeDeps{
			runLocalAdoption: func(_ context.Context, _ corepreview.LocalAdoptionOptions) (*corepreview.AdoptionReport, error) {
				t.Fatalf("runner should not be invoked when auth fails")
				return nil, nil
			},
			getGCPAuth: func(_ context.Context, _ *Options) (oauth2.TokenSource, error) {
				return nil, errors.New("no ADC credentials found")
			},
			configureLogging: noopLogging,
		})
		if err == nil || !strings.Contains(err.Error(), "no ADC credentials found") {
			t.Fatalf("expected auth error, got: %v", err)
		}
		if outBuf.Len() != 0 {
			t.Errorf("expected empty stdout on auth failure, got: %q", outBuf.String())
		}
	})
}

func TestExecuteLocal_ConcurrentDefaultLogging(t *testing.T) {
	staticAuth := func(_ context.Context, _ *Options) (oauth2.TokenSource, error) {
		return oauth2.StaticTokenSource(&oauth2.Token{AccessToken: "unit-test-token"}), nil
	}
	stubRunner := func(_ context.Context, _ corepreview.LocalAdoptionOptions) (*corepreview.AdoptionReport, error) {
		return sampleAdoptionReport(), nil
	}

	const workers = 4
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		verbose := i % 2
		go func(v int) {
			defer wg.Done()
			opts := NewOptions()
			opts.Files = []string{"bucket.yaml"}
			opts.Project = "my-project"
			opts.Format = "json"
			opts.Verbose = v

			var outBuf, errBuf bytes.Buffer
			if err := executeWithDeps(context.Background(), opts, IOStreams{
				In:  strings.NewReader(""),
				Out: &outBuf,
				Err: &errBuf,
			}, executeDeps{
				runLocalAdoption: stubRunner,
				getGCPAuth:       staticAuth,
				configureLogging: nil, // exercises synchronized default configureLocalLogging
			}); err != nil {
				errs <- fmt.Errorf("verbose=%d executeWithDeps failed: %w", v, err)
				return
			}
			var decoded corepreview.AdoptionReport
			if err := json.Unmarshal(outBuf.Bytes(), &decoded); err != nil {
				errs <- fmt.Errorf("verbose=%d invalid JSON stdout: %w", v, err)
				return
			}
			if decoded.Summary.Update != 1 {
				errs <- fmt.Errorf("verbose=%d unexpected summary: %+v", v, decoded.Summary)
			}
		}(verbose)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestRunWithGuardedStdout_RedirectsAndRestores(t *testing.T) {
	origStdout := currentStdout()
	var redirectedInside bool

	rep, err := runWithGuardedStdout(origStdout, &bytes.Buffer{}, 0, func() (*corepreview.AdoptionReport, error) {
		redirectedInside = (os.Stdout != origStdout)
		_, _ = fmt.Print("stray stdout noise that must be swallowed")
		return sampleAdoptionReport(), nil
	})
	if err != nil {
		t.Fatalf("runWithGuardedStdout failed: %v", err)
	}
	if rep == nil || rep.Summary.Update != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if !redirectedInside {
		t.Errorf("expected os.Stdout to be redirected away from origStdout inside fn")
	}
	if currentStdout() != origStdout {
		t.Errorf("expected os.Stdout to be restored to origStdout after runWithGuardedStdout returned")
	}
}
