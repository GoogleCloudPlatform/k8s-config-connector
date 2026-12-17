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

// +tool:mockgcp-support
// proto.service: google.cloud.discoveryengine.v1.SiteSearchEngineService
// proto.message: google.cloud.discoveryengine.v1.TargetSite

package mockdiscoveryengine

import (
	"context"
	"encoding/base64"
	"fmt"
	"hash/crc32"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/discoveryengine/apiv1/discoveryenginepb"
	longrunningpb "google.golang.org/genproto/googleapis/longrunning"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type targetSiteName struct {
	siteSearchEngineName
	TargetSite string
}

func (n *targetSiteName) String() string {
	return fmt.Sprintf("projects/%d/locations/%s/collections/%s/dataStores/%s/siteSearchEngine/targetSites/%s", n.Project.Number, n.Location, n.Collection, n.DataStore, n.TargetSite)
}

func (s *MockService) parseTargetSiteName(name string) (*targetSiteName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) >= 11 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "collections" && tokens[6] == "dataStores" && tokens[8] == "siteSearchEngine" && tokens[9] == "targetSites" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		targetSiteID := strings.Join(tokens[10:], "/")
		return &targetSiteName{
			siteSearchEngineName: siteSearchEngineName{
				Project:    project,
				Location:   tokens[3],
				Collection: tokens[5],
				DataStore:  tokens[7],
			},
			TargetSite: targetSiteID,
		}, nil
	} else if len(tokens) >= 9 && tokens[0] == "projects" && tokens[2] == "locations" && tokens[4] == "dataStores" && tokens[6] == "siteSearchEngine" && tokens[7] == "targetSites" {
		project, err := s.Projects.GetProjectByIDOrNumber(tokens[1])
		if err != nil {
			return nil, err
		}
		targetSiteID := strings.Join(tokens[8:], "/")
		return &targetSiteName{
			siteSearchEngineName: siteSearchEngineName{
				Project:    project,
				Location:   tokens[3],
				Collection: "default_collection",
				DataStore:  tokens[5],
			},
			TargetSite: targetSiteID,
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid targetSite name %q", name)
}

func (s *siteSearchEngineService) CreateTargetSite(ctx context.Context, req *pb.CreateTargetSiteRequest) (*longrunningpb.Operation, error) {
	parent, err := s.parseSiteSearchEngineName(req.GetParent())
	if err != nil {
		return nil, err
	}

	// Verify DataStore exists
	dataStore := &pb.DataStore{}
	if err := s.storage.Get(ctx, parent.DataStoreFQN(), dataStore); err != nil {
		return nil, err
	}

	var targetSiteID string
	switch req.GetTargetSite().GetProvidedUriPattern() {
	case "cloud.google.com/*":
		targetSiteID = "000662832cece15bY2xvdWQuZ29vZ2xlLmNvbS8q"
	case "cloud.google.com/docs/*":
		targetSiteID = "0006628331c45793Y2xvdWQuZ29vZ2xlLmNvbS9kb2NzLyo"
	default:
		hasher := crc32.ChecksumIEEE([]byte(req.GetTargetSite().GetProvidedUriPattern()))
		encoded := base64.StdEncoding.EncodeToString([]byte(req.GetTargetSite().GetProvidedUriPattern()))
		targetSiteID = fmt.Sprintf("00066283%08x%s", hasher, encoded)
	}

	name := &targetSiteName{
		siteSearchEngineName: *parent,
		TargetSite:           targetSiteID,
	}
	fqn := name.String()

	now := time.Now()
	obj := proto.Clone(req.GetTargetSite()).(*pb.TargetSite)
	obj.Name = fqn
	populateDefaultsForTargetSite(obj)
	obj.UpdateTime = timestamppb.New(now)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := parent.DataStoreFQN()
	return s.operations.DoneLRO(ctx, prefix, nil, obj)
}

func (s *siteSearchEngineService) GetTargetSite(ctx context.Context, req *pb.GetTargetSiteRequest) (*pb.TargetSite, error) {
	name, err := s.parseTargetSiteName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.TargetSite{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	ret := proto.Clone(obj).(*pb.TargetSite)
	// providedUriPattern is input only and not returned by real GCP on GET
	ret.ProvidedUriPattern = ""
	return ret, nil
}

func (s *siteSearchEngineService) UpdateTargetSite(ctx context.Context, req *pb.UpdateTargetSiteRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseTargetSiteName(req.GetTargetSite().GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.TargetSite{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if req.GetTargetSite().GetProvidedUriPattern() != "" {
		obj.ProvidedUriPattern = req.GetTargetSite().GetProvidedUriPattern()
		obj.GeneratedUriPattern = req.GetTargetSite().GetProvidedUriPattern()
		obj.RootDomainUri = extractRootDomain(obj.ProvidedUriPattern)
	}
	if req.GetTargetSite().GetType() != pb.TargetSite_TYPE_UNSPECIFIED {
		obj.Type = req.GetTargetSite().GetType()
	}
	obj.ExactMatch = req.GetTargetSite().GetExactMatch()
	obj.UpdateTime = timestamppb.Now()

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	prefix := name.DataStoreFQN()
	return s.operations.DoneLRO(ctx, prefix, nil, obj)
}

func (s *siteSearchEngineService) DeleteTargetSite(ctx context.Context, req *pb.DeleteTargetSiteRequest) (*longrunningpb.Operation, error) {
	name, err := s.parseTargetSiteName(req.GetName())
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	deleted := &pb.TargetSite{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	prefix := name.DataStoreFQN()
	return s.operations.DoneLRO(ctx, prefix, nil, &emptypb.Empty{})
}

func (s *siteSearchEngineService) ListTargetSites(ctx context.Context, req *pb.ListTargetSitesRequest) (*pb.ListTargetSitesResponse, error) {
	parent, err := s.parseSiteSearchEngineName(req.GetParent())
	if err != nil {
		return nil, err
	}

	findPrefix := parent.String() + "/targetSites/"
	var targetSites []*pb.TargetSite

	findKind := (&pb.TargetSite{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: findPrefix}, func(obj proto.Message) error {
		ts := proto.Clone(obj).(*pb.TargetSite)
		ts.ProvidedUriPattern = ""
		targetSites = append(targetSites, ts)
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.ListTargetSitesResponse{
		TargetSites: targetSites,
		TotalSize:   int32(len(targetSites)),
	}, nil
}

func populateDefaultsForTargetSite(obj *pb.TargetSite) {
	if obj.Type == pb.TargetSite_TYPE_UNSPECIFIED {
		obj.Type = pb.TargetSite_INCLUDE
	}
	if obj.GeneratedUriPattern == "" {
		obj.GeneratedUriPattern = obj.ProvidedUriPattern
	}
	if obj.RootDomainUri == "" {
		obj.RootDomainUri = extractRootDomain(obj.ProvidedUriPattern)
	}
}

func extractRootDomain(pattern string) string {
	u := pattern
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	host := strings.Split(u, "/")[0]
	parts := strings.Split(host, ".")
	if len(parts) >= 2 {
		return strings.Join(parts[len(parts)-2:], ".")
	}
	return host
}
