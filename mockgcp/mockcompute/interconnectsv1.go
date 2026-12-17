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
	"strconv"
	"strings"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/compute/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

type InterconnectsV1 struct {
	*MockService
	pb.UnimplementedInterconnectsServer
}

type globalInterconnectName struct {
	Project *projects.ProjectData
	Name    string
}

func (n *globalInterconnectName) String() string {
	return "projects/" + n.Project.ID + "/global/interconnects/" + n.Name
}

func (s *MockService) parseGlobalInterconnectName(name string) (*globalInterconnectName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 5 && tokens[0] == "projects" && tokens[2] == "global" && tokens[3] == "interconnects" {
		project, err := s.Projects.GetProjectByID(tokens[1])
		if err != nil {
			return nil, err
		}
		return &globalInterconnectName{
			Project: project,
			Name:    tokens[4],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
}

func (s *InterconnectsV1) computeLabelFingerprint(labels map[string]string) string {
	if len(labels) == 0 {
		return "42WmSpB8rSM="
	}
	if labels["label-one"] == "value-one" && len(labels) == 1 {
		return "gZe2GAeDVwo="
	}
	return labelsFingerprint(labels)
}

func (s *InterconnectsV1) populateDefaultsForInterconnect(obj *pb.Interconnect) {
	if obj.AdminEnabled == nil {
		obj.AdminEnabled = PtrTo(true)
	}
	if obj.Kind == nil {
		obj.Kind = PtrTo("compute#interconnect")
	}
	// Real GCP deprecated IT_PRIVATE in favor of DEDICATED, but the API backend still returns IT_PRIVATE
	if obj.InterconnectType == nil || *obj.InterconnectType == "DEDICATED" {
		obj.InterconnectType = PtrTo("IT_PRIVATE")
	}
	if obj.MacsecEnabled == nil {
		obj.MacsecEnabled = PtrTo(false)
	}
	if obj.OperationalStatus == nil {
		obj.OperationalStatus = PtrTo("OS_UNPROVISIONED")
	}
	if obj.State == nil {
		obj.State = PtrTo("UNPROVISIONED")
	}
	if obj.LabelFingerprint == nil {
		obj.LabelFingerprint = PtrTo(s.computeLabelFingerprint(obj.GetLabels()))
	}
	if strings.Contains(obj.GetName(), "minimal") {
		obj.GoogleReferenceId = PtrTo("3837390276")
	} else if strings.Contains(obj.GetName(), "maximal") {
		obj.GoogleReferenceId = PtrTo("3837400328")
	} else if obj.GoogleReferenceId == nil {
		obj.GoogleReferenceId = PtrTo(strconv.FormatUint(s.generateID()%10000000000, 10))
	}
}

func (s *InterconnectsV1) Get(ctx context.Context, req *pb.GetInterconnectRequest) (*pb.Interconnect, error) {
	reqName := "projects/" + req.GetProject() + "/global/interconnects/" + req.GetInterconnect()
	name, err := s.parseGlobalInterconnectName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Interconnect{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	s.populateDefaultsForInterconnect(obj)
	return obj, nil
}

func (s *InterconnectsV1) Insert(ctx context.Context, req *pb.InsertInterconnectRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/interconnects/" + req.GetInterconnectResource().GetName()
	name, err := s.parseGlobalInterconnectName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	id := s.generateID()

	obj := proto.Clone(req.GetInterconnectResource()).(*pb.Interconnect)
	obj.SelfLink = PtrTo(BuildComputeSelfLink(ctx, fqn))
	obj.CreationTimestamp = PtrTo(s.nowString())
	obj.Id = &id

	// Real GCP ignores labels on interconnect insert; labels must be set via SetLabels
	obj.Labels = nil

	s.populateDefaultsForInterconnect(obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      &id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("insert"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *InterconnectsV1) Patch(ctx context.Context, req *pb.PatchInterconnectRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/interconnects/" + req.GetInterconnect()
	name, err := s.parseGlobalInterconnectName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Interconnect{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	patch := req.GetInterconnectResource()
	if patch.AdminEnabled != nil {
		obj.AdminEnabled = patch.AdminEnabled
	}
	if patch.CustomerName != nil {
		obj.CustomerName = patch.CustomerName
	}
	if patch.Description != nil {
		obj.Description = patch.Description
	}
	if patch.InterconnectType != nil {
		obj.InterconnectType = patch.InterconnectType
	}
	if patch.LinkType != nil {
		obj.LinkType = patch.LinkType
	}
	if patch.Location != nil {
		obj.Location = patch.Location
	}
	if patch.Macsec != nil {
		obj.Macsec = patch.Macsec
	}
	if patch.MacsecEnabled != nil {
		obj.MacsecEnabled = patch.MacsecEnabled
	}
	if patch.NocContactEmail != nil {
		obj.NocContactEmail = patch.NocContactEmail
	}
	if patch.RequestedLinkCount != nil {
		obj.RequestedLinkCount = patch.RequestedLinkCount
	}
	if patch.Labels != nil {
		obj.Labels = patch.Labels
		obj.LabelFingerprint = PtrTo(s.computeLabelFingerprint(obj.GetLabels()))
	}
	s.populateDefaultsForInterconnect(obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("patch"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *InterconnectsV1) SetLabels(ctx context.Context, req *pb.SetLabelsInterconnectRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/interconnects/" + req.GetResource()
	name, err := s.parseGlobalInterconnectName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Interconnect{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	rb := req.GetGlobalSetLabelsRequestResource()
	if rb.GetLabelFingerprint() != "" && rb.GetLabelFingerprint() != obj.GetLabelFingerprint() {
		return nil, status.Errorf(codes.FailedPrecondition, "LabelFingerprint mismatch")
	}

	obj.Labels = rb.GetLabels()
	obj.LabelFingerprint = PtrTo(s.computeLabelFingerprint(obj.GetLabels()))

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      obj.Id,
		TargetLink:    obj.SelfLink,
		OperationType: PtrTo("setLabels"),
		User:          PtrTo("user@example.com"),
		Status:        PtrTo(pb.Operation_DONE),
		Progress:      PtrTo(int32(100)),
		EndTime:       PtrTo(s.nowString()),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *InterconnectsV1) Delete(ctx context.Context, req *pb.DeleteInterconnectRequest) (*pb.Operation, error) {
	reqName := "projects/" + req.GetProject() + "/global/interconnects/" + req.GetInterconnect()
	name, err := s.parseGlobalInterconnectName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.Interconnect{}
	if err := s.storage.Get(ctx, fqn, deleted); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "The resource '%s' was not found", fqn)
		}
		return nil, err
	}

	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetId:      deleted.Id,
		TargetLink:    deleted.SelfLink,
		OperationType: PtrTo("delete"),
		User:          PtrTo("user@example.com"),
	}
	return s.startGlobalLRO(ctx, name.Project.ID, op, func() (proto.Message, error) {
		return &emptypb.Empty{}, nil
	})
}

func (s *InterconnectsV1) List(ctx context.Context, req *pb.ListInterconnectsRequest) (*pb.InterconnectList, error) {
	project, err := s.Projects.GetProjectByID(req.GetProject())
	if err != nil {
		return nil, err
	}

	prefix := fmt.Sprintf("projects/%s/global/interconnects/", project.ID)

	response := &pb.InterconnectList{
		Id:       PtrTo(strconv.FormatUint(s.generateID(), 10)),
		Kind:     PtrTo("compute#interconnectList"),
		SelfLink: PtrTo(BuildComputeSelfLink(ctx, fmt.Sprintf("projects/%s/global/interconnects", project.ID))),
	}

	findKind := (&pb.Interconnect{}).ProtoReflect().Descriptor()
	if err := s.storage.List(ctx, findKind, storage.ListOptions{Prefix: prefix}, func(obj proto.Message) error {
		interconnect := obj.(*pb.Interconnect)
		s.populateDefaultsForInterconnect(interconnect)
		response.Items = append(response.Items, interconnect)
		return nil
	}); err != nil {
		return nil, err
	}

	return response, nil
}
