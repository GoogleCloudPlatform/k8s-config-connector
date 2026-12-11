// Copyright 2024 Google LLC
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
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/annotations"
	"github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/gocode"
	protoapi "github.com/GoogleCloudPlatform/k8s-config-connector/dev/tools/controllerbuilder/pkg/protoapi"

	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"k8s.io/klog/v2"
)

type MapperGenerator struct {
	generatorBase
	goPathForMessage OutputFunc

	goPackages []*gocode.Package

	typePairs           []typePair
	precomputedMappings map[protoreflect.FullName][]*gocode.GoStruct

	generatedFileAnnotation *annotations.FileAnnotation

	multiversion bool

	importedPackages map[string]importedPackage

	includeSkippedOutput bool

	// emitPluralAcronyms matches KRM field names that case a plural acronym as
	// KRM conventions want. See resolveKRMFieldName.
	emitPluralAcronyms bool

	// emitMessageMaps writes the conversion loop for map<string, Message>
	// fields. See WithEmitMessageMaps.
	emitMessageMaps bool
}

type importedPackage struct {
	alias     string
	goPackage string
}

func NewMapperGenerator(goPathForMessage OutputFunc, outputBaseDir string, generatedFileAnnotation *annotations.FileAnnotation, multiversion bool) *MapperGenerator {
	g := &MapperGenerator{
		goPathForMessage:        goPathForMessage,
		precomputedMappings:     make(map[protoreflect.FullName][]*gocode.GoStruct),
		generatedFileAnnotation: generatedFileAnnotation,
		multiversion:            multiversion,
		importedPackages:        make(map[string]importedPackage),
	}
	g.generatorBase.init(outputBaseDir)
	return g
}

// WithIncludeSkippedOutput sets whether to output skipped mappers as commented-out code
func (g *MapperGenerator) WithIncludeSkippedOutput(includeSkippedOutput bool) *MapperGenerator {
	g.includeSkippedOutput = includeSkippedOutput
	return g
}

// WithEmitPluralAcronyms matches KRM field names that case a plural acronym as
// KRM conventions want, such as RelatedURIs for related_uris. Pass the value
// generate-types used for the same service.
func (g *MapperGenerator) WithEmitPluralAcronyms(emitPluralAcronyms bool) *MapperGenerator {
	g.emitPluralAcronyms = emitPluralAcronyms
	return g
}

// WithEmitMessageMaps writes the conversion loop for map<string, Message>
// fields instead of calling a "<Field>_FromProto" helper. It also applies to
// hand-written map fields, so pass the value generate-types used for the same
// service.
func (g *MapperGenerator) WithEmitMessageMaps(emitMessageMaps bool) *MapperGenerator {
	g.emitMessageMaps = emitMessageMaps
	return g
}

func (v *MapperGenerator) AddGoImportAlias(goPackage string, alias string) string {
	if existing, ok := v.importedPackages[goPackage]; ok && existing.alias != "" {
		return existing.alias
	}
	if alias != "" && v.isAliasUsedByOtherPackage(alias, goPackage) {
		alias = v.defaultProtoImportAlias(goPackage)
	}
	v.importedPackages[goPackage] = importedPackage{
		alias:     alias,
		goPackage: goPackage,
	}
	return alias
}

func (v *MapperGenerator) isAliasUsedByOtherPackage(alias, goPackage string) bool {
	if alias == "" {
		return false
	}
	for pkg, imp := range v.importedPackages {
		if pkg == goPackage {
			continue
		}
		effectiveAlias := imp.alias
		if effectiveAlias == "" {
			effectiveAlias = lastComponent(pkg)
		}
		if effectiveAlias == alias {
			return true
		}
	}
	return false
}

// LoadExistingImports pre-populates importedPackages from an existing mapper.generated.go
// file on disk so sequential generate-mapper runs preserve existing import aliases (such as "pb")
// and assign non-colliding aliases to new proto or KRM packages.
func (v *MapperGenerator) LoadExistingImports(goPackage string) {
	k := generatedFileKey{
		GoPackage: goPackage,
		FileName:  "mapper.generated.go",
	}
	out := &generatedFile{key: k, baseDir: v.outputBaseDir}
	p := filepath.Join(out.OutputDir(), k.FileName)
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return
	}
	if v.generatedFileAnnotation != nil {
		if anns, err := annotations.FindFileAnnotations(b, []string{"+generated:"}); err == nil && len(anns) > 0 {
			eg := anns[0].Attributes["krm.group"]
			cg := v.generatedFileAnnotation.Attributes["krm.group"]
			if len(eg) > 0 && len(cg) > 0 && eg[0] != cg[0] {
				return
			}
		}
	}
	fset := token.NewFileSet()
	astFile, err := parser.ParseFile(fset, p, b, parser.ParseComments)
	if err != nil {
		return
	}
	hasFuncDecls := false
	hasVersionedFuncs := false
	for _, decl := range astFile.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil {
			continue
		}
		hasFuncDecls = true
		for _, suffix := range []string{"_FromProto", "_ToProto"} {
			if base, ok := strings.CutSuffix(fn.Name.Name, suffix); ok {
				if idx := strings.LastIndex(base, "_"); idx > 0 {
					ver := base[idx+1:]
					if strings.HasPrefix(ver, "v1") || strings.HasPrefix(ver, "v2") {
						hasVersionedFuncs = true
					}
				}
			}
		}
	}
	if hasFuncDecls && hasVersionedFuncs != v.multiversion {
		return
	}
	for _, imp := range astFile.Imports {
		if imp.Path == nil {
			continue
		}
		pkg, err := strconv.Unquote(imp.Path.Value)
		if err != nil || pkg == "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct" {
			continue
		}
		alias := ""
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		v.importedPackages[pkg] = importedPackage{
			alias:     alias,
			goPackage: pkg,
		}
	}
}

type OutputFunc func(msg protoreflect.MessageDescriptor) (goPath string, shouldWrite bool)

func (v *MapperGenerator) VisitGoCode(goPackage string, basePath string) error {
	packages, err := gocode.LoadPackageTree(goPackage, basePath)
	if err != nil {
		return fmt.Errorf("inspecting go code: %w", err)
	}

	for _, pkg := range packages {
		// annotation := pkg.GetAnnotation("+kcc:proto")
		// klog.Infof("got package %v for proto %v", pkg.SourceDir, pkg.Comments)
		// if annotation != "" {
		// 	klog.Infof("got package %v for proto %v", pkg.SourceDir, annotation)
		v.goPackages = append(v.goPackages, pkg)
		// v.goPackages[annotation] = pkg
		// }

		// Populate the precomputedMappings
		for _, s := range pkg.Structs {
			if len(s.Comments) != 0 {
				for _, c := range s.Comments {
					for _, line := range strings.Split(c, "\n") {
						line = strings.TrimSpace(line)
						if proto, ok := GetProtoMessageFromAnnotation(line); ok {
							protoName := protoreflect.FullName(proto)
							v.precomputedMappings[protoName] = append(v.precomputedMappings[protoName], s)
						}
					}
				}
			}
		}
	}

	return nil
}

func (v *MapperGenerator) VisitProto(api *protoapi.Proto) error {
	sortedFiles := api.SortedFiles()
	for _, f := range sortedFiles {
		v.visitFile(f)
	}
	return nil
}

func (g *MapperGenerator) visitFile(f protoreflect.FileDescriptor) {
	for _, msg := range sortIntoMessageSlice(f.Messages()) {
		g.visitMessage(msg)
	}
}

func (v *MapperGenerator) findKRMStructsForProto(msg protoreflect.MessageDescriptor) []*gocode.GoStruct {
	// Use precomputed mappings
	matches, found := v.precomputedMappings[msg.FullName()]
	if !found {
		klog.V(2).Infof("did not find mapping for %q", msg.FullName())
		return nil
	}

	var krmGroup string
	if v.generatedFileAnnotation != nil {
		if groups := v.generatedFileAnnotation.Attributes["krm.group"]; len(groups) > 0 {
			krmGroup = groups[0]
		}
	}

	if krmGroup != "" {
		groupName := strings.TrimSuffix(krmGroup, ".cnrm.cloud.google.com")
		expectedPackagePrefix := "github.com/GoogleCloudPlatform/k8s-config-connector/apis/" + groupName + "/"
		var filtered []*gocode.GoStruct
		for _, match := range matches {
			if strings.HasPrefix(match.GoPackage, expectedPackagePrefix) {
				filtered = append(filtered, match)
			}
		}
		return filtered
	}

	return matches
}

