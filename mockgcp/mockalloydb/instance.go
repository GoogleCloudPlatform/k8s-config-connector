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

package mockalloydb

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"

	"google.golang.org/genproto/googleapis/longrunning"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"

	pb "cloud.google.com/go/alloydb/apiv1beta/alloydbpb"
	ncpb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/networkconnectivity/v1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/pkg/storage"
)

const alloydbPSCServiceClass = "google-cloud-alloydb"

func (s *AlloyDBAdminV1) GetInstance(ctx context.Context, req *pb.GetInstanceRequest) (*pb.Instance, error) {
	name, err := s.parseInstanceName(req.Name)
	if err != nil {
		return nil, err
	}
	fqn := name.String()

	obj := &pb.Instance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, status.Errorf(codes.NotFound, "Resource '%s' was not found", fqn)
		}
		return nil, err
	}

	ret := sanitizeInstanceForResponse(obj)
	if ret.GetPscInstanceConfig() != nil {
		s.refreshPSCStatus(ctx, name, ret)
	}
	return ret, nil
}

func sanitizeInstanceForResponse(obj *pb.Instance) *pb.Instance {
	res := proto.Clone(obj).(*pb.Instance)
	if res.ClientConnectionConfig != nil && res.ClientConnectionConfig.SslConfig != nil {
		if res.ClientConnectionConfig.SslConfig.CaSource == pb.SslConfig_CA_SOURCE_MANAGED {
			res.ClientConnectionConfig.SslConfig.CaSource = pb.SslConfig_CA_SOURCE_UNSPECIFIED
		}
	}
	return res
}

func (s *AlloyDBAdminV1) isClusterPSCEnabled(ctx context.Context, name *instanceName) bool {
	if s == nil || s.storage == nil || name == nil || name.Project == nil {
		return false
	}
	parent := clusterName{Project: name.Project, Location: name.Location, ClusterName: name.ClusterName}
	cluster := &pb.Cluster{}
	if err := s.storage.Get(ctx, parent.String(), cluster); err != nil {
		return false
	}
	return cluster.GetPscConfig().GetPscEnabled()
}

func (s *AlloyDBAdminV1) normalizeMockNetworkPath(network string) string {
	trimmed := strings.TrimSpace(network)
	for _, prefix := range []string{
		"https://www.googleapis.com/compute/v1/",
		"https://compute.googleapis.com/compute/v1/",
		"//compute.googleapis.com/",
	} {
		trimmed = strings.TrimPrefix(trimmed, prefix)
	}
	trimmed = strings.TrimPrefix(trimmed, "/")
	parts := strings.Split(trimmed, "/")
	if len(parts) == 5 && parts[0] == "projects" && parts[2] == "global" && parts[3] == "networks" && parts[4] != "" {
		if s != nil && s.Projects != nil {
			if proj, err := s.Projects.GetProjectByIDOrNumber(parts[1]); err == nil && proj != nil {
				parts[1] = proj.ID
			}
		}
		return strings.Join(parts, "/")
	}
	return trimmed
}

func (s *AlloyDBAdminV1) findMatchingServiceConnectionPolicy(ctx context.Context, location, consumerNetwork string) string {
	if s == nil || s.storage == nil || consumerNetwork == "" {
		return ""
	}
	normalizedTargetNet := s.normalizeMockNetworkPath(consumerNetwork)
	parts := strings.Split(normalizedTargetNet, "/")
	prefix := ""
	if len(parts) == 5 && parts[0] == "projects" {
		prefix = fmt.Sprintf("projects/%s/locations/%s/serviceConnectionPolicies/", parts[1], location)
	}

	var matchedName string
	scpKind := (&ncpb.ServiceConnectionPolicy{}).ProtoReflect().Descriptor()
	_ = s.storage.List(ctx, scpKind, storage.ListOptions{Prefix: prefix}, func(msg proto.Message) error {
		scp, ok := msg.(*ncpb.ServiceConnectionPolicy)
		if !ok {
			return nil
		}
		if prefix == "" && !strings.Contains(scp.GetName(), "/locations/"+location+"/serviceConnectionPolicies/") {
			return nil
		}
		if scp.GetServiceClass() == alloydbPSCServiceClass && s.normalizeMockNetworkPath(scp.GetNetwork()) == normalizedTargetNet {
			matchedName = scp.GetName()
		}
		return nil
	})
	return matchedName
}

