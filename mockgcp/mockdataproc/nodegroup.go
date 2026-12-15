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

package mockdataproc

import (
	"context"
	"fmt"
	"strings"
	"time"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/dataproc/v2/apiv1/dataprocpb"
)

type nodeGroupName struct {
	Cluster     *clusterName
	NodeGroupID string
}

func (n *nodeGroupName) String() string {
	return fmt.Sprintf("%s/nodeGroups/%s", n.Cluster.String(), n.NodeGroupID)
}

func (s *MockService) parseNodeGroupName(name string) (*nodeGroupName, error) {
	tokens := strings.Split(name, "/")
	if len(tokens) == 8 && tokens[0] == "projects" && tokens[2] == "regions" && tokens[4] == "clusters" && tokens[6] == "nodeGroups" {
		cluster, err := s.buildClusterName(tokens[1], tokens[3], tokens[5])
		if err != nil {
			return nil, err
		}
		return &nodeGroupName{
			Cluster:     cluster,
			NodeGroupID: tokens[7],
		}, nil
	}
	return nil, status.Errorf(codes.InvalidArgument, "invalid node group name %q", name)
}

func (s *MockService) buildNodeGroupName(cluster *clusterName, nodeGroupID string) (*nodeGroupName, error) {
	return &nodeGroupName{
		Cluster:     cluster,
		NodeGroupID: nodeGroupID,
	}, nil
}

func (s *MockService) populateNodeGroup(obj *pb.NodeGroup, name *nodeGroupName, cluster *pb.Cluster) {
	obj.Name = name.String()

	if obj.Labels == nil {
		obj.Labels = make(map[string]string)
	}
	if cluster != nil {
		for k, v := range cluster.Labels {
			if _, exists := obj.Labels[k]; !exists {
				obj.Labels[k] = v
			}
		}
	}

	if obj.NodeGroupConfig == nil {
		obj.NodeGroupConfig = &pb.InstanceGroupConfig{}
	}
	cfg := obj.NodeGroupConfig

	if cfg.DiskConfig == nil {
		cfg.DiskConfig = &pb.DiskConfig{}
	}
	if cfg.DiskConfig.BootDiskSizeGb == 0 {
		cfg.DiskConfig.BootDiskSizeGb = 1000
	}
	if cfg.DiskConfig.BootDiskType == "" {
		cfg.DiskConfig.BootDiskType = "pd-standard"
	}
	if cfg.ImageUri == "" {
		cfg.ImageUri = DefaultImageURI
	}

	cfg.MachineTypeUri = populateMachineType(name.Cluster, "", cfg.MachineTypeUri, "n2-standard-4")
	if cfg.MinCpuPlatform == "" {
		cfg.MinCpuPlatform = "AUTOMATIC"
	}
	if cfg.Preemptibility == pb.InstanceGroupConfig_PREEMPTIBILITY_UNSPECIFIED {
		cfg.Preemptibility = pb.InstanceGroupConfig_NON_PREEMPTIBLE
	}
	if cfg.NumInstances == 0 {
		cfg.NumInstances = 1
	}

	if cfg.ManagedGroupConfig == nil {
		cfg.ManagedGroupConfig = &pb.ManagedGroupConfig{}
	}
	if cfg.ManagedGroupConfig.InstanceGroupManagerName == "" {
		cfg.ManagedGroupConfig.InstanceGroupManagerName = fmt.Sprintf("dataproc-%s-abcdefghijklm", name.NodeGroupID)
	}
	if cfg.ManagedGroupConfig.InstanceGroupManagerUri == "" {
		cfg.ManagedGroupConfig.InstanceGroupManagerUri = fmt.Sprintf("projects/%s/regions/%s/instanceGroupManagers/dataproc-%s-abcdefghijklm", name.Cluster.Project.ID, name.Cluster.Region, name.NodeGroupID)
	}
	if cfg.ManagedGroupConfig.InstanceTemplateName == "" {
		cfg.ManagedGroupConfig.InstanceTemplateName = fmt.Sprintf("dataproc-%s-abcdefghijklm", name.NodeGroupID)
	}

	// InstanceNames are only output on cluster auxiliaryNodeGroups, not on NodeGroup resource
	cfg.InstanceNames = nil
}

