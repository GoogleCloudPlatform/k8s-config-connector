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
	"sync"

	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crddecoration"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/crd/crdgeneration"
	dclmetadata "github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/metadata"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/dcl/schema/dclschemaloader"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/gvks/supportedgvks"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/servicemapping/servicemappingloader"

	apiextensions "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type tfCRDCacheKey struct {
	gvk    schema.GroupVersionKind
	rcName string
}

// inMemoryCRDSynthesizer synthesizes TF and DCL CustomResourceDefinitions strictly in memory
// from compiled-in service mappings, Terraform schemas, and embedded DCL OpenAPI schemas,
// with zero reads from disk or a live Kubernetes cluster.
type inMemoryCRDSynthesizer struct {
	smLoader          *servicemappingloader.ServiceMappingLoader
	dclSchemaLoader   dclschemaloader.DCLSchemaLoader
	serviceMetaLoader dclmetadata.ServiceMetadataLoader

	mu         sync.Mutex
	tfCache    map[tfCRDCacheKey]*apiextensions.CustomResourceDefinition
	dclCache   map[schema.GroupVersionKind]*apiextensions.CustomResourceDefinition
	dclGen     *crdgeneration.DCL2CRDGenerator
	dclGenOnce sync.Once
	dclGenErr  error
}

func newInMemoryCRDSynthesizer(
	smLoader *servicemappingloader.ServiceMappingLoader,
	dclSchemaLoader dclschemaloader.DCLSchemaLoader,
	serviceMetaLoader dclmetadata.ServiceMetadataLoader,
) *inMemoryCRDSynthesizer {
	return &inMemoryCRDSynthesizer{
		smLoader:          smLoader,
		dclSchemaLoader:   dclSchemaLoader,
		serviceMetaLoader: serviceMetaLoader,
		tfCache:           make(map[tfCRDCacheKey]*apiextensions.CustomResourceDefinition),
		dclCache:          make(map[schema.GroupVersionKind]*apiextensions.CustomResourceDefinition),
	}
}

// SynthesizeTFCRD synthesizes and decorates the CRD for a Terraform-backed KCC resource.
func (s *inMemoryCRDSynthesizer) SynthesizeTFCRD(u *unstructured.Unstructured) (*apiextensions.CustomResourceDefinition, error) {
	if u == nil {
		return nil, fmt.Errorf("cannot synthesize TF CRD for nil object")
	}
	gvk := u.GroupVersionKind()
	sm, err := s.smLoader.GetServiceMapping(gvk.Group)
	if err != nil {
		return nil, fmt.Errorf("loading service mapping for group %q: %w", gvk.Group, err)
	}
	rc, err := servicemappingloader.GetResourceConfig(sm, u)
	if err != nil {
		return nil, fmt.Errorf("resolving resource config for %s: %w", gvk.String(), err)
	}

	key := tfCRDCacheKey{gvk: gvk, rcName: rc.Name}
	s.mu.Lock()
	if cached, ok := s.tfCache[key]; ok {
		s.mu.Unlock()
		return cached.DeepCopy(), nil
	}
	s.mu.Unlock()

	crd, err := crdgeneration.GenerateTF2CRD(sm, rc)
	if err != nil {
		return nil, fmt.Errorf("generating TF CRD for %s (%s): %w", gvk.String(), rc.Name, err)
	}
	if err := crddecoration.DecorateCRD(crd); err != nil {
		return nil, fmt.Errorf("decorating TF CRD for %s: %w", gvk.String(), err)
	}

	s.mu.Lock()
	s.tfCache[key] = crd.DeepCopy()
	s.mu.Unlock()
	return crd, nil
}

// SynthesizeDCLCRD synthesizes and decorates the CRD for a DCL-backed KCC resource.
func (s *inMemoryCRDSynthesizer) SynthesizeDCLCRD(gvk schema.GroupVersionKind) (*apiextensions.CustomResourceDefinition, error) {
	s.mu.Lock()
	if cached, ok := s.dclCache[gvk]; ok {
		s.mu.Unlock()
		return cached.DeepCopy(), nil
	}
	s.mu.Unlock()

	s.dclGenOnce.Do(func() {
		allGVKs, err := supportedgvks.All(s.smLoader, s.serviceMetaLoader)
		if err != nil {
			s.dclGenErr = fmt.Errorf("loading supported GVKs for DCL CRD synthesis: %w", err)
			return
		}
		s.dclGen = crdgeneration.New(s.serviceMetaLoader, s.dclSchemaLoader, allGVKs)
	})
	if s.dclGenErr != nil {
		return nil, s.dclGenErr
	}

	dclSchema, err := dclschemaloader.GetDCLSchemaForGVK(gvk, s.serviceMetaLoader, s.dclSchemaLoader)
	if err != nil {
		return nil, fmt.Errorf("loading DCL OpenAPI schema for %s: %w", gvk.String(), err)
	}
	crd, err := s.dclGen.GenerateCRDFromOpenAPISchema(dclSchema, gvk)
	if err != nil {
		return nil, fmt.Errorf("generating DCL CRD for %s: %w", gvk.String(), err)
	}
	if err := crddecoration.DecorateCRD(crd); err != nil {
		return nil, fmt.Errorf("decorating DCL CRD for %s: %w", gvk.String(), err)
	}

	s.mu.Lock()
	s.dclCache[gvk] = crd.DeepCopy()
	s.mu.Unlock()
	return crd, nil
}
