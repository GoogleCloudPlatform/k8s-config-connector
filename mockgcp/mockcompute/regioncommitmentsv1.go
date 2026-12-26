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

package mockcompute

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

type RegionCommitmentsV1 struct {
	*MockService
	pb.UnimplementedRegionCommitmentsServer
}

func (s *RegionCommitmentsV1) Get(ctx context.Context, req *pb.GetRegionCommitmentRequest) (*pb.Commitment, error) {
	reqName := "projects/" + req.GetProject() + "/regions/" + req.GetRegion() + "/commitments/" + req.GetCommitment()
	name, err := s.parseRegionalCommitmentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.Commitment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *RegionCommitmentsV1) Insert(ctx context.Context, req *pb.InsertRegionCommitmentRequest) (*pb.Operation, error) {
	if req.GetCommitmentResource() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "commitment_resource is required")
	}
	reqName := "projects/" + req.GetProject() + "/regions/" + req.GetRegion() + "/commitments/" + req.GetCommitmentResource().GetName()
	name, err := s.parseRegionalCommitmentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	id := s.generateID()

	obj := proto.Clone(req.GetCommitmentResource()).(*pb.Commitment)
	obj.Id = &id
	obj.Kind = PtrTo("compute#commitment")
	obj.CreationTimestamp = PtrTo(s.nowString())
	obj.SelfLink = PtrTo(BuildComputeSelfLink(ctx, fqn))
	obj.Region = PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/regions/%s", name.Project.ID, name.Region)))
	obj.Status = PtrTo("ACTIVE")
	obj.StartTimestamp = PtrTo(s.nowString())
	if obj.EndTimestamp == nil {
		obj.EndTimestamp = PtrTo("2027-12-25T00:00:00.000-07:00")
	}

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("insert"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *RegionCommitmentsV1) Update(ctx context.Context, req *pb.UpdateRegionCommitmentRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/regions/" + req.GetRegion() + "/commitments/" + req.GetCommitment()
	name, err := s.parseRegionalCommitmentName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Commitment{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if req.GetCommitmentResource() == nil {
		return nil, status.Errorf(codes.InvalidArgument, "commitment_resource is required")
	}

	update := req.GetCommitmentResource()
	if req.UpdateMask != nil && *req.UpdateMask != "" {
		paths := strings.Split(*req.UpdateMask, ",")
		for _, path := range paths {
			switch strings.TrimSpace(path) {
			case "auto_renew", "autoRenew":
				obj.AutoRenew = update.AutoRenew
			case "plan":
				obj.Plan = update.Plan
			}
		}
	} else {
		if update.AutoRenew != nil {
			obj.AutoRenew = update.AutoRenew
		}
		if update.Plan != nil {
			obj.Plan = update.Plan
		}
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("update"),
		User:          PtrTo("user@example.com"),
	}
	return s.startRegionalLRO(ctx, name.Project.ID, name.Region, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *RegionCommitmentsV1) List(ctx context.Context, req *pb.ListRegionCommitmentsRequest) (*pb.CommitmentList, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/regions/%s/commitments/", project.ID, req.GetRegion())
	var items []*pb.Commitment
	findKind := (&pb.Commitment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		items = append(items, obj.(*pb.Commitment))
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.CommitmentList{
		Id:    PtrTo("projects/" + project.ID + "/regions/" + req.GetRegion() + "/commitments"),
		Items: items,
		Kind:  PtrTo("compute#commitmentList"),
	}, nil
}

func (s *RegionCommitmentsV1) AggregatedList(ctx context.Context, req *pb.AggregatedListRegionCommitmentsRequest) (*pb.CommitmentAggregatedList, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/regions/", project.ID)
	items := make(map[string]*pb.CommitmentsScopedList)
	findKind := (&pb.Commitment{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		commitment := obj.(*pb.Commitment)
		region := ""
		if commitment.Region != nil {
			parts := strings.Split(*commitment.Region, "/")
			region = "regions/" + parts[len(parts)-1]
		}
		if region != "" {
			if items[region] == nil {
				items[region] = &pb.CommitmentsScopedList{}
			}
			items[region].Commitments = append(items[region].Commitments, commitment)
		}
		return nil
	}); err != nil {
		return nil, err
	}

	return &pb.CommitmentAggregatedList{
		Id:    PtrTo("projects/" + project.ID + "/aggregated/commitments"),
		Items: items,
		Kind:  PtrTo("compute#commitmentAggregatedList"),
	}, nil
}

type regionalCommitmentName struct {
	Project *projects.ProjectData
	Region  string
	Name    string
}

func (n *regionalCommitmentName) String() string {
	return "projects/" + n.Project.ID + "/regions/" + n.Region + "/commitments/" + n.Name
}

func (s *MockService) parseRegionalCommitmentName(name string) (*regionalCommitmentName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 6 && tokens[0] == "projects" && tokens[2] == "regions" && tokens[4] == "commitments" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &regionalCommitmentName{
			Project: project,
			Region:  tokens[3],
			Name:    tokens[5],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not a valid regional commitment name", name)
}