func (s *AlloyDBAdminV1) normalizePSCConfigInputs(obj *pb.Instance) {
	if obj.PscInstanceConfig == nil {
		return
	}
	if len(obj.PscInstanceConfig.AllowedConsumerProjects) > 0 {
		seen := make(map[string]bool, len(obj.PscInstanceConfig.AllowedConsumerProjects))
		deduped := make([]string, 0, len(obj.PscInstanceConfig.AllowedConsumerProjects))
		for _, p := range obj.PscInstanceConfig.AllowedConsumerProjects {
			resolved := strings.TrimPrefix(strings.TrimSpace(p), "projects/")
			if s != nil && s.Projects != nil {
				if proj, err := s.Projects.GetProjectByIDOrNumber(resolved); err == nil && proj != nil {
					resolved = strconv.FormatInt(proj.Number, 10)
				}
			}
			if !seen[resolved] {
				seen[resolved] = true
				deduped = append(deduped, resolved)
			}
		}
		obj.PscInstanceConfig.AllowedConsumerProjects = deduped
	}
	if len(obj.PscInstanceConfig.PscAutoConnections) > 0 {
		type connKey struct {
			project string
			network string
		}
		seen := make(map[connKey]bool, len(obj.PscInstanceConfig.PscAutoConnections))
		deduped := make([]*pb.Instance_PscAutoConnectionConfig, 0, len(obj.PscInstanceConfig.PscAutoConnections))
		for _, ac := range obj.PscInstanceConfig.PscAutoConnections {
			if ac == nil {
				continue
			}
			projID := strings.TrimPrefix(strings.TrimSpace(ac.GetConsumerProject()), "projects/")
			if s != nil && s.Projects != nil && projID != "" {
				if proj, err := s.Projects.GetProjectByIDOrNumber(projID); err == nil && proj != nil {
					projID = proj.ID
				}
			}
			netPath := s.normalizeMockNetworkPath(ac.GetConsumerNetwork())
			key := connKey{project: projID, network: netPath}
			if seen[key] {
				continue
			}
			seen[key] = true
			cloned := proto.CloneOf(ac)
			cloned.ConsumerProject = projID
			cloned.ConsumerNetwork = netPath
			deduped = append(deduped, cloned)
		}
		obj.PscInstanceConfig.PscAutoConnections = deduped
	}
}

func (s *AlloyDBAdminV1) refreshPSCStatus(ctx context.Context, name *instanceName, obj *pb.Instance) {
	if obj.PscInstanceConfig == nil {
		return
	}
	dnsEnabled := obj.PscInstanceConfig.PscAutoDnsState != pb.Instance_PSC_AUTO_DNS_STATE_DISABLED
	policyEnabled := obj.PscInstanceConfig.PscAutoConnectionPolicyState != pb.Instance_PscInstanceConfig_DISABLED

	hasActiveConnection := false
	matchedPolicyName := ""
	for _, ac := range obj.PscInstanceConfig.PscAutoConnections {
		policyName := s.findMatchingServiceConnectionPolicy(ctx, name.Location, ac.GetConsumerNetwork())
		if policyName != "" {
			ac.ConsumerNetworkStatus = "VALID"
			ac.Status = "ACTIVE"
			ac.IpAddress = "10.0.0.2"
			hasActiveConnection = true
			if policyEnabled && matchedPolicyName == "" {
				matchedPolicyName = policyName
			}
		} else {
			ac.ConsumerNetworkStatus = "CONNECTION_POLICY_MISSING"
			ac.Status = ""
			ac.IpAddress = ""
		}
	}

	info := &pb.Instance_PscInstanceInfo{
		EffectivePscAutoDnsEnabled:       dnsEnabled,
		EffectivePscAutoConnectionPolicy: policyEnabled,
		ServiceConnectionPolicy:          matchedPolicyName,
	}
	if dnsEnabled && hasActiveConnection {
		info.PscAutoDnsNames = []string{
			fmt.Sprintf("00000000-0000-0000-0000-000000000001.00000000-0000-0000-0000-000000000001.%s.alloydb.goog.", name.Location),
		}
	}
	obj.PscInstanceInfo = info
}