func (v *MapperGenerator) visitMessage(msg protoreflect.MessageDescriptor) {
	// Always recurse into nested messages, even if this message is skipped below
	// (e.g. a *Request message, or one with no KRM type). Resources may reuse
	// nested messages such as SearchRequest.DynamicFacetSpec that do have
	// +kcc:proto KRM structs and therefore need mappers.
	// Visiting order does not matter: GenerateMappers sorts typePairs.
	for _, nested := range sortIntoMessageSlice(msg.Messages()) {
		v.visitMessage(nested)
	}

	if _, shouldWrite := v.goPathForMessage(msg); !shouldWrite {
		return
	}
	goTypes := v.findKRMStructsForProto(msg)
	if len(goTypes) == 0 {
		klog.V(2).Infof("no go types found for proto %v", msg.FullName())
		return
	}
	parentFile := msg.ParentFile()
	protoGoPackage := GoPackageForProto(parentFile)

	for _, goType := range goTypes {
		v.typePairs = append(v.typePairs, typePair{
			ProtoPackage:   msg.ParentFile().Package(),
			ProtoGoPackage: protoGoPackage,
			KRMType:        goType,
			Proto:          msg,
		})
	}
}

type typePair struct {
	ProtoPackage   protoreflect.FullName
	ProtoGoPackage string
	KRMType        *gocode.GoStruct
	Proto          protoreflect.MessageDescriptor
}

func lastGoComponent(goPackage string) string {
	return filepath.Base(goPackage)
}

func (v *MapperGenerator) GenerateMappers(goImports map[string]string) error {
	sort.Slice(v.typePairs, func(i, j int) bool {
		if v.typePairs[i].KRMType.Name == v.typePairs[j].KRMType.Name {
			return v.typePairs[i].KRMType.GoPackage < v.typePairs[j].KRMType.GoPackage
		}
		return v.typePairs[i].KRMType.Name < v.typePairs[j].KRMType.Name
	})

	for alias, pkgName := range goImports {
		if existing, ok := v.importedPackages[pkgName]; ok && existing.alias != "" {
			continue
		}
		if alias != "" && v.isAliasUsedByOtherPackage(alias, pkgName) {
			continue
		}
		v.importedPackages[pkgName] = importedPackage{
			alias:     alias,
			goPackage: pkgName,
		}
	}

	for _, pair := range v.typePairs {
		goPackage, shouldVisit := v.goPathForMessage(pair.Proto)
		if !shouldVisit {
			continue
		}

		k := generatedFileKey{
			GoPackage: goPackage,
			FileName:  "mapper.generated.go",
		}
		out := v.getOutputFile(k)
		out.goPackage = lastGoComponent(goPackage)

		out.fileAnnotation = v.generatedFileAnnotation

		{
			out.addImport("refsv1beta1", "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1")
			out.addImport("", "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct")
		}

		v.writeMapFunctionsForPair(&out.body, out.OutputDir(), &pair)

		for _, importedPackage := range v.importedPackages {
			goPackage := importedPackage.goPackage
			out.addImport(importedPackage.alias, goPackage)
		}
	}

	return nil
}

