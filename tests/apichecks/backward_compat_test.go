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

package lint

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/judgement"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/yaml"
)

// TestCRDBackwardCompatibility verifies that CRD changes relative to the base
// branch are backward-compatible for all pre-existing and already-triaged Kinds.
//
// Kinds that are currently untriaged in apis/<service>/judgement_queue.yaml
// (or are being triaged for the first time in the current branch from an open
// untriaged-bulk-generation entry at the base commit), as well as unreleased
// alpha-only Kinds at the base commit (listed in BLOCKED_KINDS in
// dev/tasks/build-release-bundle or absent from ControllerConfigStatic in
// pkg/controller/resourceconfig/static_config.go), may make breaking changes to
// (or rename/delete) their own CRD schema, provided they do not break any
// shared struct used by a released, pre-existing, or already-triaged Kind.
func TestCRDBackwardCompatibility(t *testing.T) {
	t.Parallel()

	repoRoot := findGitRepoRoot(t)
	baseRev := resolveBaseRevision(t, repoRoot)
	changedCRDs := changedCRDFiles(t, repoRoot, baseRev)
	if len(changedCRDs) == 0 {
		return
	}

	baseState := loadBaseReleaseState(repoRoot, baseRev)

	var failures []string
	for _, relPath := range changedCRDs {
		if msg := checkCRDFileBackwardCompatibilityWithState(repoRoot, baseRev, relPath, baseState); msg != "" {
			failures = append(failures, msg)
		}
	}

	if len(failures) > 0 {
		t.Fatalf("backward-incompatible CRD changes detected against %s:\n\n%s\n\n"+
			"Hint: If this change was caused by modifying a shared nested struct in types.generated.go "+
			"while triaging another resource, keep the original struct untouched in types.generated.go "+
			"and define a forked struct for your resource using the 4-suffix convention "+
			"(<Struct>WithRequired, <Struct>WithRefs, <Struct>Spec, or <Struct>WithMultipleChanges).",
			baseRev, strings.Join(failures, "\n\n"))
	}
}

type baseReleaseState struct {
	blockedKinds map[string]bool
	staticConfig map[schema.GroupKind]bool
}

func loadBaseReleaseState(repoRoot, rev string) baseReleaseState {
	return baseReleaseState{
		blockedKinds: loadBlockedKindsAtRef(repoRoot, rev),
		staticConfig: loadStaticConfigAtRef(repoRoot, rev),
	}
}

func isUnreleasedAtBase(kind, group string, state baseReleaseState) bool {
	if state.blockedKinds[strings.ToLower(kind)] {
		return true
	}
	if state.staticConfig != nil && !state.staticConfig[schema.GroupKind{Group: group, Kind: kind}] {
		return true
	}
	return false
}

func checkCRDFileBackwardCompatibility(repoRoot, baseRev, relCRDPath string) string {
	return checkCRDFileBackwardCompatibilityWithState(repoRoot, baseRev, relCRDPath, loadBaseReleaseState(repoRoot, baseRev))
}

// allowedBreakingV1Alpha1Renames contains alpha-only kinds whose CRD was
// intentionally renamed or moved before being released in a release bundle,
// or whose required fields were corrected in v1alpha1.
var allowedBreakingV1Alpha1Renames = map[schema.GroupKind]bool{
	{Group: "dialogflow.cnrm.cloud.google.com", Kind: "DialogflowPlaybook"}:                true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformCachedContent"}:           true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformHyperparameterTuningJob"}: true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformModelMonitor"}:            true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformNotebookExecutionJob"}:    true,
	{Group: "aiplatform.cnrm.cloud.google.com", Kind: "AIPlatformRAGCorpus"}:               true,
}

func checkCRDFileBackwardCompatibilityWithState(repoRoot, baseRev, relCRDPath string, baseState baseReleaseState) string {
	oldBytes, isNew, err := gitShowFile(repoRoot, baseRev, relCRDPath)
	if err != nil {
		return fmt.Sprintf("%s: reading base CRD at %s: %v", relCRDPath, baseRev, err)
	}
	if isNew {
		return ""
	}

	oldCRD, err := unmarshalCRD(oldBytes)
	if err != nil {
		return fmt.Sprintf("%s: parsing base CRD at %s: %v", relCRDPath, baseRev, err)
	}

	kind := oldCRD.Spec.Names.Kind
	group := oldCRD.Spec.Group
	if isAlphaOnlyCRD(oldCRD) && (isUnreleasedAtBase(kind, group, baseState) || allowedBreakingV1Alpha1Renames[schema.GroupKind{Group: group, Kind: kind}]) {
		return ""
	}
	baseQueue := loadServiceQueueAtRef(repoRoot, baseRev, group)
	headQueue := loadServiceQueueFromDisk(repoRoot, group)
	if isKindUntriaged(kind, group, baseQueue, headQueue) {
		return ""
	}

	newBytes, err := os.ReadFile(filepath.Join(repoRoot, relCRDPath))
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Sprintf("%s (%s.%s): CRD file was deleted for a triaged or pre-existing resource", relCRDPath, kind, group)
		}
		return fmt.Sprintf("%s: reading current CRD: %v", relCRDPath, err)
	}

	newCRD, err := unmarshalCRD(newBytes)
	if err != nil {
		return fmt.Sprintf("%s: parsing current CRD: %v", relCRDPath, err)
	}

	diffs := compareCRDBackwardCompatibility(oldCRD, newCRD)
	if len(diffs) == 0 {
		return ""
	}
	return fmt.Sprintf("%s (%s.%s):\n  %s", relCRDPath, kind, group, strings.Join(diffs, "\n  "))
}