func (s *AlloyDBAdminV1) setInstanceFields(ctx context.Context, name *instanceName, obj *pb.Instance) {
	// Set default values to optional fields when unset.
	if obj.ActivationPolicy == pb.Instance_ACTIVATION_POLICY_UNSPECIFIED {
		obj.ActivationPolicy = pb.Instance_ALWAYS
	}
	if obj.ClientConnectionConfig == nil {
		obj.ClientConnectionConfig = &pb.Instance_ClientConnectionConfig{
			SslConfig: &pb.SslConfig{
				SslMode: pb.SslConfig_ENCRYPTED_ONLY,
			},
		}
	}
	if obj.GcaConfig == nil {
		obj.GcaConfig = &pb.GCAInstanceConfig{}
	}
	if obj.GeminiConfig == nil {
		obj.GeminiConfig = &pb.GeminiInstanceConfig{}
	}
	if obj.ObservabilityConfig == nil {
		obj.ObservabilityConfig = &pb.Instance_ObservabilityInstanceConfig{}
		obj.ObservabilityConfig.Enabled = PtrTo(false)
	}

	obsEnabled := obj.ObservabilityConfig != nil &&
		obj.ObservabilityConfig.Enabled != nil &&
		*obj.ObservabilityConfig.Enabled
	if !obsEnabled {
		applyDefaultInsightsConfig(obj)
	} else {
		obj.QueryInsightsConfig = &pb.Instance_QueryInsightsInstanceConfig{}
	}

	// Set Observability Defaults (Enabled State)
	if obj.ObservabilityConfig.MaxQueryStringLength == nil {
		obj.ObservabilityConfig.MaxQueryStringLength = PtrTo(int32(10240))
	}
	if obj.ObservabilityConfig.PreserveComments == nil {
		obj.ObservabilityConfig.PreserveComments = PtrTo(false)
	}
	// Note: QPM defaults to 5 when Obs is enabled!
	if obj.ObservabilityConfig.QueryPlansPerMinute == nil {
		obj.ObservabilityConfig.QueryPlansPerMinute = PtrTo(int32(20))
	}
	if obj.ObservabilityConfig.RecordApplicationTags == nil {
		obj.ObservabilityConfig.RecordApplicationTags = PtrTo(false)
	}
	if obj.ObservabilityConfig.TrackActiveQueries == nil {
		obj.ObservabilityConfig.TrackActiveQueries = PtrTo(false)
	}
	if obj.ObservabilityConfig.TrackClientAddress == nil {
		obj.ObservabilityConfig.TrackClientAddress = PtrTo(false)
	}
	if obj.ObservabilityConfig.TrackWaitEventTypes == nil {
		obj.ObservabilityConfig.TrackWaitEventTypes = PtrTo(true)
	}
	if obj.ObservabilityConfig.TrackWaitEvents == nil {
		obj.ObservabilityConfig.TrackWaitEvents = PtrTo(true)
	}
	if obj.ObservabilityConfig.AssistiveExperiencesEnabled == nil {
		obj.ObservabilityConfig.AssistiveExperiencesEnabled = PtrTo(false)
	}
	if obj.InstanceType != pb.Instance_READ_POOL &&
		obj.AvailabilityType == pb.Instance_AVAILABILITY_TYPE_UNSPECIFIED {
		obj.AvailabilityType = pb.Instance_REGIONAL
	}
	if obj.ConnectionPoolConfig != nil && obj.ConnectionPoolConfig.Enabled {
		obj.ConnectionPoolConfig.PoolerCount = 1
	}

	// Set output-only fields.
	now := timestamppb.Now()
	obj.CreateTime = now
	obj.UpdateTime = now
	isPSC := s.isClusterPSCEnabled(ctx, name) || obj.GetPscInstanceConfig() != nil
	if isPSC {
		obj.IpAddress = ""
		if obj.PscInstanceConfig == nil {
			obj.PscInstanceConfig = &pb.Instance_PscInstanceConfig{}
		}
	} else {
		obj.IpAddress = "10.1.2.3"
	}
	obj.State = pb.Instance_READY
	obj.Uid = "12345678"
	if obj.InstanceType != pb.Instance_READ_POOL {
		obj.WritableNode = &pb.Instance_Node{
			ZoneId: fmt.Sprintf("%v-b", name.Location),
		}
		if obj.AvailabilityType != pb.Instance_ZONAL {
			obj.Nodes = []*pb.Instance_Node{
				{
					ZoneId: fmt.Sprintf("%v-c", name.Location),
				},
			}
		}
	}
	if obj.NetworkConfig != nil && obj.NetworkConfig.EnableOutboundPublicIp {
		obj.OutboundPublicIpAddresses = []string{
			"35.228.195.235",
			"34.88.204.106",
		}
	}
	if obj.NetworkConfig != nil && obj.NetworkConfig.EnablePublicIp {
		obj.PublicIpAddress = "34.88.151.45"
	}
	if isPSC {
		obj.PscInstanceConfig.ServiceAttachmentLink = fmt.Sprintf("https://www.googleapis.com/compute/v1/projects/tenant-project/regions/%s/serviceAttachments/alloydb-psc-sa", name.Location)
		obj.PscInstanceConfig.PscDnsName = fmt.Sprintf("00000000-0000-0000-0000-000000000001.00000000-0000-0000-0000-000000000001.%s.alloydb-psc.goog.", name.Location)
		s.normalizePSCConfigInputs(obj)
		s.refreshPSCStatus(ctx, name, obj)
	}
}

