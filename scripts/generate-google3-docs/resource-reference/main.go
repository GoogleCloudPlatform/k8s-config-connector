// Copyright 2022 Google LLC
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
	"flag"
	"fmt"
	"io/fs"
	"io/ioutil"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	// We use test/template for generating html docs not yaml
	// as such its not a yaml injection vulnerability.
	"text/template" // NOLINT

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/apis/core/v1alpha1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/iam/iamsupport"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/reconciliationinterval"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/fielddesc"
	crdtemplate "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/template"
	dclcontainer "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/extension/container"
	dclmetadata "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/metadata"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/schema/dclschemaloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gvks/supportedgvks"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/krmtotf"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/markdown"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/text"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/util/fileutil"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/util/repo"

	// Ensure built-in types are registered.
	_ "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct/register"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apimachinery/pkg/version"
	"k8s.io/klog/v2"
)

// convenience struct for converting to the desired human readable output on the docs page from the fielddesc.FieldDescription struct
type HumanReadableFieldDescription struct {
	FullName         string
	RequirementLevel string
	Type             string
	Description      string
}

// IAM holds the IAM rows shown at the top of a resource's own reference page.
// All values come from iamsupport, the same source as the IAM reference tables.
type IAM struct {
	// IsDCLBased selects the layout that shows IAMPolicy and IAMPolicyMember
	// condition support on separate rows.
	IsDCLBased bool
	// SupportsIAMPolicy is true if IAMPolicy and IAMPartialPolicy can reference
	// the resource.
	SupportsIAMPolicy bool
	// SupportsIAMPolicyMember is true if IAMPolicyMember can reference the
	// resource.
	SupportsIAMPolicyMember bool
	// SupportsConditions is the IAMPolicy/IAMPartialPolicy condition support,
	// or the IAMPolicyMember one when IAMPolicy is not supported.
	SupportsConditions bool
	// SupportsPolicyMemberConditions is the IAMPolicyMember condition support.
	SupportsPolicyMemberConditions bool
	SupportsAuditConfigs           bool
	ExternalReferenceFormats       []string
}

type iamPolicyReference struct {
	Kind                     string
	IsDCLBased               bool
	SupportsConditions       bool
	SupportsAuditConfigs     bool
	ExternalReferenceFormats []string
}

type iamPolicyPartialReference struct {
	Kind                     string
	SupportsConditions       bool
	ExternalReferenceFormats []string
}

type iamPolicyMemberReference struct {
	Kind                     string
	SupportsConditions       bool
	ExternalReferenceFormats []string
}

type iamAuditConfigReference struct {
	Kind                     string
	ExternalReferenceFormats []string
}

type iamPolicyResource struct {
	resource
	SupportedReferences []iamPolicyReference
}

type iamPartialPolicyResource struct {
	resource
	SupportedReferences []iamPolicyPartialReference
}

type iamPolicyMemberResource struct {
	resource
	SupportedReferences []iamPolicyMemberReference
}

type iamAuditConfigResource struct {
	resource
	SupportedReferences []iamAuditConfigReference
}

type resource struct {
	FullyQualifiedName                             string
	Kind                                           string
	Spec                                           string
	Status                                         string
	ShortNames                                     string
	Annotations                                    []string
	IAM                                            *IAM
	SampleYamls                                    map[string]string
	SpecDescriptionContainsRequiredIfParentPresent bool
	SpecDescriptions                               []HumanReadableFieldDescription
	StatusDescriptions                             []HumanReadableFieldDescription
	IsAlphaResource                                bool
	DefaultReconcileInterval                       uint32
	ServiceName                                    string
	ServiceDocumentation                           string
	RESTResourceName                               string
	RESTResourceDocumentation                      string
}

// some approved spellings in Google public doc
var (
	allowedSpellings = []string{
		"BigQuery",
		"GitHub",
		"gRPC",
	}
)

var (
	dclSchemaLoader dclschemaloader.DCLSchemaLoader
	flavor          = flag.String("flavor", "github", "Flavor of markdown to generate (github or google)")
)

