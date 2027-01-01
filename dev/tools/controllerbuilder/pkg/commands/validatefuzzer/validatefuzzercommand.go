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

package validatefuzzer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/codegen"
	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/options"
	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/protoapi"
	"github.com/spf13/cobra"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type validateFuzzerOptions struct {
	*options.GenerateOptions
	baseCommit       string
	service          string
	resources        options.ResourceList
	apiGoPackagePath string
	apiDirectory     string
	directDirectory  string
	all              bool
}

func (o *validateFuzzerOptions) InitDefaults() error {
	if err := o.GenerateOptions.InitDefaults(); err != nil {
		return err
	}
	root, err := options.RepoRoot()
	if err != nil {
		return err
	}
	o.apiGoPackagePath = "github.com/GoogleCloudPlatform/k8s-config-connector/apis/"
	o.apiDirectory = filepath.Join(root, "apis")
	o.directDirectory = filepath.Join(root, "pkg/controller/direct")
	return nil
}

func (o *validateFuzzerOptions) BindFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&o.baseCommit, "base-commit", o.baseCommit, "git ref of base commit to compare against for incremental checking")
	cmd.Flags().StringVarP(&o.service, "service", "s", o.service, "filter by proto service or package")
	cmd.Flags().Var(&o.resources, "resource", "a KRM kind and its proto message, as Kind:Message; repeatable")
	cmd.Flags().StringVar(&o.apiGoPackagePath, "api-go-package-path", o.apiGoPackagePath, "import path of the KRM API packages")
	cmd.Flags().StringVar(&o.apiDirectory, "api-dir", o.apiDirectory, "base directory of the KRM API packages")
	cmd.Flags().StringVar(&o.directDirectory, "direct-dir", o.directDirectory, "base directory of the direct controllers")
	cmd.Flags().BoolVar(&o.all, "all", false, "validate all fuzzer resources across the repository")
}

func BuildCommand(baseOptions *options.GenerateOptions) *cobra.Command {
	opt := &validateFuzzerOptions{
		GenerateOptions: baseOptions,
	}
	if err := opt.InitDefaults(); err != nil {
		fmt.Fprintf(os.Stderr, "Error initializing defaults: %v\n", err)
		os.Exit(1)
	}

	cmd := &cobra.Command{
		Use:     "validate-fuzzer-coverage",
		Aliases: []string{"validate-fuzzer"},
		Short:   "Validate that implemented Direct mapper fields are covered by round-trip fuzzers",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			return RunValidateFuzzerCoverage(ctx, opt)
		},
	}

	opt.BindFlags(cmd)
	return cmd
}

func RunValidateFuzzerCoverage(ctx context.Context, opt *validateFuzzerOptions) error {
	root, err := options.RepoRoot()
	if err != nil {
		return err
	}

	// 1. Identify which fuzzer files to validate
	var fuzzerFiles []string

	if opt.baseCommit != "" {
		changed, err := getChangedServicesAndFiles(root, opt.baseCommit)
		if err != nil {
			return fmt.Errorf("checking git diff: %w", err)
		}
		if len(changed) == 0 {
			fmt.Println("No direct controller or KRM API changes detected.")
			return nil
		}
		// Find fuzzer files in the changed services
		for _, svcDir := range changed {
			files := findFuzzerFilesInDir(svcDir)
			fuzzerFiles = append(fuzzerFiles, files...)
		}
		if len(fuzzerFiles) == 0 {
			fmt.Println("No fuzzer files associated with changed services.")
			return nil
		}
	} else if len(opt.resources) > 0 {
		for _, res := range opt.resources {
			matches := findFuzzerFilesForKind(opt.directDirectory, res.Kind)
			fuzzerFiles = append(fuzzerFiles, matches...)
		}
	} else if opt.service != "" {
		svcDir := filepath.Join(opt.directDirectory, filepath.FromSlash(opt.service))
		fuzzerFiles = findFuzzerFilesInDir(svcDir)
	} else {
		// All fuzzer files in direct controllers
		fuzzerFiles = findAllFuzzerFiles(opt.directDirectory)
	}

	if len(fuzzerFiles) == 0 {
		fmt.Println("No fuzzer files found to validate.")
		return nil
	}

	// 2. Load Proto
	if _, err := os.Stat(opt.ProtoSourcePath); os.IsNotExist(err) {
		// Try running generate-proto.sh
		genScript := filepath.Join(root, "dev/tools/controllerbuilder/generate-proto.sh")
		if _, err := os.Stat(genScript); err == nil {
			fmt.Println("Compiling proto descriptors via generate-proto.sh...")
			cmd := exec.CommandContext(ctx, genScript)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("running generate-proto.sh: %w", err)
			}
		}
	}

	api, err := protoapi.LoadProto(opt.ProtoSourcePath, opt.ProtoOverlayPath)
	if err != nil {
		return fmt.Errorf("loading proto from %s: %w", opt.ProtoSourcePath, err)
	}

	// 3. Validate each fuzzer file
	var allConflicts []codegen.FuzzerCoverageConflict

	for _, fuzzerFile := range fuzzerFiles {
		parsed, err := codegen.ParseFuzzerFile(fuzzerFile)
		if err != nil {
			continue
		}

		dir := filepath.Dir(fuzzerFile)
		msgName, msgDesc := resolveProtoMessage(fuzzerFile, dir, parsed, api, root)
		if msgDesc == nil {
			// If proto message cannot be resolved, we can still validate declared SpecField vs Unimplemented
			conflicts, err := codegen.ValidateFuzzerExclusions(codegen.FuzzerValidationInput{
				Kind:       parsed.Kind,
				FuzzerFile: fuzzerFile,
			})
			if err == nil {
				allConflicts = append(allConflicts, conflicts...)
			}
			continue
		}

		directIndex, err := codegen.LoadGoPackageIndex(dir)
		if err != nil {
			continue
		}
		krmLoader := codegen.NewFuzzerKRMLoader(opt.apiGoPackagePath, opt.apiDirectory)

		version := parsed.APIVersion
		if version == "" {
			version = guessAPIVersion(dir, opt.apiDirectory)
		}

		conflicts, err := codegen.ValidateFuzzerExclusions(codegen.FuzzerValidationInput{
			Kind:       parsed.Kind,
			Version:    version,
			Message:    msgDesc,
			Direct:     directIndex,
			KRM:        krmLoader,
			FuzzerFile: fuzzerFile,
		})
		if err != nil {
			continue
		}

		_ = msgName
		allConflicts = append(allConflicts, conflicts...)
	}

	// 4. If incremental enforcement with baseCommit is requested, filter out pre-existing conflicts
	if opt.baseCommit != "" {
		allConflicts = codegen.FilterNewConflicts(root, opt.baseCommit, allConflicts)
	}

	// 5. Output results
	if len(allConflicts) > 0 {
		fmt.Fprintln(os.Stderr, codegen.FormatConflicts(allConflicts))
		return fmt.Errorf("found %d fuzzer coverage gap(s)", len(allConflicts))
	}

	fmt.Println("Fuzzer coverage validation passed. No newly implemented fields remain excluded.")
	return nil
}

