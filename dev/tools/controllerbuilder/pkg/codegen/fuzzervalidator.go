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

package codegen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/reflect/protoreflect"
)

// GoPackageIndex is an exported alias for goPackageIndex.
type GoPackageIndex = goPackageIndex

// FuzzerKRMLoader is an exported alias for fuzzerKRMLoader.
type FuzzerKRMLoader = fuzzerKRMLoader

// LoadGoPackageIndex loads and indexes mapper declarations in a direct controller directory.
func LoadGoPackageIndex(dir string) (*GoPackageIndex, error) {
	return loadGoPackageIndex(dir)
}

// NewFuzzerKRMLoader creates a loader for KRM packages.
func NewFuzzerKRMLoader(apiGoPackagePath, apiDirectory string) *FuzzerKRMLoader {
	return newFuzzerKRMLoader(apiGoPackagePath, apiDirectory)
}

// FuzzerCoverageConflict represents an implemented protobuf field that remains
// excluded from round-trip fuzz testing by an Unimplemented_NotYetTriaged declaration.
type FuzzerCoverageConflict struct {
	Kind      string
	Field     string // e.g. ".fleet.project"
	File      string // e.g. "containercluster_fuzzer.go"
	Line      int    // e.g. 148
	RawCall   string // e.g. `f.Unimplemented_NotYetTriaged(".fleet")`
	Exclusion string // e.g. ".fleet"
	IsParent  bool   // true if Exclusion != Field (parent-level exclusion)
}

func (c FuzzerCoverageConflict) Format() string {
	advice := "Remove the exclusion and enable round-trip coverage for the newly implemented field."
	if c.IsParent {
		advice = "Remove or narrow the parent-level exclusion and enable\nround-trip coverage for the newly implemented field."
	}
	return fmt.Sprintf(`%s: implemented protobuf field %q
is excluded from round-trip fuzz testing by:

  %s:%d
  %s

%s`, c.Kind, c.Field, filepath.Base(c.File), c.Line, c.RawCall, advice)
}

// FuzzerExclusion records a field exclusion declared in a fuzzer file.
type FuzzerExclusion struct {
	Method  string // e.g. "Unimplemented_NotYetTriaged"
	Path    string // e.g. ".fleet"
	File    string // file path
	Line    int    // 1-based line number
	RawCall string // source text of the call, e.g. `f.Unimplemented_NotYetTriaged(".fleet")`
}

// ParsedFuzzer holds declarations extracted from a fuzzer file.
type ParsedFuzzer struct {
	Kind           string
	ProtoMessage   string
	APIGroup       string
	APIVersion     string
	Exclusions     []FuzzerExclusion
	DeclaredFields []string
}

// pathCovers reports whether an exclusion path covers the given field path.
//
// Examples:
//   - pathCovers(".fleet", ".fleet.project") == true (parent covers child)
//   - pathCovers(".fleet", ".fleet") == true (exact match)
//   - pathCovers(".fleet", ".fleet_status") == false (different identifier)
//   - pathCovers(".rules", ".rules[].action") == true
//   - pathCovers(".rules[]", ".rules[].action") == true
//   - pathCovers(".rules[].action", ".rules[].action") == true
func pathCovers(exclusion, field string) bool {
	if exclusion == "" || field == "" {
		return false
	}
	if exclusion == field {
		return true
	}
	if strings.HasPrefix(field, exclusion+".") {
		return true
	}
	if strings.HasPrefix(field, exclusion+"[") {
		return true
	}
	return false
}