func main() {
	flag.Parse()
	if err := clearGeneratedDocsDir(); err != nil {
		log.Fatal(fmt.Errorf("error clearing generated docs dir: %w", err))
	}

	smLoader, err := servicemappingloader.New()
	if err != nil {
		log.Fatal(fmt.Errorf("error creating service mapping loader: %w", err))
	}
	dclSchemaLoader, err = dclschemaloader.New()
	if err != nil {
		log.Fatal(fmt.Errorf("error creating a DCL schema loader: %w", err))
	}
	serviceMetadataLoader := dclmetadata.New()

	crds, err := crdloader.LoadAllCRDs()
	if err != nil {
		log.Fatalf("error loading CRDs: %v", err)
	}

	crdMap := make(map[schema.GroupVersionKind]*apiextensions.CustomResourceDefinition)
	var allResources []schema.GroupVersionKind
	for i := range crds {
		crd := crds[i]
		highestVersion := ""
		for _, v := range crd.Spec.Versions {
			if highestVersion == "" || version.CompareKubeAwareVersionStrings(highestVersion, v.Name) < 0 {
				highestVersion = v.Name
			}
		}
		if highestVersion != "" {
			gvk := schema.GroupVersionKind{
				Group:   crd.Spec.Group,
				Version: highestVersion,
				Kind:    crd.Spec.Names.Kind,
			}
			allResources = append(allResources, gvk)
			crdMap[gvk] = &crd
		}
	}

	directGVKs := supportedgvks.DirectResources()

	betaGroupKinds := make(map[schema.GroupKind]bool)
	for _, gvk := range allResources {
		if !isOperatorResource(gvk) && !isAlphaResource(gvk) {
			betaGroupKinds[gvk.GroupKind()] = true
		}
	}

	iamSupport, err := iamsupport.All(iamsupport.Loaders{
		ServiceMappingLoader:  smLoader,
		ServiceMetadataLoader: serviceMetadataLoader,
		DCLSchemaLoader:       dclSchemaLoader,
	})
	if err != nil {
		log.Fatal(fmt.Errorf("error computing IAM support: %w", err))
	}

	docGenerator := &DocGenerator{
		smLoader:              smLoader,
		serviceMetadataLoader: serviceMetadataLoader,
		directGVKs:            directGVKs,
		iamSupport:            iamSupport,
		betaGroupKinds:        betaGroupKinds,
	}
	for _, gvk := range allResources {
		if isOperatorResource(gvk) {
			klog.Infof("skipping operator resource %v", gvk)
			continue
		}
		if isAlphaResource(gvk) {
			klog.Infof("skipping alpha resource %v", gvk)
			continue
		}
		// TODO: Add resource docs for all the v1beta1 resources and remove exceptions.
		if err := docGenerator.generateDocForGVK(gvk, crdMap[gvk]); err != nil {
			log.Fatal(fmt.Errorf("error generating doc for GVK %v: %w", gvk, err))
		}
	}
}

// isOperatorResource reports whether gvk is an operator CRD, which has no
// reference page.
func isOperatorResource(gvk schema.GroupVersionKind) bool {
	return gvk.Group == "core.cnrm.cloud.google.com" ||
		gvk.Group == "addon.cnrm.cloud.google.com" ||
		gvk.Group == "customize.core.cnrm.cloud.google.com"
}

// isAlphaResource reports whether gvk is an alpha resource, where gvk carries
// the highest version served by the resource's CRD. Alpha resources get no
// reference page and are not listed in the IAM reference tables.
func isAlphaResource(gvk schema.GroupVersionKind) bool {
	return strings.HasPrefix(gvk.Version, "v1alpha")
}

type DocGenerator struct {
	smLoader              *servicemappingloader.ServiceMappingLoader
	serviceMetadataLoader dclmetadata.ServiceMetadataLoader
	directGVKs            map[schema.GroupVersionKind]bool
	// iamSupport is the single source of truth for which kinds the IAM kinds
	// can reference, and what they support.
	iamSupport []iamsupport.Support
	// betaGroupKinds are the non-alpha resource kinds (the ones that get a
	// reference page).
	betaGroupKinds map[schema.GroupKind]bool
}

