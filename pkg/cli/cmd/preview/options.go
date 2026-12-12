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
	"fmt"
	"strings"

	corepreview "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cli/preview"
	"github.com/spf13/pflag"
)

const (
	kubeconfigFlag       = "kubeconfig"
	timeoutFlag          = "timeout"
	reportNamePrefixFlag = "report-prefix"
	fullReportFlag       = "full-report"
	gcpQPSFlag           = "gcp-qps"
	gcpBurstFlag         = "gcp-burst"
	namespaceFlag        = "namespace"
	verboseFlag          = "verbose"
	inClusterFlag        = "in-cluster"

	fileFlag        = "file"
	dirFlag         = "dir"
	stdinFlag       = "stdin"
	projectFlag     = "project"
	caiNameFlag     = "cai-name"
	formatFlag      = "format"
	oauth2TokenFlag = "oauth2-token"
)

type Options struct {
	Kubeconfig       string
	Timeout          int
	ReportNamePrefix string
	FullReport       bool
	GCPQPS           float64
	GCPBurst         int
	Namespace        string
	Verbose          int
	InCluster        bool

	// Local-manifest adoption preview flags
	Files       []string
	Dir         string
	Stdin       bool
	Project     string
	CAIName     string
	Format      string
	OAuth2Token string

	// Explicit flag-change tracking for mutual exclusivity validation
	kubeconfigExplicit   bool
	inClusterExplicit    bool
	reportPrefixExplicit bool
	fullReportExplicit   bool
	projectExplicit      bool
	caiNameExplicit      bool
	formatExplicit       bool
	oauth2TokenExplicit  bool
}

func NewOptions() *Options {
	return &Options{
		Timeout:          15,
		ReportNamePrefix: "preview-report",
		GCPQPS:           5.0,
		GCPBurst:         5,
		Format:           "text",
	}
}

func (o *Options) AddFlags(flags *pflag.FlagSet) {
	flags.StringVarP(&o.Kubeconfig, kubeconfigFlag, "", o.Kubeconfig, "path to the kubeconfig file.")
	flags.IntVarP(&o.Timeout, timeoutFlag, "", o.Timeout, "timeout in minutes. Default to 15 minutes.")
	flags.StringVarP(&o.ReportNamePrefix, reportNamePrefixFlag, "", o.ReportNamePrefix, "Prefix for the report name. The tool appends a timestamp to this in the format \"YYYYMMDD-HHMMSS.milliseconds\".")
	flags.BoolVarP(&o.FullReport, fullReportFlag, "f", o.FullReport, "Write a full report with all the captured objects. Disabled by default.")
	flags.Float64VarP(&o.GCPQPS, gcpQPSFlag, "q", o.GCPQPS, "Maximum qps for GCP API requests, per service. Default to 5.0. Set gcp-qps to 0 to disable rate limiting.")
	flags.IntVarP(&o.GCPBurst, gcpBurstFlag, "b", o.GCPBurst, "Maximum burst for GCP API requests, per service. Default to 5. Set gcp-qps to 0 to disable rate limiting.")
	flags.StringVarP(&o.Namespace, namespaceFlag, "n", o.Namespace, "Namespace to preview. In cluster mode, all namespaces are previewed if unset; in local-manifest mode, defaults manifest namespace to 'default'.")
	flags.IntVarP(&o.Verbose, verboseFlag, "v", o.Verbose, "Log verbosity level. Default to 0.")
	flags.BoolVarP(&o.InCluster, inClusterFlag, "", o.InCluster, "Run in GKE cluster. Default to false.")

	// Local-manifest adoption preview flags (clusterless, strictly read-only)
	flags.StringArrayVarP(&o.Files, fileFlag, "i", o.Files, "Path to a local KRM YAML manifest file, directory, or '-' for stdin (repeatable). Enables clusterless local-manifest adoption preview mode.")
	flags.StringVarP(&o.Dir, dirFlag, "d", o.Dir, "Path to a directory containing local KRM YAML manifests (recursively scanned for .yaml/.yml). Enables clusterless local-manifest adoption preview mode.")
	flags.BoolVar(&o.Stdin, stdinFlag, o.Stdin, "Read local KRM YAML manifest(s) from standard input. Enables clusterless local-manifest adoption preview mode.")
	flags.StringVar(&o.Project, projectFlag, o.Project, "Optional default GCP project ID applied when a local manifest omits spec.projectRef and cnrm.cloud.google.com/project-id.")
	flags.StringVar(&o.CAIName, caiNameFlag, o.CAIName, "Optional Cloud Asset Inventory asset name (e.g. //storage.googleapis.com/my-bucket) to cross-check against a single local manifest.")
	flags.StringVar(&o.Format, formatFlag, o.Format, "Output format for local-manifest adoption preview: text, json, or yaml. Default to text.")
	flags.StringVar(&o.OAuth2Token, oauth2TokenFlag, o.OAuth2Token, "Optional OAuth 2.0 access token for GCP API reads in local-manifest mode; falls back to Application Default Credentials when empty.")
}