// ParseFuzzerSource parses a fuzzer Go source file to extract its declarations.
func ParseFuzzerSource(filename string, src []byte) (*ParsedFuzzer, error) {
	fset := token.NewFileSet()
	node, err := parser.ParseFile(fset, filename, src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parsing fuzzer file %q: %w", filename, err)
	}

	lines := strings.Split(string(src), "\n")
	getLine := func(pos token.Pos) (int, string) {
		position := fset.Position(pos)
		lineNum := position.Line
		lineText := ""
		if lineNum >= 1 && lineNum <= len(lines) {
			lineText = strings.TrimSpace(lines[lineNum-1])
		}
		return lineNum, lineText
	}

	parsed := &ParsedFuzzer{}

	// Extract annotations from comments
	for _, cg := range node.Comments {
		for _, c := range cg.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			text = strings.TrimSpace(text)
			switch {
			case strings.HasPrefix(text, "proto.message:"):
				parsed.ProtoMessage = strings.TrimSpace(strings.TrimPrefix(text, "proto.message:"))
			case strings.HasPrefix(text, "api.group:"):
				parsed.APIGroup = strings.TrimSpace(strings.TrimPrefix(text, "api.group:"))
			case strings.HasPrefix(text, "krm.group:"):
				parsed.APIGroup = strings.TrimSpace(strings.TrimPrefix(text, "krm.group:"))
			case strings.HasPrefix(text, "krm.version:"):
				parsed.APIVersion = strings.TrimSpace(strings.TrimPrefix(text, "krm.version:"))
			}
		}
	}

	// Map of string slice variables declared in the file (e.g. widgetPaths := []string{...})
	stringSlices := make(map[string][]string)
	for _, decl := range node.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}
			ident, isIdent := assign.Lhs[0].(*ast.Ident)
			comp, isComp := assign.Rhs[0].(*ast.CompositeLit)
			if isIdent && isComp {
				var items []string
				for _, elt := range comp.Elts {
					if lit, isLit := elt.(*ast.BasicLit); isLit && lit.Kind == token.STRING {
						if val, err := strconv.Unquote(lit.Value); err == nil {
							items = append(items, val)
						}
					}
				}
				if len(items) > 0 {
					stringSlices[ident.Name] = items
				}
			}
			return true
		})
	}

	// Helper to resolve an AST expression into string paths
	resolvePaths := func(expr ast.Expr, loopVars map[string]string) []string {
		switch e := expr.(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				if val, err := strconv.Unquote(e.Value); err == nil {
					return []string{val}
				}
			}
		case *ast.Ident:
			if val, ok := loopVars[e.Name]; ok {
				return []string{val}
			}
		case *ast.BinaryExpr:
			if e.Op == token.ADD {
				lefts := []string{""}
				if ident, isIdent := e.X.(*ast.Ident); isIdent {
					if val, ok := loopVars[ident.Name]; ok {
						lefts = []string{val}
					} else if slice, ok := stringSlices[ident.Name]; ok {
						lefts = slice
					}
				} else if lit, isLit := e.X.(*ast.BasicLit); isLit && lit.Kind == token.STRING {
					if val, err := strconv.Unquote(lit.Value); err == nil {
						lefts = []string{val}
					}
				}
				if rLit, isLit := e.Y.(*ast.BasicLit); isLit && rLit.Kind == token.STRING {
					if rVal, err := strconv.Unquote(rLit.Value); err == nil {
						var combined []string
						for _, l := range lefts {
							combined = append(combined, l+rVal)
						}
						return combined
					}
				}
			}
		}
		return nil
	}

	// Walk statements to find fuzzer calls and loop iterations
	for _, decl := range node.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}

		var inspectBlock func(stmts []ast.Stmt, loopVars map[string]string)
		inspectBlock = func(stmts []ast.Stmt, loopVars map[string]string) {
			for _, stmt := range stmts {
				switch s := stmt.(type) {
				case *ast.RangeStmt:
					// Check for range over a known string slice variable
					if xIdent, ok := s.X.(*ast.Ident); ok {
						if slice, exists := stringSlices[xIdent.Name]; exists {
							if valIdent, ok := s.Value.(*ast.Ident); ok {
								for _, item := range slice {
									newVars := make(map[string]string)
									for k, v := range loopVars {
										newVars[k] = v
									}
									newVars[valIdent.Name] = item
									if s.Body != nil {
										inspectBlock(s.Body.List, newVars)
									}
								}
								continue
							}
						}
					}
					if s.Body != nil {
						inspectBlock(s.Body.List, loopVars)
					}
				case *ast.BlockStmt:
					inspectBlock(s.List, loopVars)
				case *ast.ExprStmt:
					call, isCall := s.X.(*ast.CallExpr)
					if !isCall {
						continue
					}
					sel, isSel := call.Fun.(*ast.SelectorExpr)
					if !isSel {
						continue
					}
					method := sel.Sel.Name
					lineNum, lineText := getLine(call.Pos())

					switch method {
					case "Unimplemented_NotYetTriaged":
						if len(call.Args) >= 1 {
							paths := resolvePaths(call.Args[0], loopVars)
							for _, p := range paths {
								parsed.Exclusions = append(parsed.Exclusions, FuzzerExclusion{
									Method:  method,
									Path:    p,
									File:    filename,
									Line:    lineNum,
									RawCall: lineText,
								})
							}
						}
					case "SpecField", "StatusField":
						if len(call.Args) >= 1 {
							paths := resolvePaths(call.Args[0], loopVars)
							parsed.DeclaredFields = append(parsed.DeclaredFields, paths...)
						}
					}
				case *ast.AssignStmt:
					// Look for call to NewKRMTypedFuzzer or NewKRMTypedSpecFuzzer
					for _, rhs := range s.Rhs {
						call, ok := rhs.(*ast.CallExpr)
						if !ok {
							continue
						}
						sel, ok := call.Fun.(*ast.SelectorExpr)
						if !ok {
							continue
						}
						if sel.Sel.Name == "NewKRMTypedFuzzer" || sel.Sel.Name == "NewKRMTypedSpecFuzzer" {
							if len(call.Args) >= 2 {
								if ident, ok := call.Args[1].(*ast.Ident); ok {
									name := ident.Name
									// e.g. ContainerClusterSpec_FromProto or FooSpec_v1alpha1_FromProto
									if idx := strings.Index(name, "Spec_"); idx > 0 {
										if parsed.Kind == "" {
											parsed.Kind = name[:idx]
										}
									}
								}
							}
						}
					}
				}
			}
		}

		inspectBlock(fn.Body.List, nil)
	}

	return parsed, nil
}

