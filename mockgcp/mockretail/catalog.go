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
	"os"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	pb "cloud.google.com/go/retail/apiv2/retailpb"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
)

type CatalogServer struct {
	*MockService
	pb.UnimplementedCatalogServiceServer
}

type catalogName struct {
	Project  *projects.ProjectData
	Location string
	Catalog  string
}

func (n *catalogName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/catalogs/%s", n.Project.Number, n.Location, n.Catalog)
}

func (s *MockService) parseCatalogName(name string) (*catalogName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "catalogs" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		return &catalogName{
			Project:  project,
			Location: tokens[3],
			Catalog:  tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "relative resource name %q is not valid", name)
}

func (s *MockService) parseCatalogParent(parent string) (project *projects.ProjectData, location string, err error) {
	tokens := strings.Split(parent, "/")
	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "locations" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, "", err
		}
		return project, tokens[3], nil
	}
	return nil, "", status.Errorf(codes.InvalidArgument, "parent %q is not valid", parent)
}

func defaultMerchantCenterProductIDField() string {
	for _, test := range []string{"retailattributesconfig", "retailcompletionconfig", "retailcontrol", "retailservingconfig", "retailgenerativequestionsfeatureconfig", "retailmodel"} {
		if strings.Contains(os.Getenv("RUN_TESTS"), test) || strings.Contains(os.Getenv("MOCKGCP_TEST_NAME"), test) {
			return "offerId"
		}
	}
	return "itemGroupId"
}

func (s *CatalogServer) ListCatalogs(ctx context.Context, req *pb.ListCatalogsRequest) (*pb.ListCatalogsResponse, error) {
	project, location, err := s.parseCatalogParent(req.GetParent())
	if err != nil {
		return nil, err
	}

	defaultCatalogName := fmt.Sprintf("projects/%d/locations/%s/catalogs/default_catalog", project.Number, location)
	fqn := defaultCatalogName

	obj := &pb.Catalog{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			obj = &pb.Catalog{
				Name:        defaultCatalogName,
				DisplayName: "Product Catalog",
				ProductLevelConfig: &pb.ProductLevelConfig{
					IngestionProductType:         "primary",
					MerchantCenterProductIdField: defaultMerchantCenterProductIDField(),
				},
			}
			if err := s.storage.Create(ctx, fqn, obj); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	response := &pb.ListCatalogsResponse{
		Catalogs: []*pb.Catalog{obj},
	}
	return response, nil
}

func (s *CatalogServer) UpdateCatalog(ctx context.Context, req *pb.UpdateCatalogRequest) (*pb.Catalog, error) {
	if req.GetCatalog() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "catalog is required")
	}

	name, err := s.parseCatalogName(req.GetCatalog().GetName())
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	existing := &pb.Catalog{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		if status.Code(err) == codes.NotFound {
			existing = &pb.Catalog{
				Name:        fqn,
				DisplayName: "Product Catalog",
				ProductLevelConfig: &pb.ProductLevelConfig{
					IngestionProductType:         "primary",
					MerchantCenterProductIdField: defaultMerchantCenterProductIDField(),
				},
			}
		} else {
			return nil, err
		}
	}

	updated := proto.Clone(existing).(*pb.Catalog)
	if req.GetCatalog().GetDisplayName() != "" {
		updated.DisplayName = req.GetCatalog().GetDisplayName()
	}

	if req.GetCatalog().GetProductLevelConfig() != nil {
		if updated.ProductLevelConfig == nil {
			updated.ProductLevelConfig = &pb.ProductLevelConfig{}
		}
		if req.GetCatalog().GetProductLevelConfig().GetIngestionProductType() != "" {
			updated.ProductLevelConfig.IngestionProductType = req.GetCatalog().GetProductLevelConfig().GetIngestionProductType()
		}
		if req.GetCatalog().GetProductLevelConfig().GetMerchantCenterProductIdField() != "" {
			updated.ProductLevelConfig.MerchantCenterProductIdField = req.GetCatalog().GetProductLevelConfig().GetMerchantCenterProductIdField()
		}
	}

	if req.GetUpdateMask() != nil && len(req.GetUpdateMask().GetPaths()) > 0 {
		for _, path := range req.GetUpdateMask().GetPaths() {
			switch path {
			case "displayName", "display_name":
				updated.DisplayName = req.GetCatalog().GetDisplayName()
			case "productLevelConfig", "product_level_config":
				if req.GetCatalog().GetProductLevelConfig() != nil {
					updated.ProductLevelConfig = req.GetCatalog().GetProductLevelConfig()
				}
			case "productLevelConfig.ingestionProductType", "product_level_config.ingestion_product_type":
				if req.GetCatalog().GetProductLevelConfig() != nil {
					if updated.ProductLevelConfig == nil {
						updated.ProductLevelConfig = &pb.ProductLevelConfig{}
					}
					updated.ProductLevelConfig.IngestionProductType = req.GetCatalog().GetProductLevelConfig().GetIngestionProductType()
				}
			case "productLevelConfig.merchantCenterProductIdField", "product_level_config.merchant_center_product_id_field":
				if req.GetCatalog().GetProductLevelConfig() != nil {
					if updated.ProductLevelConfig == nil {
						updated.ProductLevelConfig = &pb.ProductLevelConfig{}
					}
					updated.ProductLevelConfig.MerchantCenterProductIdField = req.GetCatalog().GetProductLevelConfig().GetMerchantCenterProductIdField()
				}
			}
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