func (d *DocGenerator) generateDocForGVK(gvk schema.GroupVersionKind, crd *apiextensions.CustomResourceDefinition) error {
	template, err := templateForGVK(gvk)
	if err != nil {
		return fmt.Errorf("error creating template: %w", err)
	}
	templateData, err := d.templateDataForGVK(gvk, crd)
	if err != nil {
		return fmt.Errorf("error preparing template data: %w", err)
	}

	var buf bytes.Buffer
	if err := template.Execute(&buf, templateData); err != nil {
		return fmt.Errorf("error while executing template: %w", err)
	}

	content := buf.String()
	if *flavor == "github" {
		content = markdown.ConvertToGithubMarkdown(content)
	}

	outputFile, err := fileutil.NewEmptyFile(generatedDocPathForGVK(gvk))
	if err != nil {
		return fmt.Errorf("error creating empty file for output: %w", err)
	}
	defer outputFile.Close()

	if _, err := outputFile.Write([]byte(content)); err != nil {
		return fmt.Errorf("error writing to output file: %w", err)
	}

	return nil
}

func templateForGVK(gvk schema.GroupVersionKind) (*template.Template, error) {
	templatesPath := repo.GetG3ResourceReferenceTemplatesPath()
	templateFileName := templateFileNameForGVK(gvk)
	primaryTemplatePath := filepath.Join(templatesPath, templateFileName)
	if _, err := os.Stat(primaryTemplatePath); os.IsNotExist(err) {
		primaryTemplatePath = filepath.Join(templatesPath, "_default.tmpl")
		templateFileName = "_default.tmpl"
	}

	templateFiles := []string{
		primaryTemplatePath,
		filepath.Join(templatesPath, "shared/headercomment.tmpl"),
		filepath.Join(templatesPath, "shared/alphadisclaimer.tmpl"),
		filepath.Join(templatesPath, "shared/bigquerydatasetiamnote.tmpl"),
		filepath.Join(templatesPath, "shared/iamsupport.tmpl"),
		filepath.Join(templatesPath, "shared/resource.tmpl"),
		filepath.Join(templatesPath, "shared/endnote.tmpl"),
	}
	// template, err := template.New(templateFileName).Funcs(sprig.TxtFuncMap()).ParseFiles(templateFiles...)
	template, err := template.New(templateFileName).ParseFiles(templateFiles...)
	if err != nil {
		return nil, fmt.Errorf("error parsing template files: %w", err)
	}
	return template, nil
}

func (d *DocGenerator) templateDataForGVK(gvk schema.GroupVersionKind, crd *apiextensions.CustomResourceDefinition) (interface{}, error) {
	resource, err := d.constructResourceForGVK(gvk, crd)
	if err != nil {
		return nil, fmt.Errorf("error constructing resource data: %w", err)
	}

	switch gvk.Kind {
	case "IAMPolicy":
		supportedReferences, err := d.referencesSupportedByIAMPolicy()
		if err != nil {
			return nil, fmt.Errorf("error determining references supported by IAMPolicy: %w", err)
		}
		return &iamPolicyResource{*resource, supportedReferences}, nil
	case "IAMPartialPolicy":
		supportedReferences, err := d.referencesSupportedByIAMPartialPolicy()
		if err != nil {
			return nil, fmt.Errorf("error determining references supported by IAMPartialPolicy: %w", err)
		}
		return &iamPartialPolicyResource{*resource, supportedReferences}, nil
	case "IAMPolicyMember":
		supportedReferences, err := d.referencesSupportedByIAMPolicyMember()
		if err != nil {
			return nil, fmt.Errorf("error determining references supported by IAMPolicy: %w", err)
		}
		return &iamPolicyMemberResource{*resource, supportedReferences}, nil
	case "IAMAuditConfig":
		supportedReferences, err := d.referencesSupportedByIAMAuditConfig()
		if err != nil {
			return nil, fmt.Errorf("error determining references supported by IAMPolicy: %w", err)
		}
		return &iamAuditConfigResource{*resource, supportedReferences}, nil
	default:
		return resource, nil
	}
}