func (v *MapperGenerator) writeMapFunctionsForPair(out io.Writer, srcDir string, pair *typePair) {
	klog.V(2).InfoS("writeMapFunctionsForPair", "pair.Proto.FullName", pair.Proto.FullName(), "pair.KRMType.Name", pair.KRMType.Name)
	msg := pair.Proto
	pbTypeName := protoNameForType(msg)
	pbTypeGoImport := v.goPackageForProto(msg.ParentFile())

	goType := pair.KRMType
	goTypeName := goType.Name

	goFields := make(map[string]*gocode.StructField)
	for _, f := range goType.Fields {
		goFields[f.Name] = f
	}

	krmImportName := v.getGoImportAlias(pair.KRMType.GoPackage)

	versionSpecifier := ""
	if v.multiversion {
		versionSpecifier = "_" + lastGoComponent(pair.KRMType.GoPackage)
	}

	funcName := goTypeName + versionSpecifier + "_FromProto"
	exists := v.findFuncDeclaration(funcName, srcDir, true) != nil
	if exists {
		klog.V(1).Infof("found existing non-generated mapping function %q, won't generate", funcName)
	}

	if !exists || v.includeSkippedOutput {
		if exists {
			fmt.Fprintf(out, "\n/* found existing non-generated mapping function %q, skipping\n", funcName)
		}
		fmt.Fprintf(out, "func %s(mapCtx *direct.MapContext, in *%s.%s) *%s.%s {\n", funcName, pbTypeGoImport, pbTypeName, krmImportName, goTypeName)
		fmt.Fprintf(out, "\tif in == nil {\n")
		fmt.Fprintf(out, "\t\treturn nil\n")
		fmt.Fprintf(out, "\t}\n")
		fmt.Fprintf(out, "\tout := &%s.%s{}\n", krmImportName, goTypeName)
		for i := 0; i < msg.Fields().Len(); i++ {
			protoField := msg.Fields().Get(i)
			protoFieldName := protoNameForField(protoField)
			protoAccessor := "Get" + protoFieldName + "()"

			krmFieldName := goFieldName(protoField)
			krmFieldName = resolveKRMFieldName(protoField, krmFieldName, goFields, v.emitPluralAcronyms)
			krmField := goFields[krmFieldName]
			if krmField == nil {
				// Support refs
				if krmFieldRef := goFields[krmFieldName+"Ref"]; krmFieldRef != nil {
					fmt.Fprintf(out, "\tif in.%s != \"\" {\n", protoAccessor)
					qualifiedTypeName := strings.TrimPrefix(krmFieldRef.Type, "*")
					tokens := strings.SplitN(qualifiedTypeName, ".", 2)
					if len(tokens) > 1 {
						alias := v.getGoImportAlias(krmFieldRef.GoPackage)
						qualifiedTypeName = alias + "." + tokens[1]
					} else if len(tokens) == 1 {
						// In same package
						alias := v.getGoImportAlias(pair.KRMType.GoPackage)
						qualifiedTypeName = alias + "." + tokens[0]
					}
					fmt.Fprintf(out, "\t\tout.%v = &%v{External: in.%v}\n", krmFieldRef.Name, qualifiedTypeName, protoAccessor)
					fmt.Fprintf(out, "\t}\n")
					continue
				}

				if krmFieldRefs := goFields[strings.TrimSuffix(krmFieldName, "s")+"Refs"]; krmFieldRefs != nil {
					isPointerSlice := strings.HasPrefix(krmFieldRefs.Type, "[]*")
					template := `
						if v := in.{protoAccessor}; len(v) != 0 {
							for i := range v {
								out.{KRMField} = append(out.{KRMField}, &{RefType}{External: v[i]})
							}
						}
					`
					if !isPointerSlice {
						template = `
						if v := in.{protoAccessor}; len(v) != 0 {
							for i := range v {
								out.{KRMField} = append(out.{KRMField}, {RefType}{External: v[i]})
							}
						}
					`
					}

					qualifiedTypeName := krmFieldRefs.Type
					qualifiedTypeName = strings.TrimPrefix(qualifiedTypeName, "[]")
					qualifiedTypeName = strings.TrimPrefix(qualifiedTypeName, "*")
					tokens := strings.SplitN(qualifiedTypeName, ".", 2)
					if len(tokens) > 1 {
						alias := v.getGoImportAlias(krmFieldRefs.GoPackage)
						klog.V(2).Infof("getGoImportAlias(%q) => %q", krmFieldRefs.GoPackage, alias)
						qualifiedTypeName = alias + "." + tokens[1]
					} else if len(tokens) == 1 {
						// In same package
						alias := v.getGoImportAlias(pair.KRMType.GoPackage)
						qualifiedTypeName = alias + "." + tokens[0]
					}

					s := template
					s = strings.ReplaceAll(s, "{protoAccessor}", protoAccessor)
					s = strings.ReplaceAll(s, "{KRMField}", krmFieldRefs.Name)
					s = strings.ReplaceAll(s, "{RefType}", qualifiedTypeName)

					fmt.Fprintf(out, "%s\n", s)

					continue
				}

				if !v.fieldExistInCounterpartStruct(goType, krmFieldName) && !v.fieldExistInCounterpartStruct(goType, krmFieldName+"Ref") { // special handling for Spec and ObservedState structs which map to the same proto message.
					fmt.Fprintf(out, "\t// MISSING: %s\n", krmFieldName)
					for k := range goFields {
						if strings.EqualFold(k, krmFieldName) {
							fmt.Fprintf(out, "\t// (near miss): %q vs %q\n", krmFieldName, k)
						}
					}
				}
				continue
			}

			isKRMFieldSlice := strings.HasPrefix(krmField.Type, "[]") && krmField.Type != "[]byte"
			isProtoFieldSlice := protoField.Cardinality() == protoreflect.Repeated
			if isProtoFieldSlice && !isKRMFieldSlice && !protoField.IsMap() { // proto slice -> krm single
				var fromProtoElemFunc string
				switch protoField.Kind() {
				case protoreflect.MessageKind:
					krmElemTypeName := strings.TrimPrefix(krmField.Type, "*")
					fromProtoElemFunc = krmElemTypeName + versionSpecifier + "_FromProto"
					if _, ok := protoMessagesNotMappedToGoStruct[string(protoField.Message().FullName())]; ok {
						fromProtoElemFunc = krmFromProtoFunctionName(protoField, krmField.Name)
					}
				case protoreflect.EnumKind:
					fromProtoElemFunc = "direct. "
				}

				fmt.Fprintf(out, "\tif len(in.%s) > 0 {\n", protoAccessor)
				if fromProtoElemFunc != "" {
					fmt.Fprintf(out, "\t\tout.%s = %s(mapCtx, in.%s[0])\n", krmFieldName, fromProtoElemFunc, protoAccessor)
				} else {
					if protoField.Kind() == protoreflect.BytesKind {
						fmt.Fprintf(out, "\t\tout.%s = in.%s[0]\n", krmFieldName, protoAccessor)
					} else {
						fmt.Fprintf(out, "\t\tout.%s = direct.LazyPtr(in.%s[0])\n", krmFieldName, protoAccessor)
					}
				}
				fmt.Fprintf(out, "\t}\n")
				continue
			}

			if !isProtoFieldSlice && isKRMFieldSlice { // proto single -> krm slice
				krmSliceElemType := strings.TrimPrefix(krmField.Type, "[]")

				switch protoField.Kind() {
				case protoreflect.MessageKind:
					krmElemTypeName := strings.TrimPrefix(krmSliceElemType, "*")
					functionName := krmElemTypeName + versionSpecifier + "_FromProto"
					if _, ok := protoMessagesNotMappedToGoStruct[string(protoField.Message().FullName())]; ok {
						functionName = krmFromProtoFunctionName(protoField, krmField.Name)
					}
					fmt.Fprintf(out, "\tif v := in.%s; v != nil {\n", protoAccessor)
					if strings.HasPrefix(krmSliceElemType, "*") {
						fmt.Fprintf(out, "\t\tout.%s = []*%s.%s{%s(mapCtx, v)}\n", krmFieldName, krmImportName, strings.TrimPrefix(krmSliceElemType, "*"), functionName)
					} else {
						fmt.Fprintf(out, "\t\tout.%s = []%s.%s{%s(mapCtx, v)}\n", krmFieldName, krmImportName, krmSliceElemType, functionName)
					}
					fmt.Fprintf(out, "\t}\n")

				case protoreflect.EnumKind:
					functionName := "direct.Enum_FromProto"
					fmt.Fprintf(out, "\tout.%s = []%s.%s{%s(mapCtx, in.%s)}\n", krmFieldName, krmImportName, krmSliceElemType, functionName, protoAccessor)

				case protoreflect.StringKind,
					protoreflect.FloatKind,
					protoreflect.DoubleKind,
					protoreflect.BoolKind,
					protoreflect.Int64Kind,
					protoreflect.Sint64Kind,
					protoreflect.Sfixed64Kind,
					protoreflect.Int32Kind,
					protoreflect.Sint32Kind,
					protoreflect.Sfixed32Kind,
					protoreflect.Uint32Kind,
					protoreflect.Fixed32Kind,
					protoreflect.Uint64Kind,
					protoreflect.Fixed64Kind,
					protoreflect.BytesKind:
					if protoIsPointerInGo(protoField) {
						fmt.Fprintf(out, "\tif v := in.%s; v != nil {\n", protoFieldName)
						fmt.Fprintf(out, "\t\tout.%s = []%s.%s{v}\n", krmFieldName, krmImportName, krmSliceElemType)
						fmt.Fprintf(out, "\t}\n")
					} else {
						fmt.Fprintf(out, "\tout.%s = []%s.%s{direct.LazyPtr(in.%s)}\n", krmFieldName, krmImportName, krmSliceElemType, protoAccessor)
					}

				default:
					klog.Fatalf("unhandled kind %q for field %v", protoField.Kind(), protoField)
				}
				continue
			}

			if protoField.Cardinality() == protoreflect.Repeated {
				useSliceFromProtoFunction := ""
				useCustomMethod := ""

				switch protoField.Kind() {
				case protoreflect.MessageKind:
					krmElemTypeName := krmField.Type
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "*")
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "[]")

					functionName := krmElemTypeName + versionSpecifier + "_FromProto"
					useSliceFromProtoFunction = functionName
				case protoreflect.StringKind:
					if krmField.Type != "[]string" {
						useCustomMethod = fmt.Sprintf("%s_%s_FromProto", goTypeName, protoFieldName)
					}
				case protoreflect.EnumKind:
					krmElemTypeName := krmField.Type
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "*")
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "[]")

					useCustomMethod = "direct.EnumSlice_FromProto"

				case
					protoreflect.FloatKind,
					protoreflect.DoubleKind,
					protoreflect.BoolKind,
					protoreflect.Int64Kind,
					protoreflect.Sint64Kind,
					protoreflect.Sfixed64Kind,
					protoreflect.Int32Kind,
					protoreflect.Sint32Kind,
					protoreflect.Sfixed32Kind,
					protoreflect.Uint32Kind,
					protoreflect.Fixed32Kind,
					protoreflect.Uint64Kind,
					protoreflect.Fixed64Kind,
					protoreflect.BytesKind:
					useSliceFromProtoFunction = ""
				default:
					klog.Fatalf("unhandled kind %q for repeated field %v", protoField.Kind(), protoField)
				}

				if protoField.IsMap() {
					entryMsg := protoField.Message()
					keyKind := entryMsg.Fields().ByName("key").Kind()
					valueKind := entryMsg.Fields().ByName("value").Kind()
					if keyKind == protoreflect.StringKind && valueKind == protoreflect.StringKind {
						useSliceFromProtoFunction = ""
					} else if keyKind == protoreflect.StringKind && valueKind == protoreflect.Int64Kind {
						useSliceFromProtoFunction = ""
					} else if fromProto, _, elemType, ok := mapValueConverters(protoField, krmField.Type, versionSpecifier); ok && v.emitMessageMaps && keyKind == protoreflect.StringKind {
						useSliceFromProtoFunction = ""
						useCustomMethod = ""
						krmValueGoType, krmValueIsPointer := krmMapValueType(elemType, krmField.Type, krmImportName)
						fmt.Fprintf(out, "\tif in.%s != nil {\n", protoFieldName)
						fmt.Fprintf(out, "\t\tout.%s = make(map[string]%s, len(in.%s))\n",
							krmFieldName, krmValueGoType, protoFieldName)
						fmt.Fprintf(out, "\t\tfor k, v := range in.%s {\n", protoFieldName)
						if krmValueIsPointer {
							fmt.Fprintf(out, "\t\t\tout.%s[k] = %s(mapCtx, v)\n", krmFieldName, fromProto)
							fmt.Fprintf(out, "\t\t}\n\t}\n")
						} else {
							fmt.Fprintf(out, "\t\t\tif c := %s(mapCtx, v); c != nil {\n", fromProto)
							fmt.Fprintf(out, "\t\t\t\tout.%s[k] = *c\n", krmFieldName)
							fmt.Fprintf(out, "\t\t\t}\n\t\t}\n\t}\n")
						}
						continue
					} else {
						useSliceFromProtoFunction = ""
						useCustomMethod = krmFieldName + "_FromProto"
					}
				}

				if useSliceFromProtoFunction != "" {
					klog.V(2).Infof("Slice_FromProto krmFieldName %v, protoFieldName %v",
						krmFieldName,
						protoFieldName,
					)
					fmt.Fprintf(out, "\tout.%s = direct.Slice_FromProto(mapCtx, in.%s, %s)\n",
						krmFieldName,
						protoFieldName,
						useSliceFromProtoFunction,
					)
				} else if useCustomMethod != "" {
					fmt.Fprintf(out, "\tout.%s = %s(mapCtx, in.%s)\n",
						krmFieldName,
						useCustomMethod,
						protoFieldName,
					)
				} else {
					fmt.Fprintf(out, "\tout.%s = in.%s\n",
						krmFieldName,
						protoFieldName,
					)
				}
				continue
			}

			switch protoField.Kind() {
			case protoreflect.MessageKind:
				krmTypeName := krmField.Type
				krmTypeName = strings.TrimPrefix(krmTypeName, "*")

				functionName := krmTypeName + versionSpecifier + "_FromProto"
				switch krmTypeName {
				case "string":
					functionName = string(msg.Name()) + "_" + krmFieldName + "_FromProto"
				case "map[string]string":
					functionName = "map_string_string_FromProto"
				}

				// special handling for proto messages that mapped to KRM string
				if _, ok := protoMessagesNotMappedToGoStruct[string(protoField.Message().FullName())]; ok {
					functionName = krmFromProtoFunctionName(protoField, krmField.Name)
				}

				if functionName == "direct.Struct_FromProto" && !strings.HasPrefix(krmField.Type, "*") {
					fmt.Fprintf(out, "\tif v := %s(mapCtx, in.%s); v != nil {\n", functionName, protoAccessor)
					fmt.Fprintf(out, "\t\tout.%s = *v\n", krmFieldName)
					fmt.Fprintf(out, "\t}\n")
				} else {
					fmt.Fprintf(out, "\tout.%s = %s(mapCtx, in.%s)\n",
						krmFieldName,
						functionName,
						protoAccessor,
					)
				}
			case protoreflect.EnumKind:
				functionName := "direct.Enum_FromProto"
				// Not needed if we use the accessor:
				// protoTypeName := "pb." + protoNameForEnum(protoField.Enum())
				// if protoIsPointerInGo(protoField) {
				// 	functionName = "EnumPtr_FromProto[" + protoTypeName + "]"
				// }
				fmt.Fprintf(out, "\tout.%s = %s(mapCtx, in.%s)\n",
					krmFieldName,
					functionName,
					protoAccessor,
				)
			case protoreflect.StringKind,
				protoreflect.FloatKind,
				protoreflect.DoubleKind,
				protoreflect.BoolKind,
				protoreflect.Int64Kind,
				protoreflect.Sint64Kind,
				protoreflect.Sfixed64Kind,
				protoreflect.Int32Kind,
				protoreflect.Sint32Kind,
				protoreflect.Sfixed32Kind,
				protoreflect.Uint32Kind,
				protoreflect.Fixed32Kind,
				protoreflect.Uint64Kind,
				protoreflect.Fixed64Kind,
				protoreflect.BytesKind:
				if protoIsPointerInGo(protoField) {
					fmt.Fprintf(out, "\tout.%s = in.%s\n",
						krmFieldName,
						protoFieldName,
					)
				} else if !strings.HasPrefix(krmField.Type, "*") {
					fmt.Fprintf(out, "\tout.%s = in.%s\n",
						krmFieldName,
						protoAccessor,
					)
				} else {
					fmt.Fprintf(out, "\tout.%s = direct.LazyPtr(in.%s)\n",
						krmFieldName,
						protoAccessor,
					)
				}

			default:
				klog.Fatalf("unhandled kind %q for field %v", protoField.Kind(), protoField)
			}
		}
		fmt.Fprintf(out, "\treturn out\n")
		fmt.Fprintf(out, "}\n")
		if exists {
			fmt.Fprintf(out, "*/\n")
		}
	}

	funcName = goTypeName + versionSpecifier + "_ToProto"
	exists = v.findFuncDeclaration(funcName, srcDir, true) != nil
	if exists {
		klog.V(1).Infof("found existing non-generated mapping function %q, won't generate", funcName)
	}

	if !exists || v.includeSkippedOutput {
		if exists {
			fmt.Fprintf(out, "\n/* found existing non-generated mapping function %q, skipping\n", funcName)
		}
		fmt.Fprintf(out, "func %s(mapCtx *direct.MapContext, in *%s.%s) *%s.%s {\n", funcName, krmImportName, goTypeName, pbTypeGoImport, pbTypeName)
		fmt.Fprintf(out, "\tif in == nil {\n")
		fmt.Fprintf(out, "\t\treturn nil\n")
		fmt.Fprintf(out, "\t}\n")
		fmt.Fprintf(out, "\tout := &%s.%s{}\n", pbTypeGoImport, pbTypeName)
		for i := 0; i < msg.Fields().Len(); i++ {
			protoField := msg.Fields().Get(i)
			protoFieldName := protoNameForField(protoField)
			protoFieldPackage := v.goPackageForProto(protoField.ParentFile())

			krmFieldName := goFieldName(protoField)
			krmFieldName = resolveKRMFieldName(protoField, krmFieldName, goFields, v.emitPluralAcronyms)
			krmField := goFields[krmFieldName]
			if krmField == nil {
				// Support refs
				if krmFieldRef := goFields[krmFieldName+"Ref"]; krmFieldRef != nil {
					fmt.Fprintf(out, "\tif in.%s != nil {\n", krmFieldRef.Name)
					oneof := protoField.ContainingOneof()
					if oneof != nil && !protoField.HasOptionalKeyword() {
						oneofFieldName := ToGoFieldName(oneof.Name())
						oneofTypeName := protoNameForOneOf(protoField)
						fmt.Fprintf(out, "\t\tout.%s = &%s.%s{%s: in.%s.External}\n",
							oneofFieldName,
							protoFieldPackage,
							oneofTypeName,
							protoFieldName,
							krmFieldRef.Name,
						)
					} else if usesPointersInProtoBinding(msg) {
						fmt.Fprintf(out, "\t\tout.%s = &in.%s.External\n", protoFieldName, krmFieldRef.Name)
					} else {
						fmt.Fprintf(out, "\t\tout.%s = in.%s.External\n", protoFieldName, krmFieldRef.Name)
					}
					fmt.Fprintf(out, "\t}\n")
					continue
				}

				if krmFieldRefs := goFields[strings.TrimSuffix(krmFieldName, "s")+"Refs"]; krmFieldRefs != nil {
					template := `
						if v := in.{KRMField}; len(v) != 0 {
							for i := range v {
								out.{protoFieldName} = append(out.{protoFieldName}, v[i].External)
							}
						}
						`

					s := template
					s = strings.ReplaceAll(s, "{protoFieldName}", protoFieldName)
					s = strings.ReplaceAll(s, "{KRMField}", krmFieldRefs.Name)

					fmt.Fprintf(out, "%s\n", s)

					continue
				}

				if !v.fieldExistInCounterpartStruct(goType, krmFieldName) && !v.fieldExistInCounterpartStruct(goType, krmFieldName+"Ref") { // special handling for spec and observedState structs which map to the same proto message.
					fmt.Fprintf(out, "\t// MISSING: %s\n", krmFieldName)
					for k := range goFields {
						if strings.EqualFold(k, krmFieldName) {
							fmt.Fprintf(out, "\t// (near miss): %q vs %q\n", krmFieldName, k)
						}
					}
				}
				continue
			}

			isKRMFieldSlice := strings.HasPrefix(krmField.Type, "[]") && krmField.Type != "[]byte"
			isProtoFieldSlice := protoField.Cardinality() == protoreflect.Repeated
			if !isProtoFieldSlice && isKRMFieldSlice { // proto single <- krm slice
				krmElemType := strings.TrimPrefix(krmField.Type, "[]")
				krmElemTypeName := strings.TrimPrefix(krmElemType, "*")

				fmt.Fprintf(out, "\tif len(in.%s) > 0 && in.%s[0] != nil {\n", krmFieldName, krmFieldName)

				switch protoField.Kind() {
				case protoreflect.MessageKind:
					functionName := krmElemTypeName + versionSpecifier + "_ToProto"
					if _, ok := protoMessagesNotMappedToGoStruct[string(protoField.Message().FullName())]; ok {
						functionName = krmToProtoFunctionName(protoField, krmField.Name)
					}
					fmt.Fprintf(out, "\t\tout.%s = %s(mapCtx, in.%s[0])\n", protoFieldName, functionName, krmFieldName)

				case protoreflect.EnumKind:
					protoTypeName := v.goPackageForProto(protoField.Enum().ParentFile()) + "." + protoNameForEnum(protoField.Enum())
					functionName := "direct.Enum_ToProto"
					if protoIsPointerInGo(protoField) {
						functionName = "direct.EnumPtr_ToProto"
					}
					fmt.Fprintf(out, "\t\tout.%s = %s[%s](mapCtx, *in.%s[0])\n", protoFieldName, functionName, protoTypeName, krmFieldName)

				case protoreflect.StringKind,
					protoreflect.FloatKind,
					protoreflect.DoubleKind,
					protoreflect.BoolKind,
					protoreflect.Int64Kind,
					protoreflect.Sint64Kind,
					protoreflect.Sfixed64Kind,
					protoreflect.Int32Kind,
					protoreflect.Sint32Kind,
					protoreflect.Sfixed32Kind,
					protoreflect.Uint32Kind,
					protoreflect.Fixed32Kind,
					protoreflect.Uint64Kind,
					protoreflect.Fixed64Kind,
					protoreflect.BytesKind:
					if protoIsPointerInGo(protoField) {
						fmt.Fprintf(out, "\t\tout.%s = in.%s[0]\n", protoFieldName, krmFieldName)
					} else {
						fmt.Fprintf(out, "\t\tout.%s = direct.ValueOf(in.%s[0])\n", protoFieldName, krmFieldName)
					}

				default:
					klog.Fatalf("unhandled kind %q for field %v", protoField.Kind(), protoField)
				}
				fmt.Fprintf(out, "\t}\n")
				continue
			}

			if isProtoFieldSlice && !isKRMFieldSlice && !protoField.IsMap() { // proto slice <- krm single
				var toProtoElemFunc string
				krmElemTypeName := strings.TrimPrefix(krmField.Type, "*")

				var protoSliceElemType string

				switch protoField.Kind() {
				case protoreflect.MessageKind:
					functionName := krmElemTypeName + versionSpecifier + "_ToProto"
					if _, ok := protoMessagesNotMappedToGoStruct[string(protoField.Message().FullName())]; ok {
						functionName = krmToProtoFunctionName(protoField, krmField.Name)
					}
					toProtoElemFunc = functionName
					protoSliceElemType = "*" + v.goPackageForProto(protoField.Message().ParentFile()) + "." + protoNameForType(protoField.Message())

				case protoreflect.EnumKind:
					protoTypeName := v.goPackageForProto(protoField.Enum().ParentFile()) + "." + protoNameForEnum(protoField.Enum())
					toProtoElemFunc = fmt.Sprintf("direct.Enum_ToProto[%s]", protoTypeName)
					protoSliceElemType = v.goPackageForProto(protoField.Message().ParentFile()) + "." + protoNameForEnum(protoField.Enum())

				default:
					protoSliceElemType = goTypeForProtoKind(protoField.Kind())
				}

				fmt.Fprintf(out, "\tif v := in.%s; v != nil {\n", krmFieldName)
				if toProtoElemFunc != "" {
					if protoField.Kind() == protoreflect.EnumKind {
						fmt.Fprintf(out, "\t\tout.%s = []%s{%s(mapCtx, *v)}\n", protoFieldName, protoSliceElemType, toProtoElemFunc)
					} else {
						fmt.Fprintf(out, "\t\tout.%s = []%s{%s(mapCtx, v)}\n", protoFieldName, protoSliceElemType, toProtoElemFunc)
					}
				} else {
					if protoField.Kind() == protoreflect.BytesKind {
						fmt.Fprintf(out, "\t\tout.%s = [][]byte{in.%s}\n", protoFieldName, krmFieldName)
					} else {
						fmt.Fprintf(out, "\t\tout.%s = []%s{direct.ValueOf(in.%s)}\n", protoFieldName, protoSliceElemType, krmFieldName)
					}
				}
				fmt.Fprintf(out, "\t}\n")
				continue
			}

			if protoField.Cardinality() == protoreflect.Repeated {
				useSliceToProtoFunction := ""
				useCustomMethod := ""

				switch protoField.Kind() {
				case protoreflect.MessageKind:
					krmElemTypeName := krmField.Type
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "*")
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "[]")

					functionName := krmElemTypeName + versionSpecifier + "_ToProto"
					useSliceToProtoFunction = functionName

				case protoreflect.StringKind:
					if krmField.Type != "[]string" {
						useCustomMethod = fmt.Sprintf("%s_%s_ToProto", goTypeName, protoFieldName)
					}

				case protoreflect.EnumKind:
					krmElemTypeName := krmField.Type
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "*")
					krmElemTypeName = strings.TrimPrefix(krmElemTypeName, "[]")

					protoTypeName := v.goPackageForProto(protoField.Enum().ParentFile()) + "." + protoNameForEnum(protoField.Enum())
					useCustomMethod = fmt.Sprintf("direct.EnumSlice_ToProto[%s]", protoTypeName)

				case protoreflect.FloatKind,
					protoreflect.DoubleKind,
					protoreflect.BoolKind,
					protoreflect.Int64Kind,
					protoreflect.Sint64Kind,
					protoreflect.Sfixed64Kind,
					protoreflect.Int32Kind,
					protoreflect.Sint32Kind,
					protoreflect.Sfixed32Kind,
					protoreflect.Uint32Kind,
					protoreflect.Fixed32Kind,
					protoreflect.Uint64Kind,
					protoreflect.Fixed64Kind,
					protoreflect.BytesKind:

					useSliceToProtoFunction = ""
				default:
					klog.Fatalf("unhandled kind %q for repeated field %v", protoField.Kind(), protoField)
				}

				if protoField.IsMap() {
					entryMsg := protoField.Message()
					keyKind := entryMsg.Fields().ByName("key").Kind()
					valueKind := entryMsg.Fields().ByName("value").Kind()
					if keyKind == protoreflect.StringKind && valueKind == protoreflect.StringKind {
						useSliceToProtoFunction = ""
					} else if keyKind == protoreflect.StringKind && valueKind == protoreflect.Int64Kind {
						useSliceToProtoFunction = ""
					} else if _, toProto, elemType, ok := mapValueConverters(protoField, krmField.Type, versionSpecifier); ok && v.emitMessageMaps && keyKind == protoreflect.StringKind {
						useSliceToProtoFunction = ""
						useCustomMethod = ""
						protoValueType := "pb." + protoNameForType(entryMsg.Fields().ByName("value").Message())
						fmt.Fprintf(out, "\tif in.%s != nil {\n", krmFieldName)
						fmt.Fprintf(out, "\t\tout.%s = make(map[string]*%s, len(in.%s))\n", protoFieldName, protoValueType, krmFieldName)
						fmt.Fprintf(out, "\t\tfor k, v := range in.%s {\n", krmFieldName)
						_, krmValueIsPointer := krmMapValueType(elemType, krmField.Type, krmImportName)
						valueArg := "&v"
						if krmValueIsPointer {
							valueArg = "v"
						}
						fmt.Fprintf(out, "\t\t\tout.%s[k] = %s(mapCtx, %s)\n", protoFieldName, toProto, valueArg)
						fmt.Fprintf(out, "\t\t}\n\t}\n")
						continue
					} else {
						useSliceToProtoFunction = ""
						useCustomMethod = krmFieldName + "_ToProto"
					}
				}

				if useSliceToProtoFunction != "" {
					fmt.Fprintf(out, "\tout.%s = direct.Slice_ToProto(mapCtx, in.%s, %s)\n",
						protoFieldName,
						krmFieldName,
						useSliceToProtoFunction,
					)
				} else if useCustomMethod != "" {
					fmt.Fprintf(out, "\tout.%s = %s(mapCtx, in.%s)\n",
						krmFieldName,
						useCustomMethod,
						krmFieldName,
					)
				} else {
					fmt.Fprintf(out, "\tout.%s = in.%s\n",
						protoFieldName,
						krmFieldName,
					)
				}
				continue
			}

			switch protoField.Kind() {
			case protoreflect.MessageKind:
				krmTypeName := krmField.Type
				krmTypeName = strings.TrimPrefix(krmTypeName, "*")

				functionName := krmTypeName + versionSpecifier + "_ToProto"
				switch krmTypeName {
				case "string":
					functionName = string(msg.Name()) + "_" + krmFieldName + "_ToProto"
				case "map[string]string":
					functionName = "map_string_string_ToProto"
				}

				// special handling for proto messages that mapped to KRM string
				if _, ok := protoMessagesNotMappedToGoStruct[string(protoField.Message().FullName())]; ok {
					functionName = krmToProtoFunctionName(protoField, krmField.Name)
				}

				oneof := protoField.ContainingOneof()
				if oneof != nil && !protoField.HasOptionalKeyword() {
					fmt.Fprintf(out, "\tif oneof := %s(mapCtx, in.%s); oneof != nil {\n",
						functionName,
						krmFieldName,
					)

					oneofFieldName := ToGoFieldName(oneof.Name())

					oneofTypeName := protoNameForOneOf(protoField)

					fmt.Fprintf(out, "\t\tout.%s = &%s.%s{%s: oneof}\n",
						oneofFieldName,
						protoFieldPackage,
						oneofTypeName,
						protoFieldName)
					fmt.Fprintf(out, "\t}\n")
					continue
				}
				valPrefix := ""
				if functionName == "direct.Struct_ToProto" && !strings.HasPrefix(krmField.Type, "*") {
					valPrefix = "&"
				}
				fmt.Fprintf(out, "\tout.%s = %s(mapCtx, %sin.%s)\n",
					protoFieldName,
					functionName,
					valPrefix,
					krmFieldName,
				)
			case protoreflect.EnumKind:
				protoTypeName := v.goPackageForProto(protoField.Enum().ParentFile()) + "." + protoNameForEnum(protoField.Enum())
				functionName := "direct.Enum_ToProto"
				if protoIsPointerInGo(protoField) {
					functionName = "direct.EnumPtr_ToProto"
				}

				oneof := protoField.ContainingOneof()
				if oneof != nil && !protoField.HasOptionalKeyword() {
					// These are very rare and irregular; just require a custom method
					functionName := fmt.Sprintf("%s_%s_ToProto", goTypeName, protoFieldName)

					fmt.Fprintf(out, "\tif oneof := %s(mapCtx, in.%s); oneof != nil {\n",
						functionName,
						krmFieldName,
					)

					oneofFieldName := ToGoFieldName(oneof.Name())

					fmt.Fprintf(out, "\t\tout.%s = oneof\n",
						oneofFieldName)
					fmt.Fprintf(out, "\t}\n")
					continue
				}

				fmt.Fprintf(out, "\tout.%s = %s[%s](mapCtx, in.%s)\n",
					protoFieldName,
					functionName,
					protoTypeName,
					krmFieldName,
				)
			case protoreflect.StringKind,
				protoreflect.FloatKind,
				protoreflect.DoubleKind,
				protoreflect.BoolKind,
				protoreflect.Int64Kind,
				protoreflect.Sint64Kind,
				protoreflect.Sfixed64Kind,
				protoreflect.Int32Kind,
				protoreflect.Sint32Kind,
				protoreflect.Sfixed32Kind,
				protoreflect.Uint32Kind,
				protoreflect.Fixed32Kind,
				protoreflect.Uint64Kind,
				protoreflect.Fixed64Kind,
				protoreflect.BytesKind:

				useCustomMethod := ""

				switch protoField.Kind() {
				case protoreflect.StringKind:
					if krmField.Type != "*string" {
						useCustomMethod = fmt.Sprintf("%s_%s_ToProto", goTypeName, protoFieldName)
					}
				}

				oneof := protoField.ContainingOneof()
				if protoField.HasOptionalKeyword() {
					fmt.Fprintf(out, "\tout.%s = in.%s\n",
						protoFieldName,
						krmFieldName,
					)
				} else if oneof != nil {
					functionName := fmt.Sprintf("%s_%s_ToProto", goTypeName, protoFieldName)
					fmt.Fprintf(out, "\tif oneof := %s(mapCtx, in.%s); oneof != nil {\n",
						functionName,
						krmFieldName,
					)

					oneofFieldName := ToGoFieldName(oneof.Name())

					fmt.Fprintf(out, "\t\tout.%s = oneof\n",
						oneofFieldName)
					fmt.Fprintf(out, "\t}\n")
				} else if useCustomMethod != "" {
					fmt.Fprintf(out, "\tout.%s = %s(mapCtx, in.%s)\n",
						krmFieldName,
						useCustomMethod,
						krmFieldName,
					)
				} else if protoField.Kind() == protoreflect.BytesKind {
					fmt.Fprintf(out, "\tout.%s = in.%s\n",
						protoFieldName,
						krmFieldName,
					)
				} else {
					fmt.Fprintf(out, "\tout.%s = direct.ValueOf(in.%s)\n",
						protoFieldName,
						krmFieldName,
					)
				}

			default:
				klog.Fatalf("unhandled kind %q for field %v", protoField.Kind(), protoField)
			}

		}
		fmt.Fprintf(out, "\treturn out\n")
		fmt.Fprintf(out, "}\n")
		if exists {
			fmt.Fprintf(out, "*/\n")
		}
	}

	// Generate ToProto helpers for oneof fields that are not messages
	for i := 0; i < msg.Fields().Len(); i++ {
		protoField := msg.Fields().Get(i)
		oneof := protoField.ContainingOneof()
		if oneof == nil || protoField.HasOptionalKeyword() || protoField.Kind() == protoreflect.MessageKind {
			continue
		}

		protoFieldName := protoNameForField(protoField)
		functionName := fmt.Sprintf("%s_%s_ToProto", goTypeName, protoFieldName)

		exists := v.findFuncDeclaration(functionName, srcDir, true) != nil
		if exists {
			klog.V(1).Infof("found existing non-generated mapping function %q, won't generate", functionName)
		}

		krmFieldName := goFieldName(protoField)
		krmFieldName = resolveKRMFieldName(protoField, krmFieldName, goFields, v.emitPluralAcronyms)
		krmField, ok := goFields[krmFieldName]
		if !ok {
			// This can happen if the field is not in the KRM struct (e.g. output-only).
			// We should not generate a helper if there is no corresponding KRM field.
			continue
		}

		if !exists || v.includeSkippedOutput {
			if exists {
				fmt.Fprintf(out, "\n/* found existing non-generated mapping function %q, skipping\n", functionName)
			}
			krmFieldType := krmField.Type

			oneofWrapperTypeName := v.goPackageForProto(protoField.ParentFile()) + "." + protoNameForOneOf(protoField)

			fmt.Fprintf(out, "func %s(mapCtx *direct.MapContext, in %s) *%s {\n", functionName, krmFieldType, oneofWrapperTypeName)
			fmt.Fprintf(out, "\tif in == nil {\n")
			fmt.Fprintf(out, "\t\treturn nil\n")
			fmt.Fprintf(out, "\t}\n")

			switch protoField.Kind() {
			case protoreflect.EnumKind:
				protoEnumTypeName := v.goPackageForProto(protoField.Enum().ParentFile()) + "." + protoNameForEnum(protoField.Enum())
				fmt.Fprintf(out, "\treturn &%s{%s: direct.Enum_ToProto[%s](mapCtx, in)}\n", oneofWrapperTypeName, protoFieldName, protoEnumTypeName)

			case protoreflect.BoolKind:
				fmt.Fprintf(out, "\treturn &%s{%s: *in}\n", oneofWrapperTypeName, protoFieldName)

			case protoreflect.StringKind,
				protoreflect.FloatKind,
				protoreflect.DoubleKind,
				protoreflect.Int64Kind,
				protoreflect.Sint64Kind,
				protoreflect.Sfixed64Kind,
				protoreflect.Int32Kind,
				protoreflect.Sint32Kind,
				protoreflect.Sfixed32Kind,
				protoreflect.Uint32Kind,
				protoreflect.Fixed32Kind,
				protoreflect.Uint64Kind,
				protoreflect.Fixed64Kind,
				protoreflect.BytesKind:

				fmt.Fprintf(out, "\treturn &%s{%s: *in}\n", oneofWrapperTypeName, protoFieldName)
			}
			fmt.Fprintf(out, "}\n")

			if exists {
				fmt.Fprintf(out, "*/\n")
			}
		}
	}
}