func (s *AlloyDBAdminV1) CreateInstance(ctx context.Context, req *pb.CreateInstanceRequest) (*longrunning.Operation, error) {
	reqName := req.Parent + "/instances/" + req.GetInstanceId()
	name, err := s.parseInstanceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.CloneOf(req.Instance)
	obj.Name = fqn
	log.Printf("vkanishk: Creating instance with name: %s", fqn)
	s.setInstanceFields(ctx, name, obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "create")
	return s.operations.StartLRO(ctx, name.ProjectAndLocation(), metadata, func() (proto.Message, error) {
		result := sanitizeInstanceForResponse(obj)
		metadata.EndTime = timestamppb.Now()
		return result, nil
	})
}

func (s *AlloyDBAdminV1) CreateSecondaryInstance(ctx context.Context, req *pb.CreateSecondaryInstanceRequest) (*longrunning.Operation, error) {
	reqName := req.Parent + "/instances/" + req.GetInstanceId()
	name, err := s.parseInstanceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := proto.CloneOf(req.Instance)
	obj.Name = fqn
	s.setInstanceFields(ctx, name, obj)

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "createsecondary")
	return s.operations.StartLRO(ctx, name.ProjectAndLocation(), metadata, func() (proto.Message, error) {
		result := sanitizeInstanceForResponse(obj)
		metadata.EndTime = timestamppb.Now()
		return result, nil
	})
}