func (d *DocGenerator) constructResourceForGVK(gvk schema.GroupVersionKind, crd *apiextensions.CustomResourceDefinition) (*resource, error) {
	r := &resource{}

	r.FullyQualifiedName = crd.Name
	r.Kind = crd.Spec.Names.Kind
	crd.Spec.Names.ShortNames = append(crd.Spec.Names.ShortNames, strings.ToLower(r.Kind))

	deduplicatedShortNames := DeduplicateAndSort(crd.Spec.Names.ShortNames)
	r.ShortNames = strings.Join(deduplicatedShortNames, "<br>")
	specYaml, err := crdtemplate.SpecToYAML(crd)
	if err != nil {
		return nil, fmt.Errorf("error converting spec to YAML: %w", err)
	}
	if len(specYaml) == 0 {
		r.Spec = r.Kind + " has an empty Spec\n"
	} else {
		r.Spec = string(specYaml)
	}
	statusYaml, err := crdtemplate.StatusToYAML(crd)
	if err != nil {
		return nil, fmt.Errorf("error converting status to YAML: %w", err)
	}
	r.Status = string(statusYaml)
	if err = buildFieldDescriptions(r, crd, gvk.Version); err != nil {
		return nil, fmt.Errorf("buildFieldDescriptions: %w", err)
	}
	r.DefaultReconcileInterval = uint32(reconciliationinterval.MeanReconcileReenqueuePeriod(gvk, d.smLoader, d.serviceMetadataLoader).Seconds())
	if dclmetadata.IsDCLBasedResourceKind(gvk, d.serviceMetadataLoader) {
		resourceMetadata, found := d.serviceMetadataLoader.GetResourceWithGVK(gvk)
		if !found {
			return nil, fmt.Errorf("error finding the DCL based resource %v", gvk)
		}
		r.IsAlphaResource = resourceMetadata.DCLVersion == "alpha"
		if err := d.handleAnnotationsForDCLBasedResource(r, gvk); err != nil {
			return nil, fmt.Errorf("error processing the DCL based resource %v: %w", gvk, err)
		}
	} else {
		if err := d.handleAnnotationsForTFBasedResource(r, gvk); err != nil {
			if strings.Contains(err.Error(), fmt.Sprintf("unable to get service mapping: no mapping with name '%s' found", gvk.Group)) {
				if !d.directGVKs[gvk] {
					log.Printf("reference doc for GK '%v' doesn't cover annotations", gvk.GroupKind().String())
				}
			} else {
				return nil, fmt.Errorf("error processing the TF based resource %v: %w", gvk, err)
			}
		}
	}
	r.IAM = d.iamSettingsFor(gvk)

	r.SampleYamls, err = d.buildSamples(r.Kind, sampleDirPathForGVK(gvk))
	if err != nil {
		// TODO: Samples should also be required for direct CRDs.
		if strings.Contains(err.Error(), fmt.Sprintf("/config/samples/resources/%s: no such file or directory", strings.ToLower(gvk.Kind))) {
			log.Printf("GK '%v' doesn't have samples", gvk.GroupKind().String())
		} else {
			return nil, fmt.Errorf("error building samples: %w", err)
		}
	}
	return r, nil
}

func (d *DocGenerator) handleAnnotationsForDCLBasedResource(r *resource, gvk schema.GroupVersionKind) error {
	annotationSet := sets.NewString()
	resourceMetadata, found := d.serviceMetadataLoader.GetResourceWithGVK(gvk)
	if !found {
		return fmt.Errorf("ServiceMetadata for resource with GroupVersionKind %v not found", gvk)
	}
	containers, err := dclcontainer.GetContainersForGVK(gvk, d.serviceMetadataLoader, dclSchemaLoader)
	if err != nil {
		return err
	}
	// TODO(b/186159460): Delete this if-block once all resources support
	// hierarchical references.
	if !resourceMetadata.SupportsHierarchicalReferences {
		for _, c := range containers {
			annotationSet.Insert(k8s.GetAnnotationForContainerType(c.Type))
		}
	}
	setAnnotations(r, annotationSet)
	return nil
}