func (s *nodeGroupControllerServer) GetNodeGroup(ctx context.Context, req *pb.GetNodeGroupRequest) (*pb.NodeGroup, error) {
	name, err := s.parseNodeGroupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.NodeGroup{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			clusterFQN := name.Cluster.String()
			cluster := &pb.Cluster{}
			if err := s.storage.Get(ctx, clusterFQN, cluster); err != nil {
				return nil, err
			}
			for _, group := range cluster.GetConfig().GetAuxiliaryNodeGroups() {
				if group.GetNodeGroupId() == name.NodeGroupID || group.GetNodeGroup().GetName() == fqn {
					nodeGroup := proto.Clone(group.GetNodeGroup()).(*pb.NodeGroup)
					s.populateNodeGroup(nodeGroup, name, cluster)
					if err := s.storage.Create(ctx, fqn, nodeGroup); err != nil {
						return nil, err
					}
					return nodeGroup, nil
				}
			}
			return nil, status.Errorf(codes.NotFound, "NodeGroup %q not found", fqn)
		}
		return nil, err
	}

	return obj, nil
}

func (s *nodeGroupControllerServer) CreateNodeGroup(ctx context.Context, req *pb.CreateNodeGroupRequest) (*longrunning.Operation, error) {
	clusterName, err := s.parseClusterName(req.Parent)
	if err != nil {
		return nil, err
	}

	clusterFQN := clusterName.String()
	cluster := &pb.Cluster{}
	if err := s.storage.Get(ctx, clusterFQN, cluster); err != nil {
		return nil, err
	}

	nodeGroupID := req.NodeGroupId
	if nodeGroupID == "" {
		nodeGroupID = fmt.Sprintf("node-group-%d", len(cluster.GetConfig().GetAuxiliaryNodeGroups()))
	}

	name, err := s.buildNodeGroupName(clusterName, nodeGroupID)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := proto.Clone(req.GetNodeGroup()).(*pb.NodeGroup)
	if obj == nil {
		obj = &pb.NodeGroup{}
	}
	s.populateNodeGroup(obj, name, cluster)

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/regions/%s", clusterName.Project.ID, clusterName.Region)
	lroMetadata := &pb.NodeGroupOperationMetadata{
		NodeGroupId:   nodeGroupID,
		ClusterUuid:   cluster.ClusterUuid,
		OperationType: pb.NodeGroupOperationMetadata_CREATE,
		Description:   fmt.Sprintf("Create node pool %s", nodeGroupID),
		Status: &pb.ClusterOperationStatus{
			InnerState:     "PENDING",
			State:          pb.ClusterOperationStatus_PENDING,
			StateStartTime: timestamppb.New(now),
		},
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.Status.InnerState = "DONE"
		lroMetadata.Status.State = pb.ClusterOperationStatus_DONE
		lroMetadata.StatusHistory = []*pb.ClusterOperationStatus{
			{
				State:          pb.ClusterOperationStatus_PENDING,
				StateStartTime: timestamppb.New(now),
			},
			{
				State:          pb.ClusterOperationStatus_RUNNING,
				StateStartTime: timestamppb.Now(),
			},
		}

		if err := s.storage.Create(ctx, fqn, obj); err != nil {
			return nil, err
		}

		_, err := mutateObject(ctx, s.storage, clusterFQN, func(c *pb.Cluster) error {
			if c.Config == nil {
				c.Config = &pb.ClusterConfig{}
			}
			c.Config.AuxiliaryNodeGroups = append(c.Config.AuxiliaryNodeGroups, &pb.AuxiliaryNodeGroup{
				NodeGroupId: nodeGroupID,
				NodeGroup:   obj,
			})
			return nil
		})
		if err != nil {
			return nil, err
		}

		return obj, nil
	})
}