// ParseFuzzerFile parses a fuzzer file from disk.
func ParseFuzzerFile(filePath string) (*ParsedFuzzer, error) {
	b, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	return ParseFuzzerSource(filePath, b)
}

// FuzzerValidationInput specifies the input required to validate a resource's fuzzer exclusions.
type FuzzerValidationInput struct {
	Kind         string
	Version      string
	Message      protoreflect.MessageDescriptor
	Direct       *goPackageIndex
	KRM          *fuzzerKRMLoader
	FuzzerFile   string
	FuzzerSource []byte
}

// ValidateFuzzerExclusions detects inconsistencies between implemented mapper fields
// and Unimplemented_NotYetTriaged fuzzer exclusions.
func ValidateFuzzerExclusions(input FuzzerValidationInput) ([]FuzzerCoverageConflict, error) {
	var parsed *ParsedFuzzer
	var err error
	if len(input.FuzzerSource) > 0 {
		name := input.FuzzerFile
		if name == "" {
			name = strings.ToLower(input.Kind) + "_fuzzer.go"
		}
		parsed, err = ParseFuzzerSource(name, input.FuzzerSource)
	} else if input.FuzzerFile != "" {
		parsed, err = ParseFuzzerFile(input.FuzzerFile)
	} else {
		return nil, fmt.Errorf("either FuzzerFile or FuzzerSource must be provided")
	}
	if err != nil {
		return nil, err
	}

	kind := input.Kind
	if kind == "" {
		kind = parsed.Kind
	}
	if kind == "" && input.FuzzerFile != "" {
		base := filepath.Base(input.FuzzerFile)
		base = strings.TrimSuffix(base, ".generated.go")
		base = strings.TrimSuffix(base, ".go")
		base = strings.TrimSuffix(base, "_fuzzer")
		kind = base
	}

	// Collect all implemented fields
	implementedFields := make(map[string]bool)

	// 1. Implemented fields explicitly declared in the fuzzer itself
	for _, df := range parsed.DeclaredFields {
		implementedFields[df] = true
	}

	// 2. Implemented fields discovered by mapper analysis
	if input.Message != nil && input.Direct != nil && input.KRM != nil {
		protoType := protoNameForType(input.Message)
		spec, specSide, specErr := resolveSpecSideForValidation(input.Direct, input.KRM, protoType, input.Version, kind)
		if specErr == nil {
			statusSide := resolveStatusSideForValidation(input.Direct, input.KRM, protoType, input.Version, kind, spec, specSide)
			onPath := map[fuzzerPathKey]bool{{message: input.Message.FullName(), spec: specSide.goStruct, status: statusSide.goStruct}: true}
			nodes := buildFuzzerNodes("", input.Message, specSide, statusSide, 1, onPath)
			for _, path := range collectImplementedNodePaths(nodes) {
				implementedFields[path] = true
			}
		}
	}

	var conflicts []FuzzerCoverageConflict
	seenConflicts := make(map[string]bool)

	for _, ex := range parsed.Exclusions {
		if ex.Method != "Unimplemented_NotYetTriaged" {
			continue
		}

		for implField := range implementedFields {
			if pathCovers(ex.Path, implField) {
				key := fmt.Sprintf("%s|%s|%s|%d", implField, ex.Path, ex.File, ex.Line)
				if seenConflicts[key] {
					continue
				}
				seenConflicts[key] = true
				conflicts = append(conflicts, FuzzerCoverageConflict{
					Kind:      kind,
					Field:     implField,
					File:      ex.File,
					Line:      ex.Line,
					RawCall:   ex.RawCall,
					Exclusion: ex.Path,
					IsParent:  (ex.Path != implField),
				})
			}
		}
	}

	// Deterministic sorting
	sort.Slice(conflicts, func(i, j int) bool {
		if conflicts[i].Kind != conflicts[j].Kind {
			return conflicts[i].Kind < conflicts[j].Kind
		}
		if conflicts[i].Field != conflicts[j].Field {
			return conflicts[i].Field < conflicts[j].Field
		}
		if conflicts[i].File != conflicts[j].File {
			return conflicts[i].File < conflicts[j].File
		}
		return conflicts[i].Line < conflicts[j].Line
	})

	return conflicts, nil
}