func (d *DocGenerator) handleAnnotationsForTFBasedResource(r *resource, gvk schema.GroupVersionKind) error {
	annotationSet := sets.NewString()
	rcs, err := d.smLoader.GetResourceConfigs(gvk)
	if err != nil {
		return fmt.Errorf("error getting resource configs: %w", err)
	}
	if len(rcs) == 0 {
		log.Printf("no resource config found for '%s'", gvk.String())
		return nil
	}

	for _, rc := range rcs {
		if rc.Directives != nil {
			for _, d := range rc.Directives {
				annotationSet.Insert(k8s.FormatAnnotation(text.SnakeCaseToKebabCase(d)))
			}
		}
		if !krmtotf.SupportsHierarchicalReferences(rc) {
			// TODO(b/193177782): Delete this if-block once all resources
			// support hierarchical references.
			for _, c := range rc.Containers {
				annotationSet.Insert(k8s.GetAnnotationForContainerType(c.Type))
			}
		}
	}
	setAnnotations(r, annotationSet)
	return nil
}

func setAnnotations(r *resource, annotationSet sets.String) {
	if annotationSet.Len() > 0 {
		// arrange annotations alphabetically
		annotations := annotationSet.List()
		sort.Strings(annotations) // Should already be sorted, but for clarity
		r.Annotations = annotations
	}
}

func (d *DocGenerator) buildSamples(kind, sampleDirPath string) (map[string]string, error) {
	fileInfos, err := ioutil.ReadDir(sampleDirPath)
	if err != nil {
		return nil, fmt.Errorf("error reading directory %v: %w", sampleDirPath, err)
	}
	sampleYAMLs := make(map[string]string, 0)
	if containsMultipleSamples(fileInfos) {
		for _, subDir := range fileInfos {
			subDirPath := filepath.Join(sampleDirPath, subDir.Name())
			sample, err := buildSampleYAML(kind, subDirPath)
			if err != nil {
				return nil, fmt.Errorf("error building sample at %v: %w", subDirPath, err)
			}
			name, err := d.titleForSample(subDir)
			if err != nil {
				return nil, fmt.Errorf("error constructing sample title at %v: %w", subDirPath, err)
			}
			sampleYAMLs[name] = sample
		}
	} else {
		sample, err := buildSampleYAML(kind, sampleDirPath)
		if err != nil {
			return nil, fmt.Errorf("error building sample at %v: %w", sampleDirPath, err)
		}
		sampleYAMLs["Typical Use Case"] = sample
	}
	return sampleYAMLs, nil
}

func containsMultipleSamples(sampleDirFiles []os.FileInfo) bool {
	// If any of the files is a directory, this is a nested sample directory
	return sampleDirFiles[0].IsDir()
}

func buildSampleYAML(kind, sampleDir string) (string, error) {
	fileInfos, err := ioutil.ReadDir(sampleDir)
	if err != nil {
		return "", fmt.Errorf("error reading directory %v: %w", sampleDir, err)
	}
	objectYAMLs := make([]string, 0)
	for _, f := range fileInfos {
		bytes, err := ioutil.ReadFile(filepath.Join(sampleDir, f.Name()))
		if err != nil {
			return "", fmt.Errorf("error reading file '%v': %w", filepath.Join(sampleDir, f.Name()), err)
		}
		objectYAML := strings.Trim(string(bytes), "\n")
		// We want the object for this kind to be at the top. The file will
		// contain the lowercase name of the kind, so use this to find the
		// right one and put it at the front. Strip the Apache2 header from
		// all objects.
		if strings.Contains(f.Name(), strings.ToLower(kind)+".yaml") {
			objectYAMLs = append([]string{stripHeader(objectYAML)}, objectYAMLs...)
		} else {
			objectYAMLs = append(objectYAMLs, stripHeader(objectYAML))
		}
	}
	return strings.Join(objectYAMLs, "\n---\n"), nil
}