func (s *AlloyDBAdminV1) UpdateInstance(ctx context.Context, req *pb.UpdateInstanceRequest) (*longrunning.Operation, error) {
	reqName := req.GetInstance().GetName()

	name, err := s.parseInstanceName(reqName)
	if err != nil {
		return nil, err
	}

	fqn := name.String()
	obj := &pb.Instance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// Required. A list of fields to be updated in this request.
	paths := req.GetUpdateMask().GetPaths()

	// TODO: Some sort of helper for fieldmask?
	for _, path := range paths {
		topLevelField := strings.Split(path, ".")[0]
		switch topLevelField {
		case "labels":
			obj.Labels = req.Instance.GetLabels()
		case "annotations":
			obj.Annotations = req.Instance.GetAnnotations()
		case "displayName":
			obj.DisplayName = req.Instance.GetDisplayName()
		case "gceZone":
			obj.GceZone = req.Instance.GetGceZone()
		case "databaseFlags":
			obj.DatabaseFlags = req.Instance.GetDatabaseFlags()
		case "availabilityType":
			obj.AvailabilityType = req.Instance.GetAvailabilityType()
		case "connectionPoolConfig":
			obj.ConnectionPoolConfig = req.Instance.GetConnectionPoolConfig()
			if obj.ConnectionPoolConfig != nil && obj.ConnectionPoolConfig.Enabled {
				obj.ConnectionPoolConfig.PoolerCount = 1
			}
		case "readPoolConfig":
			obj.ReadPoolConfig = req.Instance.GetReadPoolConfig()
		case "machineConfig":
			obj.MachineConfig = req.Instance.GetMachineConfig()
		case "pscInstanceConfig":
			if obj.PscInstanceConfig == nil {
				obj.PscInstanceConfig = &pb.Instance_PscInstanceConfig{}
			}
			switch path {
			case "pscInstanceConfig.allowedConsumerProjects":
				obj.PscInstanceConfig.AllowedConsumerProjects = req.Instance.GetPscInstanceConfig().GetAllowedConsumerProjects()
			case "pscInstanceConfig.pscInterfaceConfigs":
				obj.PscInstanceConfig.PscInterfaceConfigs = req.Instance.GetPscInstanceConfig().GetPscInterfaceConfigs()
			case "pscInstanceConfig.pscAutoConnections":
				obj.PscInstanceConfig.PscAutoConnections = req.Instance.GetPscInstanceConfig().GetPscAutoConnections()
			case "pscInstanceConfig.pscAutoDnsState":
				obj.PscInstanceConfig.PscAutoDnsState = req.Instance.GetPscInstanceConfig().GetPscAutoDnsState()
			case "pscInstanceConfig.pscAutoConnectionPolicyState":
				obj.PscInstanceConfig.PscAutoConnectionPolicyState = req.Instance.GetPscInstanceConfig().GetPscAutoConnectionPolicyState()
			default:
				obj.PscInstanceConfig = req.Instance.GetPscInstanceConfig()
			}
		case "networkConfig":
			obj.NetworkConfig = req.Instance.GetNetworkConfig()
		case "observabilityConfig":
			obj.ObservabilityConfig = req.Instance.GetObservabilityConfig()
		case "queryInsightsConfig":
			obj.QueryInsightsConfig = req.Instance.GetQueryInsightsConfig()
		case "clientConnectionConfig", "client_connection_config",
			"client_connection_config.require_connectors", "clientConnectionConfig.requireConnectors",
			"client_connection_config.ssl_config", "clientConnectionConfig.sslConfig",
			"client_connection_config.ssl_config.ssl_mode", "clientConnectionConfig.sslConfig.sslMode",
			"client_connection_config.ssl_config.ca_source", "clientConnectionConfig.sslConfig.caSource":
			if obj.ClientConnectionConfig == nil {
				obj.ClientConnectionConfig = &pb.Instance_ClientConnectionConfig{}
			}
			reqConn := req.Instance.GetClientConnectionConfig()
			if reqConn != nil {
				switch path {
				case "clientConnectionConfig", "client_connection_config":
					obj.ClientConnectionConfig = proto.CloneOf(reqConn)
				case "client_connection_config.require_connectors", "clientConnectionConfig.requireConnectors":
					obj.ClientConnectionConfig.RequireConnectors = reqConn.GetRequireConnectors()
				case "client_connection_config.ssl_config", "clientConnectionConfig.sslConfig":
					obj.ClientConnectionConfig.SslConfig = proto.CloneOf(reqConn.GetSslConfig())
				case "client_connection_config.ssl_config.ssl_mode", "clientConnectionConfig.sslConfig.sslMode":
					if obj.ClientConnectionConfig.SslConfig == nil {
						obj.ClientConnectionConfig.SslConfig = &pb.SslConfig{}
					}
					if reqConn.GetSslConfig() != nil {
						obj.ClientConnectionConfig.SslConfig.SslMode = reqConn.GetSslConfig().GetSslMode()
					}
				case "client_connection_config.ssl_config.ca_source", "clientConnectionConfig.sslConfig.caSource":
					if obj.ClientConnectionConfig.SslConfig == nil {
						obj.ClientConnectionConfig.SslConfig = &pb.SslConfig{}
					}
					if reqConn.GetSslConfig() != nil {
						obj.ClientConnectionConfig.SslConfig.CaSource = reqConn.GetSslConfig().GetCaSource()
					}
				default:
					proto.Merge(obj.ClientConnectionConfig, reqConn)
				}
			}
		default:
			return nil, status.Errorf(codes.InvalidArgument, "update_mask path %q not supported by mockgcp", path)
		}
	}

	// Re-apply defaults/output-only fields
	s.setInstanceFields(ctx, name, obj)

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "update")
	return s.operations.StartLRO(ctx, name.ProjectAndLocation(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()
		result := sanitizeInstanceForResponse(obj)
		return result, nil
	})
}