func collectImplementedNodePaths(nodes []*fuzzerNode) []string {
	var paths []string
	for _, n := range nodes {
		if len(n.children) > 0 {
			if n.classes == fuzzerClassSpec || n.classes == fuzzerClassStatus {
				paths = append(paths, n.path)
				paths = append(paths, collectAllDescendantLeafPaths(n)...)
			} else {
				paths = append(paths, collectImplementedNodePaths(n.children)...)
			}
		} else {
			if n.spec.covered() || n.status.covered() {
				paths = append(paths, n.path)
			}
		}
	}
	return paths
}

func collectAllDescendantLeafPaths(n *fuzzerNode) []string {
	var leaves []string
	for _, child := range n.children {
		if len(child.children) > 0 {
			leaves = append(leaves, collectAllDescendantLeafPaths(child)...)
		} else {
			leaves = append(leaves, child.path)
		}
	}
	return leaves
}

func resolveSpecSideForValidation(direct *goPackageIndex, krm *fuzzerKRMLoader, protoType, version, kind string) (*fuzzerMapperPair, fuzzerSide, error) {
	spec, _ := direct.findMapperPair(protoType, version, kind+"Spec")
	if spec == nil {
		return nil, fuzzerSide{}, fmt.Errorf("no Spec mapper pair found")
	}
	krmPkg, err := krm.load(spec.KRMGoPackage)
	if err != nil {
		return nil, fuzzerSide{}, err
	}
	st := krmPkg.structs[spec.KRMType]
	if st == nil {
		return nil, fuzzerSide{}, fmt.Errorf("no KRM struct %s in %s", spec.KRMType, spec.KRMGoPackage)
	}
	side := fuzzerSide{
		coverage: fuzzerCoveredStruct,
		goStruct: st,
		pkg:      krmPkg,
		direct:   direct,
		version:  version,
		mapper:   direct.inspectMapperPair(spec),
		rootMsg:  true,
	}
	return spec, side, nil
}

func resolveStatusSideForValidation(direct *goPackageIndex, krm *fuzzerKRMLoader, protoType, version, kind string, spec *fuzzerMapperPair, specSide fuzzerSide) fuzzerSide {
	candidates := statusCandidateTypeNames(kind, spec.KRMType, specSide)
	var status *fuzzerMapperPair
	for _, name := range candidates {
		if p, _ := direct.findMapperPair(protoType, version, name); p != nil {
			status = p
			break
		}
	}
	if status == nil {
		return fuzzerSide{}
	}
	krmPkg, err := krm.load(status.KRMGoPackage)
	if err != nil {
		return fuzzerSide{}
	}
	st := krmPkg.structs[status.KRMType]
	if st == nil {
		return fuzzerSide{}
	}
	return fuzzerSide{
		coverage: fuzzerCoveredStruct,
		goStruct: st,
		pkg:      krmPkg,
		direct:   direct,
		version:  version,
		mapper:   direct.inspectMapperPair(status),
		rootMsg:  true,
	}
}