// isKindUntriaged reports whether a Kind that already existed at baseRev is
// exempt from backward-compatibility enforcement because it is still untriaged
// or is being triaged for the first time from an open untriaged-bulk-generation
// entry at baseRev.
func isKindUntriaged(kind, group string, baseQueue, headQueue *judgement.Queue) bool {
	baseStatus := untriagedEntryStatus(baseQueue, kind, group)
	headStatus := untriagedEntryStatus(headQueue, kind, group)
	if baseStatus == judgement.StatusOpen {
		return true
	}
	if baseStatus == judgement.StatusResolved {
		return false
	}
	return headStatus == judgement.StatusOpen
}

func untriagedEntryStatus(q *judgement.Queue, kind, group string) judgement.Status {
	if q == nil {
		return ""
	}
	for _, e := range q.Entries {
		if e.Kind == kind && e.Group == group && e.Reason == judgement.ReasonUntriagedBulkGeneration {
			return e.Status
		}
	}
	return ""
}

func loadServiceQueueAtRef(repoRoot, rev, group string) *judgement.Queue {
	relPath := serviceQueueRelPath(group)
	if relPath == "" {
		return nil
	}
	data, isNew, err := gitShowFile(repoRoot, rev, relPath)
	if err != nil || isNew {
		return nil
	}
	var q judgement.Queue
	if err := yaml.Unmarshal(data, &q); err != nil {
		return nil
	}
	return &q
}

func loadServiceQueueFromDisk(repoRoot, group string) *judgement.Queue {
	relPath := serviceQueueRelPath(group)
	if relPath == "" {
		return nil
	}
	q, err := judgement.Read(filepath.Join(repoRoot, relPath))
	if err != nil {
		return nil
	}
	return q
}

func serviceQueueRelPath(group string) string {
	service := strings.TrimSuffix(group, ".cnrm.cloud.google.com")
	if service == "" || service == group {
		return ""
	}
	return filepath.Join("apis", service, judgement.FileName)
}

const (
	releaseBundleScriptPath = "dev/tasks/build-release-bundle"
	staticConfigPath        = "pkg/controller/resourceconfig/static_config.go"
)

func loadBlockedKindsAtRef(repoRoot, rev string) map[string]bool {
	data, isNew, err := gitShowFile(repoRoot, rev, releaseBundleScriptPath)
	if err != nil || isNew {
		return nil
	}
	return parseBlockedKinds(string(data))
}

func parseBlockedKinds(script string) map[string]bool {
	const marker = "BLOCKED_KINDS=("
	start := strings.Index(script, marker)
	if start < 0 {
		return nil
	}
	rest := script[start+len(marker):]
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return nil
	}
	blocked := make(map[string]bool)
	for _, line := range strings.Split(rest[:end], "\n") {
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		for _, tok := range strings.Fields(line) {
			tok = strings.Trim(tok, `"'`)
			if tok != "" {
				blocked[strings.ToLower(tok)] = true
			}
		}
	}
	return blocked
}

func loadStaticConfigAtRef(repoRoot, rev string) map[schema.GroupKind]bool {
	data, isNew, err := gitShowFile(repoRoot, rev, staticConfigPath)
	if err != nil || isNew {
		return nil
	}
	return parseStaticConfigGroupKinds(string(data))
}

func parseStaticConfigGroupKinds(src string) map[schema.GroupKind]bool {
	f, err := parser.ParseFile(token.NewFileSet(), staticConfigPath, src, 0)
	if err != nil {
		return nil
	}
	var result map[schema.GroupKind]bool
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, name := range vs.Names {
			if name.Name != "ControllerConfigStatic" || i >= len(vs.Values) {
				continue
			}
			cl, ok := vs.Values[i].(*ast.CompositeLit)
			if !ok {
				continue
			}
			result = make(map[schema.GroupKind]bool, len(cl.Elts))
			for _, elt := range cl.Elts {
				kv, ok := elt.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				keyLit, ok := kv.Key.(*ast.CompositeLit)
				if !ok {
					continue
				}
				var group, kind string
				for _, field := range keyLit.Elts {
					fkv, ok := field.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					ident, ok := fkv.Key.(*ast.Ident)
					if !ok {
						continue
					}
					lit, ok := fkv.Value.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						continue
					}
					val, err := strconv.Unquote(lit.Value)
					if err != nil {
						continue
					}
					switch ident.Name {
					case "Group":
						group = val
					case "Kind":
						kind = val
					}
				}
				if group != "" && kind != "" {
					result[schema.GroupKind{Group: group, Kind: kind}] = true
				}
			}
		}
		return true
	})
	return result
}

func isAlphaOnlyCRD(crd *apiextensionsv1.CustomResourceDefinition) bool {
	if len(crd.Spec.Versions) == 0 {
		return false
	}
	for _, v := range crd.Spec.Versions {
		if !strings.Contains(v.Name, "alpha") {
			return false
		}
	}
	return true
}

// compareCRDBackwardCompatibility returns breaking schema diffs between oldCRD and newCRD.
func compareCRDBackwardCompatibility(oldCRD, newCRD *apiextensionsv1.CustomResourceDefinition) []string {
	var diffs []string

	oldVersions := flattenCRDVersions(oldCRD)
	newVersions := flattenCRDVersions(newCRD)

	for _, vName := range slices.Sorted(maps.Keys(oldVersions)) {
		if _, ok := newVersions[vName]; !ok {
			diffs = append(diffs, fmt.Sprintf("version %q removed", vName))
		}
	}

	for _, vName := range slices.Sorted(maps.Keys(oldVersions)) {
		newPaths, ok := newVersions[vName]
		if !ok {
			continue
		}
		diffs = append(diffs, diffVersionBackwardCompatibility(vName, oldVersions[vName], newPaths)...)
	}
	return diffs
}

