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

package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/klog/v2"
	"sigs.k8s.io/yaml"
)

func main() {
	ctx := context.Background()

	var opt ConvertOptions

	flag.StringVar(&opt.Version, "version", "", "CRD version to convert")
	flag.StringVar(&opt.CRDFile, "crd-file", "", "CRD file to convert; if -, reads from stdin")
	flag.StringVar(&opt.DiffCRDFile, "diff-crd-file", "", "CRD file to compare against; if empty, no comparison is done")
	flag.BoolVar(&opt.Flatten, "flatten", false, "Flatten output to path=type lines (easier for diffing)")
	flag.BoolVar(&opt.IgnoreIntegerTypeDifferences, "ignore-integer-type-differences", opt.IgnoreIntegerTypeDifferences, "Treat int32 and int64 as equivalent to integer when diffing.")
	flag.BoolVar(&opt.AllowStatusExternalRefAddition, "allow-status-external-ref-addition", opt.AllowStatusExternalRefAddition, "Ignore additions of status.externalRef=string.")
	flag.BoolVar(&opt.AllowDefaultControllerLabel, "allow-default-controller-label", opt.AllowDefaultControllerLabel, "Ignore additions or changes of metadata.labels.cnrm.cloud.google.com/default-controller.")

	flag.Parse()

	if err := Run(ctx, opt, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
}

type ConvertOptions struct {
	// CRD file to convert; if -, reads from stdin
	CRDFile string

	// CRD file to compare against; if empty, no comparison is done
	DiffCRDFile string

	// CRD version to convert; if empty, uses the first version found
	Version string

	// Flatten output to path=type lines (easier for diffing)
	Flatten bool

	// IgnoreIntegerTypeDifferences treats int32 and int64 as equivalent to integer when diffing.
	IgnoreIntegerTypeDifferences bool

	// AllowStatusExternalRefAddition ignores additions of status.externalRef=string.
	AllowStatusExternalRefAddition bool

	// AllowDefaultControllerLabel ignores additions or changes of metadata.labels.cnrm.cloud.google.com/default-controller.
	AllowDefaultControllerLabel bool
}

func Run(ctx context.Context, opt ConvertOptions, out io.Writer) error {
	if opt.CRDFile == "" {
		return fmt.Errorf("--crd-file is required (use - for stdin)")
	}

	var data []byte
	if opt.CRDFile == "-" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("reading stdin: %w", err)
		}
		data = b
	} else {
		b, err := os.ReadFile(opt.CRDFile)
		if err != nil {
			return fmt.Errorf("reading file %q: %w", opt.CRDFile, err)
		}
		data = b
	}

	crd1, err := parseCRD(data)
	if err != nil {
		return fmt.Errorf("parsing CRD: %w", err)
	}

	if opt.DiffCRDFile != "" {
		b, err := os.ReadFile(opt.DiffCRDFile)
		if err != nil {
			return fmt.Errorf("reading diff file %q: %w", opt.DiffCRDFile, err)
		}

		crd2, err := parseCRD(b)
		if err != nil {
			return fmt.Errorf("parsing diff CRD: %w", err)
		}

		if !opt.Flatten {
			return fmt.Errorf("diffing requires --flatten")
		}

		if err := diffCRD(out, crd1, crd2, opt); err != nil {
			return err
		}
		return nil
	}

	schema1, err := buildSimpleSchema(crd1, opt)
	if err != nil {
		return fmt.Errorf("building simple schema: %w", err)
	}

	if opt.Flatten {
		pathsAndTypes := make(map[string]string)
		flatten("", schema1, pathsAndTypes)

		for _, k := range slices.Sorted(maps.Keys(pathsAndTypes)) {
			v := pathsAndTypes[k]
			fmt.Fprintf(out, "%s=%s\n", k, v)
		}
		return nil
	}

	res, err := yaml.Marshal(schema1)
	if err != nil {
		return fmt.Errorf("marshaling simple schema: %w", err)
	}
	if _, err := out.Write(res); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

func diffCRD(out io.Writer, crd1, crd2 *apiextensionsv1.CustomResourceDefinition, opt ConvertOptions) error {
	// Metadata Diffs
	if err := diffMetadata(out, crd1, crd2, opt); err != nil {
		return fmt.Errorf("diffing metadata: %w", err)
	}

	// Naming Diffs
	if err := diffNames(out, crd1, crd2); err != nil {
		return fmt.Errorf("diffing names: %w", err)
	}

	// Schema Diffs
	schema1, err := buildSimpleSchema(crd1, opt)
	if err != nil {
		return fmt.Errorf("building simple schema 1: %w", err)
	}
	schema2, err := buildSimpleSchema(crd2, opt)
	if err != nil {
		return fmt.Errorf("building simple schema 2: %w", err)
	}

	diffSchema(out, schema1, schema2, opt)
	return nil
}