func (s *nodeGroupControllerServer) ResizeNodeGroup(ctx context.Context, req *pb.ResizeNodeGroupRequest) (*longrunning.Operation, error) {
	name, err := s.parseNodeGroupName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	clusterFQN := name.Cluster.String()
	cluster := &pb.Cluster{}
	if err := s.storage.Get(ctx, clusterFQN, cluster); err != nil {
		return nil, err
	}

	nodeGroup := &pb.NodeGroup{}
	if err := s.storage.Get(ctx, fqn, nodeGroup); err != nil {
		if status.Code(err) == codes.NotFound {
			found := false
			for _, group := range cluster.GetConfig().GetAuxiliaryNodeGroups() {
				if group.GetNodeGroupId() == name.NodeGroupID || group.GetNodeGroup().GetName() == fqn {
					nodeGroup = proto.Clone(group.GetNodeGroup()).(*pb.NodeGroup)
					s.populateNodeGroup(nodeGroup, name, cluster)
					found = true
					break
				}
			}
			if !found {
				return nil, status.Errorf(codes.NotFound, "NodeGroup %q not found", fqn)
			}
		} else {
			return nil, err
		}
	}

	now := time.Now()
	lroPrefix := fmt.Sprintf("projects/%s/regions/%s", name.Cluster.Project.ID, name.Cluster.Region)
	lroMetadata := &pb.NodeGroupOperationMetadata{
		NodeGroupId:   name.NodeGroupID,
		ClusterUuid:   cluster.ClusterUuid,
		OperationType: pb.NodeGroupOperationMetadata_RESIZE,
		Description:   fmt.Sprintf("Scale up a GCE node pool to %d nodes.", req.Size),
		Status: &pb.ClusterOperationStatus{
			InnerState:     "PENDING",
			State:          pb.ClusterOperationStatus_PENDING,
			StateStartTime: timestamppb.New(now),
		},
	}

	return s.operations.StartLRO(ctx, lroPrefix, lroMetadata, func() (proto.Message, error) {
		lroMetadata.Status.InnerState = "DONE"
		lroMetadata.Status.State = pb.ClusterOperationStatus_DONE
		lroMetadata.StatusHistory = []*pb.ClusterOperationStatus{
			{
				State:          pb.ClusterOperationStatus_PENDING,
				StateStartTime: timestamppb.New(now),
			},
			{
				State:          pb.ClusterOperationStatus_RUNNING,
				StateStartTime: timestamppb.Now(),
			},
		}

		updatedNodeGroup, err := mutateObject(ctx, s.storage, fqn, func(obj *pb.NodeGroup) error {
			if obj.NodeGroupConfig == nil {
				obj.NodeGroupConfig = &pb.InstanceGroupConfig{}
			}
			obj.NodeGroupConfig.NumInstances = req.Size
			obj.NodeGroupConfig.InstanceNames = nil
			return nil
		})
		if err != nil {
			if status.Code(err) == codes.NotFound {
				if nodeGroup.NodeGroupConfig == nil {
					nodeGroup.NodeGroupConfig = &pb.InstanceGroupConfig{}
				}
				nodeGroup.NodeGroupConfig.NumInstances = req.Size
				nodeGroup.NodeGroupConfig.InstanceNames = nil
				if err := s.storage.Create(ctx, fqn, nodeGroup); err != nil {
					return nil, err
				}
				updatedNodeGroup = nodeGroup
			} else {
				return nil, err
			}
		}

		_, err = mutateObject(ctx, s.storage, clusterFQN, func(c *pb.Cluster) error {
			for _, group := range c.GetConfig().GetAuxiliaryNodeGroups() {
				if group.GetNodeGroupId() == name.NodeGroupID || group.GetNodeGroup().GetName() == fqn {
					if group.GetNodeGroup() == nil {
						group.NodeGroup = &pb.NodeGroup{}
					}
					if group.GetNodeGroup().GetNodeGroupConfig() == nil {
						group.GetNodeGroup().NodeGroupConfig = &pb.InstanceGroupConfig{}
					}
					cfg := group.GetNodeGroup().GetNodeGroupConfig()
					cfg.NumInstances = req.Size
					instanceNames := []string{}
					for i := int32(0); i < req.Size; i++ {
						instanceNames = append(instanceNames, fmt.Sprintf("%s-%s-%d", name.Cluster.ClusterName, name.NodeGroupID, i))
					}
					cfg.InstanceNames = instanceNames
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}

		return updatedNodeGroup, nil
	})
}