func protoNameForType(msg protoreflect.MessageDescriptor) string {
	fullName := string(msg.FullName())
	namespace := string(msg.ParentFile().Package())
	if namespace != "" {
		namespace = namespace + "."
	}
	fullName = strings.TrimPrefix(fullName, namespace)
	fullName = strings.ReplaceAll(fullName, ".", "_")
	return fullName
}

func protoNameForEnum(msg protoreflect.EnumDescriptor) string {
	fullName := string(msg.FullName())
	namespace := string(msg.ParentFile().Package())
	if namespace != "" {
		namespace = namespace + "."
	}
	fullName = strings.TrimPrefix(fullName, namespace)
	fullName = strings.ReplaceAll(fullName, ".", "_")
	return fullName
}

func protoNameForOneOf(field protoreflect.FieldDescriptor) string {
	msg := field.Parent().(protoreflect.MessageDescriptor)
	oneofKey := ToGoFieldName(field.Name())
	name := protoNameForType(msg) + "_" + oneofKey

	// Special case: check for a collision
	if field.Message() != nil {
		elemTypeName := protoNameForType(field.Message())
		if name == elemTypeName {
			name += "_"
		}
	}
	if field.Enum() != nil {
		elemTypeName := protoNameForEnum(field.Enum())
		if name == elemTypeName {
			name += "_"
		}
	}
	return name
}