func diffMetadata(out io.Writer, crd1, crd2 *apiextensionsv1.CustomResourceDefinition, opt ConvertOptions) error {
	var buf bytes.Buffer
	printMapDiff(&buf, "metadata.labels", crd1.Labels, crd2.Labels, opt)
	printMapDiff(&buf, "metadata.annotations", crd1.Annotations, crd2.Annotations, opt)

	if buf.Len() > 0 {
		fmt.Fprintln(out, "metadata:")
		if _, err := io.Copy(out, &buf); err != nil {
			return err
		}
	}
	return nil
}

func diffNames(out io.Writer, crd1, crd2 *apiextensionsv1.CustomResourceDefinition) error {
	var buf bytes.Buffer
	if crd1.Spec.Names.Plural != crd2.Spec.Names.Plural {
		fmt.Fprintf(&buf, "- spec.names.plural=%s\n", crd1.Spec.Names.Plural)
		fmt.Fprintf(&buf, "+ spec.names.plural=%s\n", crd2.Spec.Names.Plural)
	}
	if crd1.Spec.Names.Singular != crd2.Spec.Names.Singular {
		fmt.Fprintf(&buf, "- spec.names.singular=%s\n", crd1.Spec.Names.Singular)
		fmt.Fprintf(&buf, "+ spec.names.singular=%s\n", crd2.Spec.Names.Singular)
	}
	if crd1.Spec.Names.Kind != crd2.Spec.Names.Kind {
		fmt.Fprintf(&buf, "- spec.names.kind=%s\n", crd1.Spec.Names.Kind)
		fmt.Fprintf(&buf, "+ spec.names.kind=%s\n", crd2.Spec.Names.Kind)
	}

	// ShortNames
	s1 := make(map[string]bool)
	for _, v := range crd1.Spec.Names.ShortNames {
		s1[v] = true
	}
	s2 := make(map[string]bool)
	for _, v := range crd2.Spec.Names.ShortNames {
		s2[v] = true
	}

	for _, k := range slices.Sorted(maps.Keys(s1)) {
		if !s2[k] {
			fmt.Fprintf(&buf, "- spec.names.shortNames.%s\n", k)
		}
	}
	for _, k := range slices.Sorted(maps.Keys(s2)) {
		if !s1[k] {
			fmt.Fprintf(&buf, "+ spec.names.shortNames.%s\n", k)
		}
	}

	if buf.Len() > 0 {
		fmt.Fprintln(out, "names:")
		if _, err := io.Copy(out, &buf); err != nil {
			return err
		}
	}
	return nil
}

func printMapDiff(out io.Writer, prefix string, m1, m2 map[string]string, opt ConvertOptions) {
	keys := make(map[string]bool)
	for k := range m1 {
		keys[k] = true
	}
	for k := range m2 {
		keys[k] = true
	}

	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if opt.AllowDefaultControllerLabel && prefix == "metadata.labels" && k == "cnrm.cloud.google.com/default-controller" {
			continue
		}
		v1, ok1 := m1[k]
		v2, ok2 := m2[k]

		if ok1 && !ok2 {
			fmt.Fprintf(out, "- %s.%s=%s\n", prefix, k, v1)
		} else if !ok1 && ok2 {
			fmt.Fprintf(out, "+ %s.%s=%s\n", prefix, k, v2)
		} else if v1 != v2 {
			fmt.Fprintf(out, "- %s.%s=%s\n", prefix, k, v1)
			fmt.Fprintf(out, "+ %s.%s=%s\n", prefix, k, v2)
		}
	}
}

func diffSchema(out io.Writer, schema1, schema2 any, opt ConvertOptions) {
	basePaths := make(map[string]string)
	flatten("", schema1, basePaths)

	newPaths := make(map[string]string)
	flatten("", schema2, newPaths)

	var diff []string

	for k, v1 := range basePaths {
		v2, ok := newPaths[k]
		if !ok {
			diff = append(diff, fmt.Sprintf("- %s=%s", k, v1))
			continue
		}
		if v1 != v2 {
			// Special case: treat int32 and int64 as equivalent to integer
			if opt.IgnoreIntegerTypeDifferences {
				if (v1 == "int32" || v1 == "int64") && v2 == "integer" {
					continue
				}
				if v1 == "integer" && (v2 == "int32" || v2 == "int64") {
					continue
				}
				if v1 == "int64" && v2 == "int32" {
					continue
				}
			}
			diff = append(diff, fmt.Sprintf("- %s=%s", k, v1))
			diff = append(diff, fmt.Sprintf("+ %s=%s", k, v2))
		}
	}
	for k, v2 := range newPaths {
		_, ok := basePaths[k]
		if !ok {
			if opt.AllowStatusExternalRefAddition && k == "status.externalRef" && v2 == "string" {
				continue
			}
			diff = append(diff, fmt.Sprintf("+ %s=%s", k, v2))
		}
	}

	// Funky sort that tries to match up + and - lines
	sort.Slice(diff, func(i, j int) bool {
		s0 := diff[i]
		s1 := diff[j]
		if s0[1:] != s1[1:] {
			return s0[1:] < s1[1:]
		}

		return s0 < s1
	})

	if len(diff) > 0 {
		fmt.Fprintln(out, "schema:")
		for _, line := range diff {
			fmt.Fprintln(out, line)
		}
	}
}