func stripHeader(sample string) string {
	sampleSplit := strings.Split(sample, "\n")
	// Find the first line that is not a comment (i.e., does not start with '#')
	startIdx := 0
	for i, line := range sampleSplit {
		if !strings.HasPrefix(line, "#") {
			startIdx = i
			break
		}
	}
	res := strings.Join(sampleSplit[startIdx:], "\n")
	// Remove the newline between the header and the resource definition.
	return strings.Trim(res, "\n")
}

func buildFieldDescriptions(r *resource, crd *apiextensions.CustomResourceDefinition, version string) error {
	specDesc := fielddesc.GetSpecDescription(crd, version)
	specDescriptions := dropRootAndFlattenChildrenDescriptions(specDesc)
	r.SpecDescriptions = fieldDescriptionsToHumanReadable(specDescriptions)
	r.SpecDescriptionContainsRequiredIfParentPresent = atLeastOneFieldHasRequiredWhenParentPresentRequirementLevel(specDesc)
	statusDesc, err := fielddesc.GetStatusDescription(crd, version)
	if err != nil {
		return fmt.Errorf("error getting status descriptions: %w", err)
	}
	statusDescriptions := dropRootAndFlattenChildrenDescriptions(statusDesc)
	r.StatusDescriptions = fieldDescriptionsToHumanReadable(statusDescriptions)
	return nil
}

func fieldDescriptionsToHumanReadable(descriptions []fielddesc.FieldDescription) []HumanReadableFieldDescription {
	result := make([]HumanReadableFieldDescription, 0)
	for _, d := range descriptions {
		result = append(result, fieldDescriptionToHumanReadable(d))
	}
	return result
}

func fieldDescriptionToHumanReadable(desc fielddesc.FieldDescription) HumanReadableFieldDescription {
	return HumanReadableFieldDescription{
		FullName:         formatName(desc),
		RequirementLevel: formatRequirementLevel(desc),
		Type:             desc.Type,
		Description:      desc.Description,
	}
}

func formatName(desc fielddesc.FieldDescription) string {
	name := strings.Join(desc.FullName, ".")

	// Remove extraneous period for list field names.
	// (i.e. listField.[].subField -> listField[].subField)
	name = strings.ReplaceAll(name, ".[]", "[]")

	name = strings.TrimPrefix(name, "spec.")
	name = strings.TrimPrefix(name, "status.")

	return name
}

func formatRequirementLevel(desc fielddesc.FieldDescription) string {
	switch desc.RequirementLevel {
	case fielddesc.RequiredRequirementLevel:
		return "Required"
	case fielddesc.RequiredWhenParentPresentRequirementLevel:
		return "Required*"
	case fielddesc.OptionalRequirementLevel:
		return "Optional"
	default:
		panic(fmt.Errorf("unhandled requirement level: %v", desc.RequirementLevel))
	}
}

func dropRootAndFlattenChildrenDescriptions(rootDesc fielddesc.FieldDescription) []fielddesc.FieldDescription {
	result := flattenChildrenDescription(nil, rootDesc)
	return result[1:]
}

func flattenChildrenDescription(result []fielddesc.FieldDescription, fd fielddesc.FieldDescription) []fielddesc.FieldDescription {
	if result == nil {
		result = make([]fielddesc.FieldDescription, 0, 1)
	}
	result = append(result, fd)
	for _, child := range fd.Children {
		result = flattenChildrenDescription(result, child)
	}
	return result
}

func atLeastOneFieldHasRequiredWhenParentPresentRequirementLevel(desc fielddesc.FieldDescription) bool {
	if desc.RequirementLevel == fielddesc.RequiredWhenParentPresentRequirementLevel {
		return true
	}
	for _, c := range desc.Children {
		if atLeastOneFieldHasRequiredWhenParentPresentRequirementLevel(c) {
			return true
		}
	}
	return false
}