func protoNameForField(protoField protoreflect.FieldDescriptor) string {
	return ToGoFieldName(protoField.Name())
}

func ToGoFieldName(name protoreflect.Name) string {
	tokens := strings.Split(string(name), "_")
	for i, token := range tokens {
		tokens[i] = strings.Title(token)
	}
	return strings.Join(tokens, "")
}

// protoIsPointerInGo returns if the field is going to be represented as a pointer in go.
// Most proto3 fields are not pointers, but a few are.
func protoIsPointerInGo(field protoreflect.FieldDescriptor) bool {
	switch field.Kind() {
	case protoreflect.EnumKind:
		if field.HasOptionalKeyword() {
			return true
		}
		return false

	case protoreflect.StringKind,
		protoreflect.FloatKind,
		protoreflect.DoubleKind,
		protoreflect.BoolKind,
		protoreflect.Int64Kind,
		protoreflect.Sint64Kind,
		protoreflect.Sfixed64Kind,
		protoreflect.Int32Kind,
		protoreflect.Sint32Kind,
		protoreflect.Sfixed32Kind,
		protoreflect.Uint32Kind,
		protoreflect.Fixed32Kind,
		protoreflect.Uint64Kind,
		protoreflect.Fixed64Kind,
		protoreflect.BytesKind:
		return field.HasOptionalKeyword()

	default:
		klog.Fatalf("protoIsPointerInGo not implemented for %v", field)
	}
	return false
}