func (s *AlloyDBAdminV1) DeleteInstance(ctx context.Context, req *pb.DeleteInstanceRequest) (*longrunning.Operation, error) {
	name, err := s.parseInstanceName(req.Name)
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	oldObj := &pb.Instance{}
	if err := s.storage.Get(ctx, fqn, oldObj); err != nil {
		return nil, err
	}
	if oldObj.InstanceType == pb.Instance_PRIMARY {
		parentObj := &pb.Cluster{}
		parent := clusterName{Project: name.Project, Location: name.Location, ClusterName: name.ClusterName}
		if err := s.storage.Get(ctx, parent.String(), parentObj); err != nil {
			return nil, err
		}

		// Explicitly set the primaryConfig to empty struct if it was non-nil.
		if parentObj.PrimaryConfig != nil {
			parentObj.PrimaryConfig = &pb.Cluster_PrimaryConfig{}
		}
		if err := s.storage.Update(ctx, parent.String(), parentObj); err != nil {
			return nil, err
		}
	}

	if err := s.storage.Delete(ctx, fqn, oldObj); err != nil {
		return nil, err
	}

	metadata := constructOperationMetadata(fqn, "delete")
	return s.operations.StartLRO(ctx, name.ProjectAndLocation(), metadata, func() (proto.Message, error) {
		metadata.EndTime = timestamppb.Now()

		result := &emptypb.Empty{}
		return result, nil
	})
}

func applyDefaultInsightsConfig(obj *pb.Instance) {
	if obj.QueryInsightsConfig == nil {
		obj.QueryInsightsConfig = &pb.Instance_QueryInsightsInstanceConfig{
			QueryPlansPerMinute:   PtrTo(uint32(5)),
			QueryStringLength:     uint32(1024),
			RecordApplicationTags: PtrTo(false),
			RecordClientAddress:   PtrTo(false),
		}
	}
}