// iamSettingsFor returns the IAM rows shown at the top of a resource's own
// reference page, or nil if no IAM kind can reference it.
func (d *DocGenerator) iamSettingsFor(gvk schema.GroupVersionKind) *IAM {
	s, ok := iamsupport.ForGroupKind(d.iamSupport, gvk.GroupKind())
	if !ok {
		return nil
	}
	conditions := s.IAMPolicy.SupportsConditions
	if !s.IAMPolicy.Supported {
		conditions = s.IAMPolicyMember.SupportsConditions
	}
	return &IAM{
		IsDCLBased:                     s.Path == iamsupport.PathDCL,
		SupportsIAMPolicy:              s.IAMPolicy.Supported,
		SupportsIAMPolicyMember:        s.IAMPolicyMember.Supported,
		SupportsConditions:             conditions,
		SupportsPolicyMemberConditions: s.IAMPolicyMember.SupportsConditions,
		SupportsAuditConfigs:           s.IAMAuditConfig,
		ExternalReferenceFormats:       s.ExternalReferenceFormats,
	}
}

// documentedIAMSupport returns the IAM support entries to list in the IAM
// reference tables: beta resources (alpha resources have no reference page,
// see isAlphaResource), plus external-only kinds such as Organization and
// BillingAccount.
func (d *DocGenerator) documentedIAMSupport() []iamsupport.Support {
	var out []iamsupport.Support
	for _, s := range d.iamSupport {
		if s.Path == iamsupport.PathExternalOnly || d.betaGroupKinds[s.GVK.GroupKind()] {
			out = append(out, s)
		}
	}
	return out
}

func (d *DocGenerator) referencesSupportedByIAMPolicy() ([]iamPolicyReference, error) {
	refs := make([]iamPolicyReference, 0)
	for _, s := range d.documentedIAMSupport() {
		if !s.IAMPolicy.Supported {
			continue
		}
		refs = append(refs, iamPolicyReference{
			Kind:                     s.GVK.Kind,
			IsDCLBased:               s.Path == iamsupport.PathDCL,
			SupportsConditions:       s.IAMPolicy.SupportsConditions,
			SupportsAuditConfigs:     s.IAMAuditConfig,
			ExternalReferenceFormats: s.ExternalReferenceFormats,
		})
	}
	return refs, nil
}

func (d *DocGenerator) referencesSupportedByIAMPartialPolicy() ([]iamPolicyPartialReference, error) {
	refs := make([]iamPolicyPartialReference, 0)
	for _, s := range d.documentedIAMSupport() {
		if !s.IAMPartialPolicy.Supported {
			continue
		}
		refs = append(refs, iamPolicyPartialReference{
			Kind:                     s.GVK.Kind,
			SupportsConditions:       s.IAMPartialPolicy.SupportsConditions,
			ExternalReferenceFormats: s.ExternalReferenceFormats,
		})
	}
	return refs, nil
}

func (d *DocGenerator) referencesSupportedByIAMPolicyMember() ([]iamPolicyMemberReference, error) {
	refs := make([]iamPolicyMemberReference, 0)
	for _, s := range d.documentedIAMSupport() {
		if !s.IAMPolicyMember.Supported {
			continue
		}
		refs = append(refs, iamPolicyMemberReference{
			Kind:                     s.GVK.Kind,
			SupportsConditions:       s.IAMPolicyMember.SupportsConditions,
			ExternalReferenceFormats: s.ExternalReferenceFormats,
		})
	}
	return refs, nil
}

func (d *DocGenerator) referencesSupportedByIAMAuditConfig() ([]iamAuditConfigReference, error) {
	refs := make([]iamAuditConfigReference, 0)
	for _, s := range d.documentedIAMSupport() {
		if !s.IAMAuditConfig {
			continue
		}
		refs = append(refs, iamAuditConfigReference{
			Kind:                     s.GVK.Kind,
			ExternalReferenceFormats: s.ExternalReferenceFormats,
		})
	}
	return refs, nil
}

