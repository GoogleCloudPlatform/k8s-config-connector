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

package mockretail

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/retail/apiv2/retailpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type attributesConfigName struct {
	Project  *projects.ProjectData
	Location string
	Catalog  string
}

func (n *attributesConfigName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s/attributesConfig", n.Project.Number, n.Location, n.Catalog)
}

func (s *MockService) parseAttributesConfigName(name string) (*attributesConfigName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 7 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "catalogs" && tokens[6] == "attributesConfig" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &attributesConfigName{
			Project:  project,
			Location: tokens[3],
			Catalog:  tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "relative resource name %q is not valid", name)
}

func (s *CatalogServer) GetAttributesConfig(ctx context.Context, req *pb.GetAttributesConfigRequest) (*pb.AttributesConfig, error) {
	name, err := s.parseAttributesConfigName(req.GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.AttributesConfig{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = s.buildDefaultAttributesConfig(fqn)
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}
	return obj, nil
}

func (s *CatalogServer) UpdateAttributesConfig(ctx context.Context, req *pb.UpdateAttributesConfigRequest) (*pb.AttributesConfig, error) {
	if req.GetAttributesConfig() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "attributes_config is required")
	}

	name, err := s.parseAttributesConfigName(req.GetAttributesConfig().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.AttributesConfig{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = s.buildDefaultAttributesConfig(fqn)
		} else {
			return nil, err
		}
	}

	updated := proto.Clone(existing).(*pb.AttributesConfig)

	if req.GetAttributesConfig().GetCatalogAttributes() != nil {
		if updated.CatalogAttributes == nil {
			updated.CatalogAttributes = make(map[string]*pb.CatalogAttribute)
		}
		for key, attr := range req.GetAttributesConfig().GetCatalogAttributes() {
			existingAttr, ok := updated.CatalogAttributes[key]
			if !ok {
				existingAttr = &pb.CatalogAttribute{Key: key}
				updated.CatalogAttributes[key] = existingAttr
			}
			proto.Merge(existingAttr, attr)
			existingAttr.Key = key
		}
	}

	updated.Name = fqn

	if err := s.storage.Update(ctx, fqn, updated); err != nil {
		if status.Code(err) == codes.NotFound {
			if err := s.storage.Create(ctx, fqn, updated); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return updated, nil
}

func (s *CatalogServer) buildDefaultAttributesConfig(fqn string) *pb.AttributesConfig {
	E := pb.CatalogAttribute_INDEXABLE_ENABLED
	D := pb.CatalogAttribute_INDEXABLE_DISABLED
	SE := pb.CatalogAttribute_SEARCHABLE_ENABLED
	SD := pb.CatalogAttribute_SEARCHABLE_DISABLED
	EE := pb.CatalogAttribute_EXACT_SEARCHABLE_ENABLED
	ED := pb.CatalogAttribute_EXACT_SEARCHABLE_DISABLED
	RE := pb.CatalogAttribute_RETRIEVABLE_ENABLED
	RD := pb.CatalogAttribute_RETRIEVABLE_DISABLED
	FE := pb.CatalogAttribute_DYNAMIC_FACETABLE_ENABLED
	FD := pb.CatalogAttribute_DYNAMIC_FACETABLE_DISABLED
	TText := pb.CatalogAttribute_TEXTUAL
	TNum := pb.CatalogAttribute_NUMERICAL

	ca := func(key string, idx pb.CatalogAttribute_IndexableOption, srch pb.CatalogAttribute_SearchableOption, exact pb.CatalogAttribute_ExactSearchableOption, retr pb.CatalogAttribute_RetrievableOption, facet pb.CatalogAttribute_DynamicFacetableOption, t pb.CatalogAttribute_AttributeType) *pb.CatalogAttribute {
		return &pb.CatalogAttribute{
			Key:                    key,
			IndexableOption:        idx,
			SearchableOption:       srch,
			ExactSearchableOption:  exact,
			RetrievableOption:      retr,
			DynamicFacetableOption: facet,
			Type:                   t,
		}
	}

	return &pb.AttributesConfig{
		Name:                 fqn,
		AttributeConfigLevel: pb.AttributeConfigLevel_CATALOG_LEVEL_ATTRIBUTE_CONFIG,
		CatalogAttributes: map[string]*pb.CatalogAttribute{
			"ageGroups":                  ca("ageGroups", E, SE, ED, RD, FE, TText),
			"attributes.custom_color":    ca("attributes.custom_color", E, SE, ED, RD, FD, 0),
			"attributes.custom_size":     ca("attributes.custom_size", E, SE, EE, RE, FE, 0),
			"availability":               ca("availability", E, SD, ED, RD, FE, TText),
			"brands":                     ca("brands", E, SE, ED, RD, FD, TText),
			"categories":                 ca("categories", E, SE, ED, RD, FE, TText),
			"colorFamilies":              ca("colorFamilies", E, SE, ED, RD, FE, TText),
			"colors":                     ca("colors", E, SE, ED, RD, FE, TText),
			"conditions":                 ca("conditions", E, SE, ED, RD, FE, TText),
			"cost":                       ca("cost", D, SD, ED, RD, FD, TNum),
			"currencyCode":               ca("currencyCode", D, SD, ED, RD, FD, TText),
			"customFulfillment1":         ca("customFulfillment1", E, SD, ED, RD, FE, TText),
			"customFulfillment2":         ca("customFulfillment2", E, SD, ED, RD, FE, TText),
			"customFulfillment3":         ca("customFulfillment3", E, SD, ED, RD, FE, TText),
			"customFulfillment4":         ca("customFulfillment4", E, SD, ED, RD, FE, TText),
			"customFulfillment5":         ca("customFulfillment5", E, SD, ED, RD, FE, TText),
			"description":                ca("description", E, SE, ED, RD, FE, TText),
			"discount":                   ca("discount", E, SD, ED, RD, FE, TNum),
			"genders":                    ca("genders", E, SE, ED, RD, FE, TText),
			"gtin":                       ca("gtin", D, SD, ED, RD, FD, TText),
			"images":                     ca("images", D, SD, ED, RD, FD, TText),
			"inventories.original_price": ca("inventories.original_price", E, SD, ED, RD, FD, TNum),
			"inventories.price":          ca("inventories.price", E, SD, ED, RD, FD, TNum),
			"materials":                  ca("materials", E, SE, ED, RD, FE, TText),
			"nextDayDelivery":            ca("nextDayDelivery", E, SD, ED, RD, FE, TText),
			"originalPrice":              ca("originalPrice", E, SD, ED, RD, FE, TNum),
			"patterns":                   ca("patterns", E, SE, ED, RD, FE, TText),
			"pickupInStore":              ca("pickupInStore", E, SD, ED, RD, FE, TText),
			"price":                      ca("price", E, SD, ED, RD, FE, TNum),
			"productId":                  ca("productId", E, SD, ED, RD, FE, TText),
			"rating":                     ca("rating", E, SD, ED, RD, FE, TNum),
			"ratingCount":                ca("ratingCount", E, SD, ED, RD, FE, TNum),
			"ratingHistogram":            ca("ratingHistogram", D, SD, ED, RD, FD, TNum),
			"sameDayDelivery":            ca("sameDayDelivery", E, SD, ED, RD, FE, TText),
			"shipToStore":                ca("shipToStore", E, SD, ED, RD, FE, TText),
			"sizes":                      ca("sizes", E, SE, ED, RD, FE, TText),
			"title":                      ca("title", E, SE, ED, RD, FE, TText),
			"uri":                        ca("uri", D, SD, ED, RD, FD, TText),
		},
	}
}