func diffVersionBackwardCompatibility(version string, oldPaths, newPaths map[string]string) []string {
	var diffs []string
	prefix := fmt.Sprintf("[%s] ", version)

	for _, path := range slices.Sorted(maps.Keys(oldPaths)) {
		if _, _, ok := splitRequiredMarkerPath(path); ok {
			continue
		}
		oldType := oldPaths[path]
		newType, ok := newPaths[path]
		if !ok {
			if !hasRemovedAncestor(path, oldPaths, newPaths) {
				diffs = append(diffs, fmt.Sprintf("%sfield removed: %s (was %s)", prefix, path, oldType))
			}
			continue
		}
		if oldType != newType && !isAllowedFieldTypeWidening(path, oldType, newType) {
			diffs = append(diffs, fmt.Sprintf("%sfield type changed: %s (%s -> %s)", prefix, path, oldType, newType))
		}
	}

	for _, path := range slices.Sorted(maps.Keys(newPaths)) {
		if parentPath, fieldPath, ok := splitRequiredMarkerPath(path); ok {
			if _, wasRequired := oldPaths[path]; !wasRequired {
				if parentPath == "" || oldPaths[parentPath] != "" {
					diffs = append(diffs, fmt.Sprintf("%sfield made required: %s", prefix, fieldPath))
				}
			}
			continue
		}
		if _, existed := oldPaths[path]; !existed && newPaths[path] == "empty-object" {
			diffs = append(diffs, fmt.Sprintf("%sfield added is an empty object: %s", prefix, path))
		}
	}
	return diffs
}

func flattenCRDVersions(crd *apiextensionsv1.CustomResourceDefinition) map[string]map[string]string {
	out := make(map[string]map[string]string)
	for _, v := range crd.Spec.Versions {
		if v.Schema == nil || v.Schema.OpenAPIV3Schema == nil {
			continue
		}
		paths := make(map[string]string)
		flattenOpenAPISchema("", walkOpenAPISchema(v.Schema.OpenAPIV3Schema, 0), paths)
		out[v.Name] = paths
	}
	return out
}

func walkOpenAPISchema(s *apiextensionsv1.JSONSchemaProps, depth int) any {
	if s == nil {
		return "unknown"
	}
	if depth > 50 {
		return "unknown (depth limit exceeded)"
	}

	var res any
	switch {
	case s.XPreserveUnknownFields != nil && *s.XPreserveUnknownFields:
		res = "json"
	case len(s.Properties) > 0:
		m := make(map[string]any, len(s.Properties))
		for k, v := range s.Properties {
			val := v
			m[k] = walkOpenAPISchema(&val, depth+1)
		}
		res = m
	case s.Type == "array":
		if s.Items != nil && s.Items.Schema != nil {
			res = []any{walkOpenAPISchema(s.Items.Schema, depth+1)}
		} else {
			res = []any{"any"}
		}
	case s.AdditionalProperties != nil:
		res = walkAdditionalProperties(s.AdditionalProperties, depth)
	case s.Type == "object":
		res = "empty-object"
	default:
		res = walkScalarOrComposite(s)
	}

	if len(s.Required) > 0 {
		m := make(map[string]any)
		if existing, ok := res.(map[string]any); ok {
			maps.Copy(m, existing)
		} else {
			m[":type"] = res
		}
		for _, req := range s.Required {
			m[":required."+req] = "required"
		}
		return m
	}
	return res
}

func walkAdditionalProperties(ap *apiextensionsv1.JSONSchemaPropsOrBool, depth int) any {
	if ap.Schema != nil {
		val := walkOpenAPISchema(ap.Schema, depth+1)
		if str, ok := val.(string); ok {
			return fmt.Sprintf("map[string]%s", str)
		}
		return map[string]any{"KEY": val}
	}
	if !ap.Allows {
		return "map[string]none"
	}
	return "map[string]any"
}

func walkScalarOrComposite(s *apiextensionsv1.JSONSchemaProps) any {
	if s.Type == "" {
		return "any"
	}
	if s.Format == "int32" || s.Format == "int64" {
		return s.Format
	}
	if s.Format != "" {
		return fmt.Sprintf("%s (%s)", s.Type, s.Format)
	}
	return s.Type
}

func flattenOpenAPISchema(path string, schema any, out map[string]string) {
	switch v := schema.(type) {
	case map[string]any:
		if path != "" {
			out[path] = "object"
		}
		for k, child := range v {
			if k == ":type" {
				flattenOpenAPISchema(path, child, out)
				continue
			}
			childPath := k
			if path != "" {
				childPath = path + "." + k
			}
			flattenOpenAPISchema(childPath, child, out)
		}
	case []any:
		if path != "" {
			out[path] = "array"
		}
		for _, item := range v {
			flattenOpenAPISchema(path+"[]", item, out)
		}
	case string:
		out[path] = v
	}
}

func splitRequiredMarkerPath(path string) (parentPath, fieldPath string, ok bool) {
	if parent, field, found := strings.Cut(path, ".:required."); found {
		return parent, parent + "." + field, true
	}
	if field, found := strings.CutPrefix(path, ":required."); found {
		return "", field, true
	}
	return "", "", false
}

func hasRemovedAncestor(path string, oldPaths, newPaths map[string]string) bool {
	for i := 0; i < len(path); i++ {
		if path[i] == '.' || path[i] == '[' {
			anc := path[:i]
			if _, inOld := oldPaths[anc]; inOld {
				if _, inNew := newPaths[anc]; !inNew {
					return true
				}
			}
		}
	}
	return false
}

func isAllowedFieldTypeWidening(path, oldType, newType string) bool {
	if isAllowedStatusIntegerWidening(path, oldType, newType) {
		return true
	}
	// An empty-object ({}) widening to json (preserving unknown fields) is backward compatible:
	// all payloads valid under empty-object remain valid under json.
	if oldType == "empty-object" && newType == "json" {
		return true
	}
	return false
}

func isAllowedStatusIntegerWidening(path, oldType, newType string) bool {
	if path != "status" && !strings.HasPrefix(path, "status.") && !strings.HasPrefix(path, "status[") {
		return false
	}
	isInt := func(t string) bool {
		return t == "integer" || t == "int32" || t == "int64"
	}
	if isInt(oldType) && isInt(newType) {
		return !(oldType == "int64" && newType == "int32")
	}
	return false
}