func getChangedServicesAndFiles(repoRoot, baseRev string) ([]string, error) {
	// Verify baseRev exists
	if err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", baseRev).Run(); err != nil {
		return nil, fmt.Errorf("git rev-parse %s: %w", baseRev, err)
	}

	out, err := exec.Command("git", "-C", repoRoot, "diff", "--name-only", baseRev, "HEAD").Output()
	if err != nil {
		return nil, err
	}

	serviceDirs := make(map[string]bool)
	directPrefix := "pkg/controller/direct/"
	apisPrefix := "apis/"

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, directPrefix) {
			rel := strings.TrimPrefix(line, directPrefix)
			parts := strings.Split(rel, "/")
			if len(parts) > 1 {
				// e.g. pkg/controller/direct/container
				svcDir := filepath.Join(repoRoot, directPrefix, parts[0])
				serviceDirs[svcDir] = true
			}
		} else if strings.HasPrefix(line, apisPrefix) {
			rel := strings.TrimPrefix(line, apisPrefix)
			parts := strings.Split(rel, "/")
			if len(parts) > 1 {
				// e.g. apis/container/... maps to pkg/controller/direct/container
				svcDir := filepath.Join(repoRoot, directPrefix, parts[0])
				if _, err := os.Stat(svcDir); err == nil {
					serviceDirs[svcDir] = true
				}
			}
		}
	}

	var result []string
	for dir := range serviceDirs {
		result = append(result, dir)
	}
	return result, nil
}

func findFuzzerFilesInDir(dir string) []string {
	var files []string
	_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}
		name := info.Name()
		if strings.HasSuffix(name, "_fuzzer.go") || strings.HasSuffix(name, "_fuzzer.generated.go") {
			if !strings.HasSuffix(name, "_test.go") && !strings.HasSuffix(name, "_filter.go") {
				files = append(files, p)
			}
		}
		return nil
	})
	return files
}

func findAllFuzzerFiles(baseDir string) []string {
	return findFuzzerFilesInDir(baseDir)
}

func findFuzzerFilesForKind(baseDir, kind string) []string {
	lowerKind := strings.ToLower(kind)
	var matches []string
	for _, f := range findAllFuzzerFiles(baseDir) {
		name := filepath.Base(f)
		if strings.HasPrefix(name, lowerKind+"_fuzzer") {
			matches = append(matches, f)
		}
	}
	return matches
}

func resolveProtoMessage(fuzzerFile, dir string, parsed *codegen.ParsedFuzzer, api *protoapi.Proto, repoRoot string) (string, protoreflect.MessageDescriptor) {
	if parsed.ProtoMessage != "" {
		desc, err := api.Files().FindDescriptorByName(protoreflect.FullName(parsed.ProtoMessage))
		if err == nil {
			if md, ok := desc.(protoreflect.MessageDescriptor); ok {
				return parsed.ProtoMessage, md
			}
		}
	}

	// Check sibling files for // proto.message:
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(b), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "// proto.message:") {
					msg := strings.TrimSpace(strings.TrimPrefix(line, "// proto.message:"))
					desc, err := api.Files().FindDescriptorByName(protoreflect.FullName(msg))
					if err == nil {
						if md, ok := desc.(protoreflect.MessageDescriptor); ok {
							return msg, md
						}
					}
				}
			}
		}
	}

	return "", nil
}

func guessAPIVersion(directDir, apiDir string) string {
	svcName := filepath.Base(directDir)
	svcAPIDir := filepath.Join(apiDir, svcName)
	entries, err := os.ReadDir(svcAPIDir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() && (strings.HasPrefix(e.Name(), "v1") || strings.HasPrefix(e.Name(), "v2")) {
				return e.Name()
			}
		}
	}
	return "v1beta1"
}
