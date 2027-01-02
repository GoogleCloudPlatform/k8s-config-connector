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

package cmd

import (
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/cli/cmd/preview"
	"github.com/spf13/cobra"
)

const (
	previewExamples = `
	# Preview adopting a local KRM YAML manifest against live GCP state (read-only, no cluster required)
	config-connector preview -i bucket.yaml --project my-project

	# Preview adopting a local manifest with Cloud Asset Inventory cross-check and JSON output
	config-connector preview --file bucket.yaml --project my-project --cai-name //storage.googleapis.com/my-bucket --format json

	# Preview all manifests in a directory
	config-connector preview --dir ./manifests --project my-project

	# Preview a manifest from stdin
	cat bucket.yaml | config-connector preview --stdin --project my-project

	# Preview existing cluster resources (controller migration comparison)
	config-connector preview
	`
)

func NewPreviewCmd() *cobra.Command {
	opts := preview.NewOptions()
	cmd := &cobra.Command{
		Use:     "preview",
		Short:   "preview Config Connector resources or local manifest adoption diffs (read-only)",
		Example: previewExamples,
		Hidden:  true,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.ReadFlags(cmd.Flags())
			if err := opts.Validate(); err != nil {
				return err
			}
			cmd.SilenceUsage = true
			return preview.ExecuteWithIO(cmd.Context(), opts, preview.IOStreams{
				In:  cmd.InOrStdin(),
				Out: cmd.OutOrStdout(),
				Err: cmd.ErrOrStderr(),
			})
		},
		Args: cobra.ExactArgs(0),
	}

	opts.AddFlags(cmd.Flags())

	return cmd
}