func sortIntoMessageSlice(messages protoreflect.MessageDescriptors) []protoreflect.MessageDescriptor {
	var out []protoreflect.MessageDescriptor
	for i := 0; i < messages.Len(); i++ {
		m := messages.Get(i)
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].FullName() < out[j].FullName()
	})
	return out
}

// mapValueConverters returns the functions that convert a map's values from
// and to proto, and the Go type of those values. It reports false when the
// mapper should keep using the existing custom-method path instead.
//
// Before this, a map whose value is a message called a "<Field>_FromProto"
// helper that does not exist, so the generated mapper did not compile. A value
// whose message has a special-cased Go type uses that type's converter, and
// any other message uses the converter generated for its struct.
func mapValueConverters(protoField protoreflect.FieldDescriptor, krmFieldType, versionSpecifier string) (fromProto, toProto, elemType string, ok bool) {
	// Some hand-written types declare a proto map as a slice, such as
	// artifactregistry's Repository.cleanup_policies, which is a
	// []CleanupPolicy. A map loop does not compile against a slice, so those
	// keep the custom-method path.
	if !strings.HasPrefix(krmFieldType, "map[string]") {
		return "", "", "", false
	}
	entryMsg := protoField.Message()
	valueField := entryMsg.Fields().ByName("value")
	if valueField.Kind() != protoreflect.MessageKind {
		return "", "", "", false
	}
	valueMsg := valueField.Message()
	// A message in protoMessagesNotMappedToGoStruct has no generated struct.
	// Its values take the Go type the message maps to instead, such as string
	// for google.protobuf.Timestamp, and the converters the direct package
	// provides for that type.
	if goType, unmapped := protoMessagesNotMappedToGoStruct[string(valueMsg.FullName())]; unmapped {
		return krmFromProtoFunctionName(valueField, ""), krmToProtoFunctionName(valueField, ""), goType, true
	}
	// Generated converters carry the version suffix, as in
	// CommonUsageStats_v1alpha1_FromProto, and the non-map path appends it the
	// same way. The special-cased converters live in the direct package and
	// have no suffix.
	//
	// If the KRM field's value type is in this package, use its name, as
	// slices and single messages do. A struct with +required can hold
	// map[string]FooWithRequired for message Foo, and those values need
	// FooWithRequired's converters.
	name := GoNameForProtoMessage(valueMsg)
	if elem := strings.TrimPrefix(strings.TrimPrefix(krmFieldType, "map[string]"), "*"); elem != "" && !strings.Contains(elem, ".") && types.Universe.Lookup(elem) == nil {
		name = elem
	}
	return name + versionSpecifier + "_FromProto", name + versionSpecifier + "_ToProto", name, true
}