// ConflictExistedAtBase checks if a fuzzer conflict already existed at the base git ref.
func ConflictExistedAtBase(repoRoot, baseRev string, conflict FuzzerCoverageConflict) bool {
	// If baseRev is not a valid ref, we cannot determine base state; treat as not existing at base.
	if err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", baseRev).Run(); err != nil {
		return false
	}

	relFile := conflict.File
	if filepath.IsAbs(relFile) {
		if rel, err := filepath.Rel(repoRoot, relFile); err == nil {
			relFile = rel
		}
	}

	// 1. Check if the fuzzer file at baseRev contained the exclusion
	showCmd := exec.Command("git", "-C", repoRoot, "show", fmt.Sprintf("%s:%s", baseRev, filepath.ToSlash(relFile)))
	baseFuzzerContent, err := showCmd.Output()
	if err != nil {
		// Fuzzer file didn't exist at baseRev, so the exclusion is newly added.
		return false
	}

	parsedBase, err := ParseFuzzerSource(filepath.Base(relFile), baseFuzzerContent)
	if err != nil {
		return false
	}

	exclusionExistedAtBase := false
	for _, ex := range parsedBase.Exclusions {
		if ex.Method == "Unimplemented_NotYetTriaged" && ex.Path == conflict.Exclusion {
			exclusionExistedAtBase = true
			break
		}
	}
	if !exclusionExistedAtBase {
		// The exclusion was introduced or altered in this branch.
		return false
	}

	// 2. Check if git diff between baseRev and HEAD touched the implementation of this field.
	// We check if the added diff lines (+...) under direct controller and APIs touch the field name.
	fieldParts := strings.Split(strings.TrimPrefix(conflict.Field, "."), ".")
	leafField := fieldParts[len(fieldParts)-1]
	leafField = strings.TrimSuffix(leafField, "[]")

	// Collect keywords associated with this field: e.g. "fleet", "Fleet", "project", "Project"
	keywords := []string{leafField}
	if len(leafField) > 0 {
		keywords = append(keywords, strings.ToUpper(leafField[:1])+leafField[1:])
	}
	if len(fieldParts) > 1 {
		parent := strings.TrimSuffix(fieldParts[0], "[]")
		keywords = append(keywords, parent, strings.ToUpper(parent[:1])+parent[1:])
	}

	// Check git diff between baseRev and HEAD in direct and apis directories
	diffCmd := exec.Command("git", "-C", repoRoot, "diff", "-U0", baseRev, "HEAD", "--", filepath.Dir(relFile))
	diffOut, err := diffCmd.Output()
	if err == nil && len(diffOut) > 0 {
		// Look for lines added in diff (starting with +)
		for _, line := range strings.Split(string(diffOut), "\n") {
			if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
				for _, kw := range keywords {
					if strings.Contains(line, kw) {
						// The field or parent mapper implementation was added or modified in this PR!
						return false
					}
				}
			}
		}
	}

	// If neither the exclusion nor the field mapper was introduced in this branch,
	// the conflict pre-existed on base.
	return true
}

// FilterNewConflicts filters out conflicts that already existed at baseRev.
func FilterNewConflicts(repoRoot, baseRev string, conflicts []FuzzerCoverageConflict) []FuzzerCoverageConflict {
	if baseRev == "" {
		return conflicts
	}
	var newConflicts []FuzzerCoverageConflict
	for _, c := range conflicts {
		if !ConflictExistedAtBase(repoRoot, baseRev, c) {
			newConflicts = append(newConflicts, c)
		}
	}
	return newConflicts
}

// FormatConflicts formats a list of conflicts into human-readable, actionable error messages.
func FormatConflicts(conflicts []FuzzerCoverageConflict) string {
	var b bytes.Buffer
	for i, c := range conflicts {
		if i > 0 {
			b.WriteString("\n\n---\n\n")
		}
		b.WriteString(c.Format())
	}
	return b.String()
}