// ReadFlags captures which flags were explicitly set on the command line for mutual exclusivity validation.
func (o *Options) ReadFlags(flags *pflag.FlagSet) {
	if flags == nil {
		return
	}
	o.kubeconfigExplicit = flags.Changed(kubeconfigFlag)
	o.inClusterExplicit = flags.Changed(inClusterFlag)
	o.reportPrefixExplicit = flags.Changed(reportNamePrefixFlag)
	o.fullReportExplicit = flags.Changed(fullReportFlag)
	o.projectExplicit = flags.Changed(projectFlag)
	o.caiNameExplicit = flags.Changed(caiNameFlag)
	o.formatExplicit = flags.Changed(formatFlag)
	o.oauth2TokenExplicit = flags.Changed(oauth2TokenFlag)
}

// IsLocalMode reports whether clusterless local-manifest adoption preview mode is active.
func (o *Options) IsLocalMode() bool {
	return len(o.Files) > 0 || o.Dir != "" || o.Stdin
}

// Validate validates flag values and enforces mutual exclusivity between local-manifest mode and cluster mode.
func (o *Options) Validate() error {
	if o.Timeout <= 0 {
		return fmt.Errorf("--timeout must be greater than 0, got %d", o.Timeout)
	}
	if o.GCPQPS < 0 {
		return fmt.Errorf("--gcp-qps must be non-negative, got %v", o.GCPQPS)
	}
	if o.GCPBurst < 0 {
		return fmt.Errorf("--gcp-burst must be non-negative, got %d", o.GCPBurst)
	}
	if o.Verbose < 0 {
		return fmt.Errorf("--verbose must be non-negative, got %d", o.Verbose)
	}

	if o.IsLocalMode() {
		if o.kubeconfigExplicit || o.Kubeconfig != "" {
			return fmt.Errorf("--kubeconfig cannot be used with local-manifest preview (--file, --dir, or --stdin)")
		}
		if o.inClusterExplicit || o.InCluster {
			return fmt.Errorf("--in-cluster cannot be used with local-manifest preview (--file, --dir, or --stdin)")
		}
		if o.reportPrefixExplicit {
			return fmt.Errorf("--report-prefix cannot be used with local-manifest preview (--file, --dir, or --stdin)")
		}
		if o.fullReportExplicit || o.FullReport {
			return fmt.Errorf("--full-report (-f) cannot be used with local-manifest preview (--file, --dir, or --stdin)")
		}

		for _, f := range o.Files {
			if strings.TrimSpace(f) == "" {
				return fmt.Errorf("--file path must not be empty")
			}
			if f == "-" && o.Stdin {
				return fmt.Errorf("cannot specify both --stdin and '-' in --file")
			}
		}

		switch strings.ToLower(strings.TrimSpace(o.Format)) {
		case "", "text", "json", "yaml":
		default:
			return fmt.Errorf("invalid --format %q: must be one of text, json, yaml", o.Format)
		}

		if o.CAIName != "" {
			if err := corepreview.ValidateCAIName(o.CAIName); err != nil {
				return fmt.Errorf("invalid --cai-name: %w", err)
			}
		}
		return nil
	}

	// Cluster-migration mode: reject local-only flags.
	if o.projectExplicit || o.Project != "" {
		return fmt.Errorf("--project is only supported in local-manifest preview mode (specify --file/-i, --dir/-d, or --stdin)")
	}
	if o.caiNameExplicit || o.CAIName != "" {
		return fmt.Errorf("--cai-name is only supported in local-manifest preview mode (specify --file/-i, --dir/-d, or --stdin)")
	}
	if o.formatExplicit {
		return fmt.Errorf("--format is only supported in local-manifest preview mode (specify --file/-i, --dir/-d, or --stdin)")
	}
	if o.oauth2TokenExplicit || o.OAuth2Token != "" {
		return fmt.Errorf("--oauth2-token is only supported in local-manifest preview mode (specify --file/-i, --dir/-d, or --stdin)")
	}
	return nil
}