// krmMapValueType returns the Go type of a KRM map's values as written by the
// mapper package, along with whether the type is a pointer.
func krmMapValueType(elemType, krmFieldType, krmImportName string) (goType string, isPointer bool) {
	isPointer = strings.HasPrefix(strings.TrimPrefix(krmFieldType, "map[string]"), "*")
	elem := elemType
	if !strings.Contains(elem, ".") && types.Universe.Lookup(elem) == nil {
		elem = krmImportName + "." + elem
	}
	if isPointer {
		return "*" + elem, true
	}
	return elem, false
}

func krmFromProtoFunctionName(protoField protoreflect.FieldDescriptor, krmFieldName string) string {
	fullname := string(protoField.Message().FullName())
	switch fullname {
	case "google.protobuf.Timestamp":
		return "direct.StringTimestamp_FromProto"
	case "google.protobuf.Struct":
		return "direct.Struct_FromProto"
	case "google.protobuf.Duration":
		return "direct.StringDuration_FromProto"
	case "google.protobuf.Int64Value":
		return "direct.Int64Value_FromProto"
	case "google.protobuf.StringValue":
		return "direct.StringValue_FromProto"
	case "google.protobuf.BoolValue":
		return "direct.BoolValue_FromProto"
	case "google.protobuf.FloatValue":
		return "direct.FloatValue_FromProto"
	case "google.protobuf.DoubleValue":
		return "direct.DoubleValue_FromProto"
	case "google.protobuf.Int32Value":
		return "direct.Int32Value_FromProto"
	case "google.protobuf.UInt32Value":
		return "direct.UInt32Value_FromProto"
	case "google.protobuf.UInt64Value":
		return "direct.UInt64Value_FromProto"
	case "google.protobuf.BytesValue":
		return "direct.BytesValue_FromProto"
	case "google.rpc.Status":
		return "direct.Status_FromProto"
	}
	klog.Fatalf("unhandled case in krmFromProtoFunctionName for proto field %s", fullname)
	return ""
}