func parseCRD(data []byte) (*apiextensionsv1.CustomResourceDefinition, error) {
	if strings.Contains(string(data), "\n---\n") {
		return nil, fmt.Errorf("multiple documents in CRD file are not yet supported")
	}

	var crd apiextensionsv1.CustomResourceDefinition
	if err := yaml.Unmarshal(data, &crd); err != nil {
		return nil, fmt.Errorf("unmarshaling CRD: %w", err)
	}
	return &crd, nil
}

func buildSimpleSchema(crd *apiextensionsv1.CustomResourceDefinition, opt ConvertOptions) (any, error) {
	// Find the stored version or the first version
	var schema *apiextensionsv1.JSONSchemaProps
	if opt.Version != "" {
		for _, v := range crd.Spec.Versions {
			if v.Name == opt.Version {
				schema = v.Schema.OpenAPIV3Schema
				break
			}
		}
	} else {
		if len(crd.Spec.Versions) > 0 {
			schema = crd.Spec.Versions[0].Schema.OpenAPIV3Schema
		}
	}

	if schema == nil {
		if opt.Version == "" {
			return nil, fmt.Errorf("no schema found in CRD %q (no schema version specified)", opt.CRDFile)
		}
		return nil, fmt.Errorf("schema version %q not found in CRD %q", opt.Version, opt.CRDFile)
	}

	simple := walk(schema)
	return simple, nil
}

func flatten(path string, schema any, out map[string]string) {
	switch schema := schema.(type) {
	case map[string]any:
		for k, v := range schema {
			if path == "" {
				flatten(k, v, out)
			} else {
				flatten(path+"."+k, v, out)
			}
		}

	case []any:
		for _, v := range schema {
			flatten(fmt.Sprintf("%s[]", path), v, out)
		}
	case string:
		out[path] = schema
	default:
		klog.Fatalf("unhandled type %T in flatten method", schema)
	}

}

func walk(s *apiextensionsv1.JSONSchemaProps) any {
	if s == nil {
		return "unknown"
	}

	// Handle x-kubernetes-preserve-unknown-fields
	if s.XPreserveUnknownFields != nil && *s.XPreserveUnknownFields {
		return "json"
	}

	// Properties takes precedence (it's an object structure)
	if len(s.Properties) > 0 {
		m := make(map[string]any)
		for k, v := range s.Properties {
			val := v
			m[k] = walk(&val)
			if val.Description == "" {
				m["_no_description."+k] = "true"
			}
		}
		for _, req := range s.Required {
			m["_required."+req] = "true"
		}
		for _, oneOf := range s.OneOf {
			req := strings.Join(oneOf.Required, ",")
			notReq := ""
			if oneOf.Not != nil {
				notReq = strings.Join(oneOf.Not.Required, ",")
			}
			if (req == "value" && notReq == "valueFrom") || (req == "valueFrom" && notReq == "value") {
				m[fmt.Sprintf("_validation.oneOf.required[%s].not.required[%s]", req, notReq)] = "true"
			}
		}
		return m
	}

	// Array
	if s.Type == "array" {
		if s.Items != nil && s.Items.Schema != nil {
			return []any{walk(s.Items.Schema)}
		}
		// Fallback
		return []any{"any"}
	}

	// Map (AdditionalProperties)
	if s.AdditionalProperties != nil && s.AdditionalProperties.Schema != nil {
		val := walk(s.AdditionalProperties.Schema)
		if str, ok := val.(string); ok {
			return fmt.Sprintf("map[string]%s", str)
		}
		return map[string]any{
			"KEY": val,
		}
	}

	// Primitives
	t := s.Type
	if t == "" {
		// Check if AnyOf/AllOf/OneOf exists
		if len(s.AnyOf) > 0 {
			// Just pick the first one for simplicity, or return a string "AnyOf[...]"
			return "anyOf"
		}
		if len(s.AllOf) > 0 {
			return "allOf"
		}
		if len(s.OneOf) > 0 {
			return "oneOf"
		}
		return "any"
	}

	if s.Format != "" {
		switch s.Format {
		case "int32", "int64":
			return s.Format
		default:
			return fmt.Sprintf("%s (%s)", t, s.Format)
		}
	}

	return t
}