func unmarshalCRD(data []byte) (*apiextensionsv1.CustomResourceDefinition, error) {
	var crd apiextensionsv1.CustomResourceDefinition
	if err := yaml.Unmarshal(data, &crd); err != nil {
		return nil, err
	}
	return &crd, nil
}

func findGitRepoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Skipf("skipping TestCRDBackwardCompatibility: not in a git repository (%v)", err)
	}
	return strings.TrimSpace(string(out))
}

func resolveBaseRevision(t *testing.T, repoRoot string) string {
	t.Helper()
	for _, env := range []string{"COMPARISON_REF", "BASE_COMMIT"} {
		if ref := strings.TrimSpace(os.Getenv(env)); ref != "" && !strings.HasPrefix(ref, "-") {
			if gitRefExists(repoRoot, ref) {
				return mergeBaseOrRef(repoRoot, ref)
			}
		}
	}
	if baseBranch := strings.TrimSpace(os.Getenv("GITHUB_BASE_REF")); baseBranch != "" && !strings.HasPrefix(baseBranch, "-") {
		candidate := "origin/" + baseBranch
		if !gitRefExists(repoRoot, candidate) {
			_ = exec.Command("git", "-C", repoRoot, "fetch", "origin", baseBranch, "--depth=1", "--quiet").Run()
		}
		if gitRefExists(repoRoot, candidate) {
			return mergeBaseOrRef(repoRoot, candidate)
		}
	}
	for _, candidate := range []string{"upstream/master", "origin/master", "master", "origin/HEAD", "@{upstream}"} {
		if gitRefExists(repoRoot, candidate) {
			return mergeBaseOrRef(repoRoot, candidate)
		}
	}
	t.Skip("skipping TestCRDBackwardCompatibility: no git base revision found")
	return ""
}

func gitRefExists(repoRoot, ref string) bool {
	return exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", ref).Run() == nil
}

func mergeBaseOrRef(repoRoot, ref string) string {
	out, err := exec.Command("git", "-C", repoRoot, "merge-base", ref, "HEAD").Output()
	if err == nil {
		if mb := strings.TrimSpace(string(out)); mb != "" {
			return mb
		}
	}
	if out, err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", ref).Output(); err == nil {
		if sha := strings.TrimSpace(string(out)); sha != "" {
			return sha
		}
	}
	return ref
}

func changedCRDFiles(t *testing.T, repoRoot, baseRev string) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", repoRoot, "diff", "-z", "--name-only", baseRev, "--", "config/crds/resources").Output()
	if err != nil {
		t.Fatalf("git diff --name-only %s: %v", baseRev, err)
	}
	var files []string
	for _, part := range bytes.Split(out, []byte{0}) {
		if s := string(part); s != "" && strings.HasSuffix(s, ".yaml") {
			files = append(files, s)
		}
	}
	slices.Sort(files)
	return files
}

func gitShowFile(repoRoot, rev, relPath string) ([]byte, bool, error) {
	cmd := exec.Command("git", "-C", repoRoot, "show", fmt.Sprintf("%s:%s", rev, relPath))
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			stderr := string(exitErr.Stderr)
			if strings.Contains(stderr, "exists on disk, but not in") ||
				strings.Contains(stderr, "does not exist in") {
				return nil, true, nil
			}
		}
		return nil, false, err
	}
	return out, false, nil
}