// titleForSample returns the title that should be used for the sample
func (d *DocGenerator) titleForSample(dir fs.FileInfo) (string, error) {
	serviceMappingNames := make(map[string]v1alpha1.ServiceMapping)
	resourceKinds := make(map[string]string)
	for _, sm := range d.smLoader.GetServiceMappings() {
		serviceMappingNames[strings.ToLower(sm.Spec.Name)] = sm
	}
	gvks, err := supportedgvks.All(d.smLoader, d.serviceMetadataLoader)
	if err != nil {
		return "", err
	}
	for _, gvk := range gvks {
		resourceKinds[strings.ToLower(gvk.Kind)] = gvk.Kind
	}
	split := strings.Split(dir.Name(), "-")
	var words []string
	for _, v := range split {
		word := strings.Title(v)
		if serviceMapping, ok := serviceMappingNames[strings.ToLower(word)]; ok {
			// If it's a well-known service, use its correctly capitalized name (PubSub, VertexAI etc)
			word = serviceMapping.Spec.Name
		}
		if resourceKind, ok := resourceKinds[strings.ToLower(word)]; ok {
			// If it's a well-known kind, use the correct capitalization
			word = resourceKind
		}
		for _, s := range allowedSpellings {
			if strings.EqualFold(s, word) {
				word = s
			}
		}
		words = append(words, word)
	}
	return strings.Join(words, " "), nil
}

func clearGeneratedDocsDir() error {
	docsDir := repo.GetG3ResourceReferenceGeneratedPath()
	if err := os.RemoveAll(docsDir); err != nil {
		return fmt.Errorf("error deleting generated docs dir at %v: %w", docsDir, err)
	}
	if err := os.Mkdir(docsDir, 0700); err != nil {
		return fmt.Errorf("error recreating generated docs dir at %v: %w", docsDir, err)
	}
	return nil
}

func templateFileNameForGVK(gvk schema.GroupVersionKind) string {
	return strings.ToLower(strings.Join([]string{groupName(gvk), gvk.Kind}, "_")) + ".tmpl"
}

func crdFilePathForGVK(gvk schema.GroupVersionKind) string {
	return filepath.Join(repo.GetCRDsPath(), crdFileNameForGVK(gvk))
}

func crdFileNameForGVK(gvk schema.GroupVersionKind) string {
	plural := text.Pluralize(gvk.Kind)

	// special plural formats. The best practice is to use singular as is
	alreadyPluralWords := []string{"settings", "metrics", "series", "data"}

	switch gvk.Kind {
	// We already missed some resources before they have been promoted to Beta
	case "ComputeProjectMetadata":
	default:
		for _, word := range alreadyPluralWords {
			if strings.HasSuffix(strings.ToLower(gvk.Kind), word) {
				plural = gvk.Kind // Already plural words should stay the same
			}
		}
	}
	crdName := fmt.Sprintf("%s.%s", plural, gvk.Group)
	return strings.ToLower(strings.Join([]string{"apiextensions.k8s.io_v1_customresourcedefinition", crdName}, "_")) + ".yaml"
}

func sampleDirPathForGVK(gvk schema.GroupVersionKind) string {
	sampleDirName := strings.ToLower(gvk.Kind)
	return filepath.Join(repo.GetResourcesSamplesPath(), sampleDirName)
}

func generatedDocPathForGVK(gvk schema.GroupVersionKind) string {
	generatedDocsPath := repo.GetG3ResourceReferenceGeneratedPath()
	generatedDocDirName := groupName(gvk)
	generatedDocFileName := strings.ToLower(gvk.Kind) + ".md"
	return filepath.Join(generatedDocsPath, generatedDocDirName, generatedDocFileName)
}

func groupName(gvk schema.GroupVersionKind) string {
	return strings.SplitN(gvk.Group, ".", 2)[0]
}

func DeduplicateAndSort(in []string) []string {
	shortNamesSet := make(map[string]bool)
	for _, name := range in {
		shortNamesSet[name] = true
	}
	var deduplicatedShortNames []string
	for name := range shortNamesSet {
		deduplicatedShortNames = append(deduplicatedShortNames, name)
	}
	sort.Strings(deduplicatedShortNames)
	return deduplicatedShortNames
}