func krmToProtoFunctionName(protoField protoreflect.FieldDescriptor, krmFieldName string) string {
	fullname := string(protoField.Message().FullName())
	switch fullname {
	case "google.protobuf.Timestamp":
		return "direct.StringTimestamp_ToProto"
	case "google.protobuf.Struct":
		return "direct.Struct_ToProto"
	case "google.protobuf.Duration":
		return "direct.StringDuration_ToProto"
	case "google.protobuf.Int64Value":
		return "direct.Int64Value_ToProto"
	case "google.protobuf.StringValue":
		return "direct.StringValue_ToProto"
	case "google.protobuf.BoolValue":
		return "direct.BoolValue_ToProto"
	case "google.protobuf.FloatValue":
		return "direct.FloatValue_ToProto"
	case "google.protobuf.DoubleValue":
		return "direct.DoubleValue_ToProto"
	case "google.protobuf.Int32Value":
		return "direct.Int32Value_ToProto"
	case "google.protobuf.UInt32Value":
		return "direct.UInt32Value_ToProto"
	case "google.protobuf.UInt64Value":
		return "direct.UInt64Value_ToProto"
	case "google.protobuf.BytesValue":
		return "direct.BytesValue_ToProto"
	case "google.rpc.Status":
		return "direct.Status_ToProto"
	}
	klog.Fatalf("unhandled case in krmToProtoFunctionName for proto field %s", fullname)
	return ""
}

func (v *MapperGenerator) fieldExistInCounterpartStruct(goType *gocode.GoStruct, krmFieldName string) bool {
	counterpartTypeName := getCounterpartTypeName(goType.Name)
	if counterpartTypeName == "" {
		return false
	}

	for _, pair := range v.typePairs {
		if pair.KRMType.Name == counterpartTypeName {
			return fieldExistInStruct(pair.KRMType, krmFieldName)
		}
	}

	return false
}

func getCounterpartTypeName(goTypeName string) string {
	switch {
	case strings.HasSuffix(goTypeName, "Spec"):
		return strings.TrimSuffix(goTypeName, "Spec") + "ObservedState"
	case strings.HasSuffix(goTypeName, "ObservedState"):
		return strings.TrimSuffix(goTypeName, "ObservedState") + "Spec"
	default:
		return ""
	}
}

func fieldExistInStruct(goType *gocode.GoStruct, fieldName string) bool {
	for _, field := range goType.Fields {
		if field.Name == fieldName {
			return true
		}
	}
	return false
}

// getGoImportAlias generates an import alias for go package
func (o *MapperGenerator) getGoImportAlias(goPackage string) string {
	existing, found := o.importedPackages[goPackage]
	if found {
		return existing.alias
	}

	importAlias := lastComponent(goPackage)

	// Disambiguate in a way that preserves compatibility with the existing code
	if strings.Contains(goPackage, "k8s-config-connector/apis/refs/") {
		importAlias = "refs" + importAlias
	} else if strings.HasSuffix(goPackage, "k8s-config-connector/apis/refs") {
		// for _reference.go files under apis/refs and not apis/refs/v1beta1
		// do nothing, use `refs` as import alias
	} else if _, suffix, found := strings.Cut(goPackage, "k8s-config-connector/apis/"); found {
		tokens := strings.Split(suffix, "/")
		if len(tokens) == 2 {
			importAlias = "krm" + tokens[0] + tokens[1]
		} else {
			klog.Fatalf("cannot determine import alias for %s", goPackage)
		}
	}

	o.importedPackages[goPackage] = importedPackage{
		alias:     importAlias,
		goPackage: goPackage,
	}
	return importAlias
}

// GoPackageForProto returns the full go package import path for a proto message
// For the import alias, see goPackageForProto
func GoPackageForProto(parentFile protoreflect.FileDescriptor) string {
	fileOptions := parentFile.Options().(*descriptorpb.FileOptions)
	protoGoPackage := fileOptions.GetGoPackage()
	if ix := strings.Index(protoGoPackage, ";"); ix != -1 {
		protoGoPackage = protoGoPackage[:ix]
	}

	if strings.Contains(parentFile.Path(), "v1beta1/online_evaluator") || strings.Contains(parentFile.Path(), "v1beta1/evaluation_") {
		return "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/aiplatform/pb"
	}

	// Some exceptions in our proto mapping
	// TODO: Move to flag?  How many of these are there?
	switch protoGoPackage {
	case "cloud.google.com/go/networkconnectivity/apiv1/networkconnectivitypb":
		return "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	case "cloud.google.com/go/bigquery/apiv2/bigquerypb":
		return "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/bigquery/v2"
	case "cloud.google.com/go/sql/apiv1beta4/sqlpb":
		return "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gcpclients/generated/google/cloud/sql/v1beta4"
	case "cloud.google.com/go/numberregistry/apiv1alpha/numberregistrypb":
		return "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/cloudnumberregistry/pb"
	case "cloud.google.com/go/contentwarehouse/apiv1/contentwarehousepb":
		return "google.golang.org/genproto/googleapis/cloud/contentwarehouse/v1"
	case "cloud.google.com/go/connectors/apiv1/connectorspb":
		return "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/connectors/pb"
	case "google.golang.org/genproto/googleapis/devtools/testing/v1":
		return "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/testing/pb"
	}

	return protoGoPackage
}

// goPackageForProto returns the go package import alias for a proto message
func (o *MapperGenerator) goPackageForProto(parentFile protoreflect.FileDescriptor) string {
	protoGoPackage := GoPackageForProto(parentFile)
	existing, found := o.importedPackages[protoGoPackage]
	if found {
		return existing.alias
	}

	importAlias := o.defaultProtoImportAlias(protoGoPackage)
	return o.AddGoImportAlias(protoGoPackage, importAlias)
}

func (o *MapperGenerator) defaultProtoImportAlias(protoGoPackage string) string {
	if protoGoPackage == "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/aiplatform/pb" {
		return "aiplatformdirectpb"
	}
	leaf := lastComponent(protoGoPackage)
	importAlias := strings.TrimSuffix(leaf, "pb") + "pb"
	if o.isAliasUsedByOtherPackage(importAlias, protoGoPackage) {
		parentPath := strings.TrimSuffix(protoGoPackage, "/"+leaf)
		if parent := lastComponent(parentPath); parent != "" {
			importAlias = parent + importAlias
		}
	}
	return importAlias
}

func lastComponent(s string) string {
	ix := strings.LastIndex(s, "/")
	return s[ix+1:]
}

// usesPointersInProtoBinding returns true if the given proto message maps to a Go struct that uses pointers for scalar fields.
func usesPointersInProtoBinding(msg protoreflect.MessageDescriptor) bool {
	// It's not obvious which messages use pointers in Go, so we hard-code the (few) services that do.
	switch string(msg.ParentFile().Package()) {
	case "google.cloud.compute.v1":
		return true
	default:
		return false
	}
}

// resolveKRMFieldName reconciles the name the mapper computes for a proto field
// with the name the KRM struct actually uses.
//
// The two can disagree on plural acronyms. A type generated with
// EmitPluralAcronyms has RelatedURIs where goFieldName produces RelatedUris, so
// the lookup misses and the mapper reports the field as MISSING. When
// pluralAcronyms is set, the other spelling is tried as well. It is off unless
// a service opts in, because the other spelling also matches fields that
// existing mappers leave out, and mapping them changes those controllers.
//
// Returns the computed name unchanged when nothing better is found, so the
// caller's own not-found handling still runs.
func resolveKRMFieldName(protoField protoreflect.FieldDescriptor, computed string, goFields map[string]*gocode.StructField, pluralAcronyms bool) string {
	if _, ok := goFields[computed]; ok || !pluralAcronyms {
		return computed
	}
	if alt := goFieldNameOpts(protoField, WriteOptions{EmitPluralAcronyms: true}); alt != computed {
		if _, ok := goFields[alt]; ok {
			return alt
		}
	}
	return computed
}