func TestIsKindUntriaged(t *testing.T) {
	const (
		kind  = "FooResource"
		group = "foo.cnrm.cloud.google.com"
	)
	queueWithStatus := func(st judgement.Status) *judgement.Queue {
		return &judgement.Queue{
			Entries: []judgement.Entry{
				{
					Kind:   kind,
					Group:  group,
					Reason: judgement.ReasonUntriagedBulkGeneration,
					Status: st,
				},
			},
		}
	}

	for _, tc := range []struct {
		name      string
		baseQueue *judgement.Queue
		headQueue *judgement.Queue
		want      bool
	}{
		{
			name:      "pre-existing resource with no queue entry is not untriaged",
			baseQueue: nil,
			headQueue: nil,
			want:      false,
		},
		{
			name:      "untriaged at both base and head is exempt",
			baseQueue: queueWithStatus(judgement.StatusOpen),
			headQueue: queueWithStatus(judgement.StatusOpen),
			want:      true,
		},
		{
			name:      "triage PR transitioning open at base to resolved at head is exempt",
			baseQueue: queueWithStatus(judgement.StatusOpen),
			headQueue: queueWithStatus(judgement.StatusResolved),
			want:      true,
		},
		{
			name:      "already-triaged resource (resolved at base and head) is not exempt",
			baseQueue: queueWithStatus(judgement.StatusResolved),
			headQueue: queueWithStatus(judgement.StatusResolved),
			want:      false,
		},
		{
			name:      "already-triaged resource at base cannot be re-opened at head to bypass check",
			baseQueue: queueWithStatus(judgement.StatusResolved),
			headQueue: queueWithStatus(judgement.StatusOpen),
			want:      false,
		},
		{
			name:      "open at head with no prior base entry is exempt",
			baseQueue: nil,
			headQueue: queueWithStatus(judgement.StatusOpen),
			want:      true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isKindUntriaged(kind, group, tc.baseQueue, tc.headQueue); got != tc.want {
				t.Errorf("isKindUntriaged() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCompareCRDBackwardCompatibility(t *testing.T) {
	baseYAML := `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.foo.cnrm.cloud.google.com
spec:
  group: foo.cnrm.cloud.google.com
  names:
    kind: Foo
    plural: foos
  scope: Namespaced
  versions:
  - name: v1alpha1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            required:
            - existingReq
            properties:
              existingReq:
                type: string
              sharedConfig:
                type: object
                properties:
                  network:
                    type: string
                  outputOnlyField:
                    type: string
                  optionalField:
                    type: string
          status:
            type: object
            properties:
              observedGeneration:
                type: integer
`
	baseCRD, err := unmarshalCRD([]byte(baseYAML))
	if err != nil {
		t.Fatalf("unmarshal baseCRD: %v", err)
	}

	t.Run("compatible additions and relaxing required to optional", func(t *testing.T) {
		compatibleYAML := `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.foo.cnrm.cloud.google.com
spec:
  group: foo.cnrm.cloud.google.com
  names:
    kind: Foo
    plural: foos
  scope: Namespaced
  versions:
  - name: v1alpha1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            properties:
              existingReq:
                type: string
              newOptionalField:
                type: string
              newOptionalStruct:
                type: object
                required:
                - innerReq
                properties:
                  innerReq:
                    type: string
              sharedConfig:
                type: object
                properties:
                  network:
                    type: string
                  outputOnlyField:
                    type: string
                  optionalField:
                    type: string
          status:
            type: object
            properties:
              observedGeneration:
                type: integer
                format: int64
`
		newCRD, err := unmarshalCRD([]byte(compatibleYAML))
		if err != nil {
			t.Fatalf("unmarshal compatibleCRD: %v", err)
		}
		if diffs := compareCRDBackwardCompatibility(baseCRD, newCRD); len(diffs) != 0 {
			t.Errorf("expected no diffs for compatible CRD update, got: %v", diffs)
		}
	})

	t.Run("compatible widening of empty-object to json", func(t *testing.T) {
		oldY := `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.foo.cnrm.cloud.google.com
spec:
  group: foo.cnrm.cloud.google.com
  names:
    kind: Foo
    plural: foos
  scope: Namespaced
  versions:
  - name: v1alpha1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            properties:
              emptyField:
                type: object
`
		newY := `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.foo.cnrm.cloud.google.com
spec:
  group: foo.cnrm.cloud.google.com
  names:
    kind: Foo
    plural: foos
  scope: Namespaced
  versions:
  - name: v1alpha1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            properties:
              emptyField:
                type: object
                x-kubernetes-preserve-unknown-fields: true
`
		oldC, err := unmarshalCRD([]byte(oldY))
		if err != nil {
			t.Fatalf("unmarshal oldCRD: %v", err)
		}
		newC, err := unmarshalCRD([]byte(newY))
		if err != nil {
			t.Fatalf("unmarshal newCRD: %v", err)
		}
		if diffs := compareCRDBackwardCompatibility(oldC, newC); len(diffs) != 0 {
			t.Errorf("expected no diffs for empty-object to json widening, got: %v", diffs)
		}
	})

	t.Run("breaking changes on shared struct (field removed, replaced by ref, or made required)", func(t *testing.T) {
		breakingYAML := `
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: foos.foo.cnrm.cloud.google.com
spec:
  group: foo.cnrm.cloud.google.com
  names:
    kind: Foo
    plural: foos
  scope: Namespaced
  versions:
  - name: v1alpha1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            required:
            - existingReq
            properties:
              existingReq:
                type: string
              sharedConfig:
                type: object
                required:
                - optionalField
                properties:
                  networkRef:
                    type: object
                    properties:
                      external:
                        type: string
                  optionalField:
                    type: string
          status:
            type: object
            properties:
              observedGeneration:
                type: integer
`
		newCRD, err := unmarshalCRD([]byte(breakingYAML))
		if err != nil {
			t.Fatalf("unmarshal breakingCRD: %v", err)
		}
		diffs := compareCRDBackwardCompatibility(baseCRD, newCRD)
		want := []string{
			"[v1alpha1] field removed: spec.sharedConfig.network (was string)",
			"[v1alpha1] field removed: spec.sharedConfig.outputOnlyField (was string)",
			"[v1alpha1] field made required: spec.sharedConfig.optionalField",
		}
		if !slices.Equal(diffs, want) {
			t.Errorf("compareCRDBackwardCompatibility() diffs = %v, want %v", diffs, want)
		}
	})
}

func TestCheckCRDFileBackwardCompatibilityGitRepo(t *testing.T) {
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeRepoFile := func(relPath, content string) {
		t.Helper()
		full := filepath.Join(repo, relPath)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	crdForKind := func(kind, fieldName string) string {
		return fmt.Sprintf(`apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata:
  name: %ss.svc.cnrm.cloud.google.com
spec:
  group: svc.cnrm.cloud.google.com
  names:
    kind: %s
    plural: %ss
  scope: Namespaced
  versions:
  - name: v1alpha1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        type: object
        properties:
          spec:
            type: object
            properties:
              %s:
                type: string
`, strings.ToLower(kind), kind, strings.ToLower(kind), fieldName)
	}

	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test")

	const (
		untriagedCRDPath    = "config/crds/resources/untriaged.yaml"
		triagedCRDPath      = "config/crds/resources/triaged.yaml"
		preexistingCRDPath  = "config/crds/resources/preexisting.yaml"
		newCRDPath          = "config/crds/resources/brandnew.yaml"
		blockedAlphaCRDPath = "config/crds/resources/blockedalpha.yaml"
		blockedBetaCRDPath  = "config/crds/resources/blockedbeta.yaml"
		headBlockedCRDPath  = "config/crds/resources/headblocked.yaml"
		typesOnlyAlphaPath  = "config/crds/resources/typesonlyalpha.yaml"
		typesOnlyBetaPath   = "config/crds/resources/typesonlybeta.yaml"
		queuePath           = "apis/svc/judgement_queue.yaml"
	)

	writeRepoFile(untriagedCRDPath, crdForKind("SvcUntriaged", "rawNetwork"))
	writeRepoFile(triagedCRDPath, crdForKind("SvcTriaged", "sharedField"))
	writeRepoFile(preexistingCRDPath, crdForKind("SvcPreexisting", "sharedField"))
	writeRepoFile(blockedAlphaCRDPath, crdForKind("SvcBlockedAlpha", "oldField"))
	writeRepoFile(blockedBetaCRDPath, strings.ReplaceAll(crdForKind("SvcBlockedBeta", "oldField"), "name: v1alpha1", "name: v1beta1"))
	writeRepoFile(headBlockedCRDPath, crdForKind("SvcHeadBlocked", "oldField"))
	writeRepoFile(typesOnlyAlphaPath, crdForKind("SvcTypesOnly", "oldField"))
	writeRepoFile(typesOnlyBetaPath, strings.ReplaceAll(crdForKind("SvcTypesOnlyBeta", "oldField"), "name: v1alpha1", "name: v1beta1"))
	writeRepoFile(releaseBundleScriptPath, `BLOCKED_KINDS=(
    "SvcBlockedAlpha"
    "SvcBlockedBeta" # invalidly listed released kind
)
`)
	writeRepoFile(staticConfigPath, `package resourceconfig

import "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"

var ControllerConfigStatic = ResourcesControllerMap{
	{Group: "svc.cnrm.cloud.google.com", Kind: "SvcTriaged"}:      {},
	{Group: "svc.cnrm.cloud.google.com", Kind: "SvcPreexisting"}:  {},
	{Group: "svc.cnrm.cloud.google.com", Kind: "SvcBlockedAlpha"}: {},
	{Group: "svc.cnrm.cloud.google.com", Kind: "SvcBlockedBeta"}:  {},
	{Group: "svc.cnrm.cloud.google.com", Kind: "SvcHeadBlocked"}:  {},
}
`)
	writeRepoFile(queuePath, `entries:
- kind: SvcTriaged
  group: svc.cnrm.cloud.google.com
  reason: untriaged-bulk-generation
  status: resolved
  resolution: accepted
- kind: SvcUntriaged
  group: svc.cnrm.cloud.google.com
  reason: untriaged-bulk-generation
  status: open
`)
	runGit("add", ".")
	runGit("commit", "-m", "base commit")

	// Simulate a triage PR that resolves SvcUntriaged while mutating/deleting CRDs.
	writeRepoFile(untriagedCRDPath, crdForKind("SvcUntriaged", "networkRef"))
	writeRepoFile(triagedCRDPath, crdForKind("SvcTriaged", "renamedField"))
	writeRepoFile(preexistingCRDPath, crdForKind("SvcPreexisting", "renamedField"))
	writeRepoFile(newCRDPath, crdForKind("SvcBrandNew", "anyField"))
	writeRepoFile(queuePath, `entries:
- kind: SvcTriaged
  group: svc.cnrm.cloud.google.com
  reason: untriaged-bulk-generation
  status: resolved
  resolution: accepted
- kind: SvcUntriaged
  group: svc.cnrm.cloud.google.com
  reason: untriaged-bulk-generation
  status: resolved
  resolution: edited
  note: triaged in this PR
`)
	for _, p := range []string{blockedAlphaCRDPath, blockedBetaCRDPath, headBlockedCRDPath, typesOnlyAlphaPath, typesOnlyBetaPath} {
		if err := os.Remove(filepath.Join(repo, p)); err != nil {
			t.Fatal(err)
		}
	}
	writeRepoFile(releaseBundleScriptPath, `BLOCKED_KINDS=(
    "SvcBlockedAlpha"
    "SvcBlockedBeta"
    "SvcHeadBlocked"
)
`)

	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", untriagedCRDPath); got != "" {
		t.Errorf("untriaged Kind being triaged should allow breaking changes, got: %s", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", newCRDPath); got != "" {
		t.Errorf("brand-new CRD should be allowed, got: %s", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", blockedAlphaCRDPath); got != "" {
		t.Errorf("alpha-only Kind in base BLOCKED_KINDS should allow deletion/rename, got: %s", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", typesOnlyAlphaPath); got != "" {
		t.Errorf("alpha-only Kind absent from base static_config.go should allow deletion/rename, got: %s", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", blockedBetaCRDPath); !strings.Contains(got, "CRD file was deleted") {
		t.Errorf("non-alpha Kind should still reject deletion even if in BLOCKED_KINDS, got: %q", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", typesOnlyBetaPath); !strings.Contains(got, "CRD file was deleted") {
		t.Errorf("non-alpha Kind should still reject deletion even if absent from static_config.go, got: %q", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", headBlockedCRDPath); !strings.Contains(got, "CRD file was deleted") {
		t.Errorf("Kind added to BLOCKED_KINDS only in working tree should reject deletion, got: %q", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", triagedCRDPath); !strings.Contains(got, "field removed: spec.sharedField") {
		t.Errorf("already-triaged Kind should reject breaking changes, got: %q", got)
	}
	if got := checkCRDFileBackwardCompatibility(repo, "HEAD", preexistingCRDPath); !strings.Contains(got, "field removed: spec.sharedField") {
		t.Errorf("pre-existing Kind should reject breaking changes, got: %q", got)
	}
}

// TestHandWrittenProtoStructAnnotationsAndNaming verifies two invariants across
// hand-written Go files in apis/:
//  1. Every struct with +kcc:proto:field= annotations on its fields must carry
//     a +kcc:proto=, +kcc:spec:proto=, or +kcc:observedstate:proto= annotation
//     on the struct declaration so generate-mapper never silently skips it.
//  2. Every hand-written struct with +kcc:proto=<full.proto.Name> must have a
//     discoverable Go type name derived from the proto message name or enclosing
//     resource/parent struct name.
func TestHandWrittenProtoStructAnnotationsAndNaming(t *testing.T) {
	t.Parallel()
	violations, err := scanHandWrittenProtoStructs("../../apis")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range violations {
		t.Error(v)
	}
}

type parsedStructInfo struct {
	name            string
	protoAnnotation string
	annotationKind  string
	hasProtoField   bool
	line            int
}

func scanHandWrittenProtoStructs(apisDir string) ([]string, error) {
	var violations []string
	err := filepath.WalkDir(apisDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") ||
			strings.HasSuffix(name, "_test.go") ||
			strings.HasSuffix(name, "generated.go") ||
			strings.HasPrefix(name, "zz_generated") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relPath, err := filepath.Rel(apisDir, path)
		if err != nil {
			relPath = path
		}
		service := strings.Split(filepath.ToSlash(relPath), "/")[0]
		relPath = filepath.ToSlash(filepath.Join("apis", relPath))
		violations = append(violations, checkFileProtoStructs(relPath, service, string(data))...)
		return nil
	})
	slices.Sort(violations)
	return violations, err
}

// legacyMissingProtoStructAnnotations lists pre-existing structs in apis/ that
// have +kcc:proto:field annotations on their fields without a struct-level
// +kcc:*proto= annotation. Do not add new entries to this map; add the missing
// // +kcc:proto=<full.proto.Name> annotation to the struct instead.
var legacyMissingProtoStructAnnotations = map[string]bool{
	"apis/bigqueryreservation/v1beta1/bigqueryreservationreservation_types.go:AutoscaleSpec":                         true,
	"apis/bigqueryreservation/v1beta1/bigqueryreservationreservation_types.go:FailoverSpec":                          true,
	"apis/bigqueryreservation/v1beta1/bigqueryreservationreservation_types.go:FailoverObservedState":                 true,
	"apis/cloudsecuritycompliance/v1alpha1/cloudsecuritycomplianceframework_types.go:CloudControlGroup":              true,
	"apis/cloudsecuritycompliance/v1alpha1/cloudsecuritycomplianceframework_types.go:CloudControlGroupObservedState": true,
	"apis/compute/v1beta1/computereservation_types.go:ComputeReservationObservedState":                               true,
	"apis/compute/v1beta1/computesecuritypolicy_types.go:SecurityPolicyRecaptchaOptionsConfig":                       true,
	"apis/datacatalog/v1alpha1/datacatalogtagtemplate_types.go:DataCatalogTagTemplateObservedState":                  true,
	"apis/datalabeling/v1alpha1/datalabelinginstruction_types.go:InstructionCsvInstruction":                          true,
	"apis/datalabeling/v1alpha1/datalabelinginstruction_types.go:InstructionPdfInstruction":                          true,
	"apis/dataplex/v1alpha1/dataplextask_types.go:DataplexTaskObservedState":                                         true,
	"apis/memorystore/v1beta1/memorystoreinstance_types.go:AutomatedBackupConfig":                                    true,
	"apis/networksecurity/v1alpha1/networksecurityfirewallendpoint_types.go:FirewallEndpointEndpointSettings":        true,
	"apis/networksecurity/v1alpha1/networksecurityfirewallendpoint_types.go:FirewallEndpointAssociationReference":    true,
	"apis/privateca/v1beta1/privatecacapool_types.go:X509Extension":                                                  true,
	"apis/pubsub/v1beta1/pubsubtopic_types.go:MessageStoragePolicy":                                                  true,
	"apis/speech/v1alpha1/speechrecognizer_types.go:InlineCustomClass":                                               true,
	"apis/speech/v1alpha1/speechrecognizer_types.go:InlineCustomClassObservedState":                                  true,
	"apis/speech/v1beta1/speechrecognizer_types.go:InlineCustomClass":                                                true,
	"apis/speech/v1beta1/speechrecognizer_types.go:InlineCustomClassObservedState":                                   true,
	"apis/vertexai/v1beta1/vertexaidataset_types.go:DatasetEncryptionSpec":                                           true,
	"apis/workloadmanager/v1alpha1/workloadmanagerevaluation_types.go:ResourceFilter":                                true,
}

func checkFileProtoStructs(relPath, service, content string) []string {
	structs := parseFileStructs(content)
	fileKinds := collectFileKindStems(structs, service)
	fieldTypes := collectFileStructFieldTypes(content)

	var violations []string
	for _, s := range structs {
		if s.hasProtoField && s.protoAnnotation == "" && !isKRMStatusEnvelope(s.name) {
			if legacyMissingProtoStructAnnotations[relPath+":"+s.name] {
				continue
			}
			violations = append(violations, fmt.Sprintf(
				"%s:%d: struct %s has +kcc:proto:field annotations but is missing a // +kcc:proto= (or +kcc:spec:proto= / +kcc:observedstate:proto=) struct annotation",
				relPath, s.line, s.name))
			continue
		}
		if s.annotationKind == "proto" && !isDiscoverableProtoStructName(s.name, s.protoAnnotation, service, fileKinds, structs, fieldTypes) {
			violations = append(violations, fmt.Sprintf(
				"%s:%d: hand-written struct %s (+kcc:proto=%s) must include the proto message name or start with the resource Kind/field name",
				relPath, s.line, s.name, s.protoAnnotation))
		}
	}
	return violations
}

func isKRMStatusEnvelope(structName string) bool {
	return structName == "Status" || strings.HasSuffix(structName, "Status")
}

func collectFileKindStems(structs []parsedStructInfo, service string) []string {
	var stems []string
	lowerService := strings.ToLower(service)
	for _, s := range structs {
		kind, ok := strings.CutSuffix(s.name, "Spec")
		if !ok || kind == "" {
			continue
		}
		lowerKind := strings.ToLower(kind)
		stems = append(stems, lowerKind)
		if trimmed := strings.TrimPrefix(lowerKind, lowerService); trimmed != "" && trimmed != lowerKind {
			stems = append(stems, trimmed)
		}
	}
	return stems
}

func collectFileStructFieldTypes(content string) map[string]bool {
	out := make(map[string]bool)
	for _, raw := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "type ") {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) >= 2 {
			out[strings.ToLower(fields[0])] = true
		}
	}
	return out
}

func parseFileStructs(content string) []parsedStructInfo {
	lines := strings.Split(content, "\n")
	var out []parsedStructInfo
	var pendingProto, pendingKind string
	inStruct := -1
	braceDepth := 0

	for i, raw := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(raw)
		if inStruct >= 0 {
			if strings.HasPrefix(trimmed, "// +kcc:proto:field=") {
				out[inStruct].hasProtoField = true
			}
			if !strings.HasPrefix(trimmed, "//") {
				braceDepth += strings.Count(trimmed, "{") - strings.Count(trimmed, "}")
				if braceDepth <= 0 {
					inStruct = -1
					braceDepth = 0
				}
			}
			continue
		}

		if p, k, ok := parseKCCProtoStructComment(trimmed); ok {
			pendingProto = p
			pendingKind = k
			continue
		}
		if name, isStruct := parseStructDeclName(trimmed); isStruct {
			out = append(out, parsedStructInfo{
				name:            name,
				protoAnnotation: pendingProto,
				annotationKind:  pendingKind,
				line:            lineNum,
			})
			pendingProto = ""
			pendingKind = ""
			braceDepth = strings.Count(trimmed, "{") - strings.Count(trimmed, "}")
			if braceDepth > 0 {
				inStruct = len(out) - 1
			}
			continue
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "//") {
			pendingProto = ""
			pendingKind = ""
		}
	}
	return out
}

func parseKCCProtoStructComment(trimmed string) (protoMsg, kind string, ok bool) {
	for _, prefix := range []struct {
		tag  string
		kind string
	}{
		{"// +kcc:spec:proto=", "spec"},
		{"// +kcc:observedstate:proto=", "observedstate"},
		{"// +kcc:proto=", "proto"},
	} {
		if rest, found := strings.CutPrefix(trimmed, prefix.tag); found {
			msg := strings.TrimSpace(rest)
			if msg != "" {
				return msg, prefix.kind, true
			}
		}
	}
	return "", "", false
}

func parseStructDeclName(trimmed string) (string, bool) {
	rest, ok := strings.CutPrefix(trimmed, "type ")
	if !ok {
		return "", false
	}
	fields := strings.Fields(rest)
	if len(fields) < 2 || fields[1] != "struct" {
		return "", false
	}
	return fields[0], true
}

func isDiscoverableProtoStructName(
	typeName, protoFullName, service string,
	fileKinds []string,
	fileStructs []parsedStructInfo,
	fieldNames map[string]bool,
) bool {
	lowerName := strings.ToLower(strings.ReplaceAll(typeName, "_", ""))
	parts := strings.Split(protoFullName, ".")
	shortProto := strings.ToLower(parts[len(parts)-1])
	if shortProto != "" && (strings.Contains(lowerName, shortProto) || strings.Contains(shortProto, lowerName)) {
		return true
	}
	if len(parts) >= 2 {
		parentProto := strings.ToLower(parts[len(parts)-2])
		if parentProto != "" && strings.HasPrefix(lowerName, parentProto) {
			return true
		}
	}
	if len(fileKinds) == 0 {
		if lowerService := strings.ToLower(service); lowerService != "" && strings.HasPrefix(lowerName, strings.TrimSuffix(lowerService, "s")) {
			return true
		}
	}
	if fieldNames[lowerName] {
		return true
	}
	for _, kind := range fileKinds {
		if strings.HasPrefix(lowerName, kind) {
			return true
		}
	}
	for _, s := range fileStructs {
		if s.name != typeName && strings.HasPrefix(lowerName, strings.ToLower(strings.ReplaceAll(s.name, "_", ""))) {
			return true
		}
	}
	return false
}

func TestCheckFileProtoStructs(t *testing.T) {
	src := `package v1alpha1

// +kcc:spec:proto=google.cloud.foo.v1.Instance
type FooInstanceSpec struct {
	// +kcc:proto:field=google.cloud.foo.v1.Instance.network_config
	NetworkConfig *NetworkConfigWithRefs ` + "`json:\"networkConfig,omitempty\"`" + `
}

// +kcc:proto=google.cloud.foo.v1.NetworkConfig
type NetworkConfigWithRefs struct {
	// +kcc:proto:field=google.cloud.foo.v1.NetworkConfig.subnetwork
	SubnetworkRef *SubnetworkRef ` + "`json:\"subnetworkRef,omitempty\"`" + `
}

// +kcc:proto=google.cloud.foo.v1.DiskConfig
type DiskConfigSpec struct {
}

// +kcc:proto=google.cloud.foo.v1.LoggingConfig
type FooInstanceLogging struct {
}

type MissingStructAnnotation struct {
	// +kcc:proto:field=google.cloud.foo.v1.SecretConfig.key
	Key *string ` + "`json:\"key,omitempty\"`" + `
}

// +kcc:proto=google.cloud.foo.v1.EncryptionConfig
type CompletelyUnrelatedName struct {
}
`
	got := checkFileProtoStructs("apis/foo/v1alpha1/fooinstance_types.go", "foo", src)
	want := []string{
		"apis/foo/v1alpha1/fooinstance_types.go:23: struct MissingStructAnnotation has +kcc:proto:field annotations but is missing a // +kcc:proto= (or +kcc:spec:proto= / +kcc:observedstate:proto=) struct annotation",
		"apis/foo/v1alpha1/fooinstance_types.go:29: hand-written struct CompletelyUnrelatedName (+kcc:proto=google.cloud.foo.v1.EncryptionConfig) must include the proto message name or start with the resource Kind/field name",
	}
	if !slices.Equal(got, want) {
		t.Errorf("checkFileProtoStructs() = %v, want %v", got, want)
	}
}
