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

package mocksql

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/fields"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/common/projects"
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/mockgcp/cloud/sql/v1beta4"
	"github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/mocks"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type sqlInstancesService struct {
	*MockService
	pb.UnimplementedSqlInstancesServiceServer
}

func (s *sqlInstancesService) Get(ctx context.Context, req *pb.SqlInstancesGetRequest) (*pb.DatabaseInstance, error) {
	name, err := s.buildInstanceName(req.GetProject(), req.GetInstance())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.DatabaseInstance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	return obj, nil
}

func (s *sqlInstancesService) Clone(ctx context.Context, req *pb.SqlInstancesCloneRequest) (*pb.Operation, error) {
	sourceFQN, err := s.buildInstanceName(req.GetProject(), req.GetInstance())
	if err != nil {
		return nil, err
	}

	source := &pb.DatabaseInstance{}
	if err := s.storage.Get(ctx, sourceFQN.String(), source); err != nil {
		return nil, err
	}

	cloneName := req.Body.CloneContext.DestinationInstanceName
	clone := proto.CloneOf(source)
	clone.Name = cloneName

	// the REAL SQL instance server handles setting maintenanceVersion (likely thhrough	subsequent patch calls).
	// As a hack we empty this out but should revisit and add a separate patch call after the insert.
	clone.MaintenanceVersion = ""

	insertReq := &pb.SqlInstancesInsertRequest{
		Project: req.GetProject(),
		Body:    clone,
	}

	insertOp, err := s.Insert(ctx, insertReq)
	if err != nil {
		return nil, err
	}

	cloneOp := &pb.Operation{
		TargetProject: insertOp.TargetProject,
		OperationType: pb.Operation_CLONE,
	}

	return s.operations.startLRO(ctx, cloneOp, clone, func() (proto.Message, error) {
		return clone, nil
	})
}

func (s *sqlInstancesService) Insert(ctx context.Context, req *pb.SqlInstancesInsertRequest) (*pb.Operation, error) {
	name, err := s.buildInstanceName(req.GetProject(), req.GetBody().GetName())
	if err != nil {
		return nil, err
	}

	if maintenanceVersion := req.GetBody().GetMaintenanceVersion(); maintenanceVersion != "" {
		return nil, status.Errorf(codes.InvalidArgument, "Invalid request: Maintenance version (%s) must not be set.", maintenanceVersion)
	}
	if req.GetBody().GetSettings().GetIpConfiguration().GetPscConfig().GetNetworkAttachmentUri() != "" {
		return nil, status.Errorf(codes.InvalidArgument, "Invalid request: Network attachment used for Private Service Connect interfaces can not be assigned with instance creation. Please create a Private Service Connect enabled instance first and then assign the network attachment.")
	}

	fqn := name.String()
	now := time.Now()

	obj := proto.CloneOf(req.GetBody())
	obj.Name = name.InstanceName
	obj.Project = name.Project.ID

	obj.SelfLink = fmt.Sprintf("https://sqladmin.googleapis.com/sql/v1beta4/projects/%s/instances/%s",
		name.Project.ID, name.InstanceName)
	obj.ConnectionName = obj.Project + ":" + obj.Region + ":" + obj.Name
	obj.CreateTime = timestamppb.New(now)

	if err := setDatabaseVersionDefaults(obj); err != nil {
		return nil, err
	}

	// By default, allocate a public IP for the instance.
	shouldAllocatePublicIP := true
	// By default, do not allocate a private IP for the instance.
	shouldAllocatePrivateIP := false

	ipConfigurationSpecified := obj.Settings != nil && obj.Settings.IpConfiguration != nil
	ipv4Specified := ipConfigurationSpecified && obj.Settings.IpConfiguration.Ipv4Enabled != nil

	if ipv4Specified && !obj.Settings.IpConfiguration.Ipv4Enabled.Value {
		shouldAllocatePublicIP = false
	}
	if ipConfigurationSpecified && obj.Settings.IpConfiguration.PrivateNetwork != "" {
		shouldAllocatePrivateIP = true
	}

	if shouldAllocatePublicIP {
		obj.IpAddresses = []*pb.IpMapping{
			{
				IpAddress: "10.10.10.10",
				Type:      pb.SqlIpAddressType_PRIMARY,
			},
		}
		if isPostgres(obj) {
			obj.IpAddresses = append(obj.IpAddresses, &pb.IpMapping{
				IpAddress: "10.10.10.11",
				Type:      pb.SqlIpAddressType_OUTGOING,
			})
		}
	}

	if shouldAllocatePrivateIP {
		obj.IpAddresses = append(obj.IpAddresses, &pb.IpMapping{
			IpAddress: "192.168.0.3",
			Type:      pb.SqlIpAddressType_PRIVATE,
		})
	}
	obj.Kind = "sql#instance"

	obj.BackendType = pb.SqlBackendType_SECOND_GEN

	if obj.SqlNetworkArchitecture == nil {
		obj.SqlNetworkArchitecture = pb.DatabaseInstance_NEW_NETWORK_ARCHITECTURE.Enum()
	}
	obj.State = pb.DatabaseInstance_RUNNABLE

	obj.ServerCaCert = &pb.SslCert{
		CertSerialNumber: "0",
		Cert:             "-----BEGIN CERTIFICATE-----\n-----END CERTIFICATE-----\n",
		CommonName:       "common-name",
		CreateTime:       timestamppb.New(now),
		ExpirationTime:   timestamppb.New(now.Add(time.Hour * 24 * 365)),
		Sha1Fingerprint:  "12345678",
		Instance:         name.InstanceName,
		Kind:             "sql#sslCert",
	}

	obj.ServiceAccountEmailAddress = fmt.Sprintf("p%d-abcdef@gcp-sa-cloud-sql.iam.gserviceaccount.com", name.Project.Number)

	populateDefaults(obj)

	obj.GceZone = obj.Settings.LocationPreference.Zone

	if obj.DnsName == nil && (isCustomServerCA(obj) || obj.Settings.GetIpConfiguration().GetPscConfig().GetPscEnabled()) {
		obj.DnsName = PtrTo(name.InstanceName + ".example." + obj.Region + ".sql.goog.")
	}

	obj.Settings.SettingsVersion = wrapperspb.Int64(1)

	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := validateDatabaseInstance(obj); err != nil {
		return nil, err
	}

	obj.ReplicationCluster = nil

	if err := s.storage.Create(ctx, fqn, obj); err != nil {
		return nil, err
	}

	// TODO: Move to workflow
	{
		bypassUserCreation := obj.InstanceType == pb.SqlInstanceType_READ_REPLICA_INSTANCE && isMysql8OrAbove(obj)
		if !bypassUserCreation {
			if isMysql(obj) {
				if _, err := s.users.Insert(ctx, &pb.SqlUsersInsertRequest{
					Instance: name.InstanceName,
					Project:  name.Project.ID,
					Body: &pb.User{
						Name: "root",
						Host: "%",
					},
				}); err != nil {
					return nil, fmt.Errorf("creating root user: %w", err)
				}
			} else if isSqlServer(obj) {
				users := []*pb.User{
					{
						Name: "##MS_PolicyEventProcessingLogin##",
						UserDetails: &pb.User_SqlserverUserDetails{
							SqlserverUserDetails: &pb.SqlServerUserDetails{
								Disabled: true,
							},
						},
					},
					{
						Name: "##MS_PolicyTsqlExecutionLogin##",
						UserDetails: &pb.User_SqlserverUserDetails{
							SqlserverUserDetails: &pb.SqlServerUserDetails{
								Disabled: true,
							},
						},
					},
					{
						Name: "sqlserver",
						UserDetails: &pb.User_SqlserverUserDetails{
							SqlserverUserDetails: &pb.SqlServerUserDetails{
								ServerRoles: []string{"CustomerDbRootRole"},
							},
						},
					},
				}

				for _, user := range users {
					if _, err := s.users.Insert(ctx, &pb.SqlUsersInsertRequest{
						Instance: name.InstanceName,
						Project:  name.Project.ID,
						Body:     user,
					}); err != nil {
						return nil, fmt.Errorf("creating initial user: %w", err)
					}
				}
			} else if isPostgres(obj) {
				if _, err := s.users.Insert(ctx, &pb.SqlUsersInsertRequest{
					Instance: name.InstanceName,
					Project:  name.Project.ID,
					Body: &pb.User{
						Name: "postgres",
						PasswordPolicy: &pb.UserPasswordValidationPolicy{
							Status: &pb.PasswordStatus{},
						},
					},
				}); err != nil {
					return nil, fmt.Errorf("creating postgres user: %w", err)
				}
			}
		}

		if err := s.ensureMasterReflectsReplica(ctx, *name, nil, obj); err != nil {
			return nil, fmt.Errorf("ensuring master reflects replica: %w", err)
		}
	}

	op := &pb.Operation{
		TargetProject: name.Project.ID,
		OperationType: pb.Operation_CREATE,
	}
	if obj.InstanceType == pb.SqlInstanceType_READ_REPLICA_INSTANCE {
		op.OperationType = pb.Operation_CREATE_REPLICA
	}

	return s.operations.startLRO(ctx, op, obj, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *sqlInstancesService) ensureMasterReflectsReplica(ctx context.Context, name InstanceName, oldInstance *pb.DatabaseInstance, newInstance *pb.DatabaseInstance) error {
	// If this is a replica instance, we also need to update the master instance to add the replica name.

	newMasterInstanceName := ""
	if newInstance != nil {
		newMasterInstanceName = newInstance.MasterInstanceName
	}

	oldMasterInstanceName := ""
	if oldInstance != nil {
		oldMasterInstanceName = oldInstance.MasterInstanceName
	}

	if newMasterInstanceName != "" && newMasterInstanceName != oldMasterInstanceName {
		masterName := name

		tokens := strings.Split(newMasterInstanceName, ":")
		if len(tokens) >= 2 {
			masterName.Project = &projects.ProjectData{ID: tokens[0]}
			masterName.InstanceName = tokens[1]
		} else {
			masterName.InstanceName = tokens[0]
		}

		masterFQN := masterName.String()

		master := &pb.DatabaseInstance{}
		if err := s.storage.Get(ctx, masterFQN, master); err != nil {
			return fmt.Errorf("getting old master instance: %w", err)
		}

		shouldUpdate := false

		replicaName := name.InstanceName
		if name.Project.ID != masterName.Project.ID {
			replicaName = name.Project.ID + ":" + name.InstanceName
		}

		// Add to replicaNames
		{
			found := false
			for _, s := range master.ReplicaNames {
				if s == replicaName {
					found = true
				}
			}
			if !found {
				master.ReplicaNames = append(master.ReplicaNames, replicaName)
				shouldUpdate = true
			}
		}

		if shouldUpdate {
			if err := s.storage.Update(ctx, masterFQN, master); err != nil {
				return fmt.Errorf("updating old master instance: %w", err)
			}
		}
	}

	if oldMasterInstanceName != "" && newMasterInstanceName != oldMasterInstanceName {
		masterName := name

		tokens := strings.Split(oldMasterInstanceName, ":")
		if len(tokens) >= 2 {
			masterName.Project = &projects.ProjectData{ID: tokens[0]}
			masterName.InstanceName = tokens[1]
		} else {
			masterName.InstanceName = tokens[0]
		}

		masterFQN := masterName.String()

		master := &pb.DatabaseInstance{}
		if err := s.storage.Get(ctx, masterFQN, master); err != nil {
			return fmt.Errorf("getting old master instance: %w", err)
		}

		shouldUpdate := false

		// Remove from replicaNames
		{
			var keep []string
			replicaName := name.InstanceName
			if name.Project.ID != masterName.Project.ID {
				replicaName = name.Project.ID + ":" + name.InstanceName
			}

			for _, s := range master.ReplicaNames {
				if s == replicaName {
					continue
				}
				keep = append(keep, s)
			}
			if len(keep) != len(master.ReplicaNames) {
				master.ReplicaNames = keep
				shouldUpdate = true
			}
		}

		if shouldUpdate {
			if err := s.storage.Update(ctx, masterFQN, master); err != nil {
				return fmt.Errorf("updating old master instance: %w", err)
			}
		}
	}

	return nil
}

func setDefaultInt64(pp **wrapperspb.Int64Value, defaultValue int64) {
	if *pp == nil {
		*pp = &wrapperspb.Int64Value{
			Value: defaultValue,
		}
	}
}

func setDefaultInt32(pp **wrapperspb.Int32Value, defaultValue int32) {
	if *pp == nil {
		*pp = &wrapperspb.Int32Value{
			Value: defaultValue,
		}
	}
}

func setDefaultBool(pp **wrapperspb.BoolValue, defaultValue bool) {
	if *pp == nil {
		*pp = &wrapperspb.BoolValue{
			Value: defaultValue,
		}
	}
}

func currentMaintenanceVersion(databaseVersion pb.SqlDatabaseVersion) (string, error) {
	switch databaseVersion {
	case pb.SqlDatabaseVersion_MYSQL_5_7:
		return "MYSQL_5_7_44.R20231105.01_03", nil

	case pb.SqlDatabaseVersion_MYSQL_8_0:
		return "MYSQL_8_0_41.R20251004.01_07", nil

	case pb.SqlDatabaseVersion_MYSQL_8_4:
		return "MYSQL_8_4_7.R20251004.01_24", nil

	case pb.SqlDatabaseVersion_SQLSERVER_2017_EXPRESS:
		return "SQLSERVER_2017_EXPRESS_CU31_GDR.R20231029.00_02", nil

	case pb.SqlDatabaseVersion_SQLSERVER_2019_EXPRESS:
		return "SQLSERVER_2019_EXPRESS_CU26.R20240501.00_05", nil

	case pb.SqlDatabaseVersion_SQLSERVER_2022_EXPRESS:
		return "SQLSERVER_2022_EXPRESS_CU19_GDR.R20251019.02_03", nil

	case pb.SqlDatabaseVersion_POSTGRES_9_6:
		return "POSTGRES_9_6_24.R20250302.00_31", nil

	case pb.SqlDatabaseVersion_POSTGRES_15:
		return "POSTGRES_15_7.R20240514.00_12", nil

	case pb.SqlDatabaseVersion_POSTGRES_16:
		return "POSTGRES_16_3.R20240527.01_10", nil
	default:
		return "", fmt.Errorf("database version %s not yet supported by mock", databaseVersion)
	}
}

// TODO: Match the data with the latest default values.
func setDatabaseVersionDefaults(obj *pb.DatabaseInstance) error {
	switch obj.DatabaseVersion {
	case pb.SqlDatabaseVersion_MYSQL_5_7:
		obj.DatabaseInstalledVersion = "MYSQL_5_7_44"
		obj.UpgradableDatabaseVersions = []*pb.AvailableDatabaseVersion{
			{
				DisplayName:  asRef("MySQL 8.0"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.18"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_18"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.26"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_26"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.27"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_27"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.28"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_28"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.29"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_29"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.30"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_30"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.31"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_31"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.32"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_32"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.33"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_33"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.34"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_34"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.35"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_35"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.36"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_36"),
			},
			{
				DisplayName:  asRef("MySQL 8.0.37"),
				MajorVersion: asRef("MYSQL_8_0"),
				Name:         asRef("MYSQL_8_0_37"),
			},
		}

	case pb.SqlDatabaseVersion_MYSQL_8_0:
		obj.DatabaseInstalledVersion = "MYSQL_8_0_41"
		for _, version := range availableDatabaseVersions {
			if !strings.HasPrefix(version.Version, "8.0.") {
				continue
			}
			displayName := "MySQL " + version.Version
			name := "MYSQL_" + strings.ReplaceAll(version.Version, ".", "_")
			majorVersion := "MYSQL_8_0"
			availableDatabaseVersion := &pb.AvailableDatabaseVersion{
				DisplayName:  &displayName,
				MajorVersion: &majorVersion,
				Name:         &name,
			}
			if name == obj.DatabaseInstalledVersion {
				continue
			}
			obj.UpgradableDatabaseVersions = append(obj.UpgradableDatabaseVersions, availableDatabaseVersion)
		}

		// We also advertise upgrade to MySQL 8.4
		obj.UpgradableDatabaseVersions = append(obj.UpgradableDatabaseVersions, &pb.AvailableDatabaseVersion{
			DisplayName:  asRef("MySQL 8.4"),
			MajorVersion: asRef("MYSQL_8_4"),
			Name:         asRef("MYSQL_8_4"),
		})

	case pb.SqlDatabaseVersion_MYSQL_8_4:
		obj.DatabaseInstalledVersion = "MYSQL_8_4_7"
		obj.UpgradableDatabaseVersions = nil
		if obj.Settings == nil {
			obj.Settings = &pb.Settings{}
		}
		// 8.4 defaults to ENTERPRISE_PLUS edition
		if obj.Settings.Edition == pb.Settings_EDITION_UNSPECIFIED {
			obj.Settings.Edition = pb.Settings_ENTERPRISE_PLUS
		}

	case pb.SqlDatabaseVersion_SQLSERVER_2017_EXPRESS:
		obj.DatabaseInstalledVersion = "SQLSERVER_2017_EXPRESS_CU31_GDR"

	case pb.SqlDatabaseVersion_SQLSERVER_2019_EXPRESS:
		obj.DatabaseInstalledVersion = "SQLSERVER_2019_EXPRESS_CU26"
		obj.UpgradableDatabaseVersions = []*pb.AvailableDatabaseVersion{
			{
				MajorVersion: asRef("SQLSERVER_2019_STANDARD"),
				Name:         asRef("SQLSERVER_2019_STANDARD"),
				DisplayName:  asRef("SQL Server 2019 Standard"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2019_ENTERPRISE"),
				Name:         asRef("SQLSERVER_2019_ENTERPRISE"),
				DisplayName:  asRef("SQL Server 2019 Enterprise"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2019_WEB"),
				Name:         asRef("SQLSERVER_2019_WEB"),
				DisplayName:  asRef("SQL Server 2019 Web"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2022_STANDARD"),
				Name:         asRef("SQLSERVER_2022_STANDARD"),
				DisplayName:  asRef("SQL Server 2022 Standard"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2022_ENTERPRISE"),
				Name:         asRef("SQLSERVER_2022_ENTERPRISE"),
				DisplayName:  asRef("SQL Server 2022 Enterprise"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2022_EXPRESS"),
				Name:         asRef("SQLSERVER_2022_EXPRESS"),
				DisplayName:  asRef("SQL Server 2022 Express"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2022_WEB"),
				Name:         asRef("SQLSERVER_2022_WEB"),
				DisplayName:  asRef("SQL Server 2022 Web"),
			},
		}

	case pb.SqlDatabaseVersion_SQLSERVER_2022_EXPRESS:
		obj.DatabaseInstalledVersion = "SQLSERVER_2022_EXPRESS_CU19_GDR"
		obj.UpgradableDatabaseVersions = []*pb.AvailableDatabaseVersion{
			{
				MajorVersion: asRef("SQLSERVER_2022_STANDARD"),
				Name:         asRef("SQLSERVER_2022_STANDARD"),
				DisplayName:  asRef("SQL Server 2022 Standard"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2022_ENTERPRISE"),
				Name:         asRef("SQLSERVER_2022_ENTERPRISE"),
				DisplayName:  asRef("SQL Server 2022 Enterprise"),
			},
			{
				MajorVersion: asRef("SQLSERVER_2022_WEB"),
				Name:         asRef("SQLSERVER_2022_WEB"),
				DisplayName:  asRef("SQL Server 2022 Web"),
			},
		}

	case pb.SqlDatabaseVersion_POSTGRES_9_6:
		obj.DatabaseInstalledVersion = "POSTGRES_9_6"

	case pb.SqlDatabaseVersion_POSTGRES_15:
		obj.DatabaseInstalledVersion = "POSTGRES_15_7"
		obj.UpgradableDatabaseVersions = []*pb.AvailableDatabaseVersion{
			{
				MajorVersion: asRef("POSTGRES_16"),
				Name:         asRef("POSTGRES_16"),
				DisplayName:  asRef("PostgreSQL 16"),
			},
		}

	case pb.SqlDatabaseVersion_POSTGRES_16:
		obj.DatabaseInstalledVersion = "POSTGRES_16_3"
		obj.UpgradableDatabaseVersions = nil

	default:
		return fmt.Errorf("database version %s not yet supported by mock", obj.DatabaseVersion)
	}

	if obj.MaintenanceVersion == "" {
		maintenanceVersion, err := currentMaintenanceVersion(obj.DatabaseVersion)
		if err != nil {
			return err
		}
		obj.MaintenanceVersion = maintenanceVersion
	}
	return nil
}

func populateDefaults(obj *pb.DatabaseInstance) {
	isEnterprisePlus := false
	if obj.GetSettings().GetEdition() == pb.Settings_ENTERPRISE_PLUS {
		isEnterprisePlus = true
	}

	if obj.InstanceType == pb.SqlInstanceType_SQL_INSTANCE_TYPE_UNSPECIFIED {
		if obj.MasterInstanceName != "" {
			obj.InstanceType = pb.SqlInstanceType_READ_REPLICA_INSTANCE
		} else {
			obj.InstanceType = pb.SqlInstanceType_CLOUD_SQL_INSTANCE
		}
	}

	if obj.InstanceType == pb.SqlInstanceType_READ_REPLICA_INSTANCE {
		if obj.Settings == nil {
			obj.Settings = &pb.Settings{}
		}
		if obj.Settings.DatabaseReplicationEnabled == nil {
			obj.Settings.DatabaseReplicationEnabled = wrapperspb.Bool(true)
		}
		if isMysql8OrAbove(obj) && obj.ReplicaConfiguration == nil {
			obj.ReplicaConfiguration = &pb.ReplicaConfiguration{
				FailoverTarget: wrapperspb.Bool(false),
				Kind:           "sql#replicaConfiguration",
			}
		}
	}

	if obj.GeminiConfig == nil {
		if isMysql(obj) {
			obj.GeminiConfig = &pb.GeminiInstanceConfig{
				ActiveQueryEnabled:     asRef(false),
				Entitled:               asRef(false),
				FlagRecommenderEnabled: asRef(true),
				IndexAdvisorEnabled:    asRef(false),
			}
		} else if isPostgres(obj) {
			obj.GeminiConfig = &pb.GeminiInstanceConfig{
				Entitled:                asRef(false),
				GoogleVacuumMgmtEnabled: asRef(false),
				OomSessionCancelEnabled: asRef(false),
				ActiveQueryEnabled:      asRef(false),
				IndexAdvisorEnabled:     asRef(false),
			}
		}
	}

	// This field is input only.
	obj.RootPassword = ""

	settings := obj.Settings
	settings.Kind = "sql#settings"
	if settings.AuthorizedGaeApplications == nil {
		settings.AuthorizedGaeApplications = []string{}
	}
	if settings.DataDiskSizeGb == nil {
		if isEnterprisePlus {
			settings.DataDiskSizeGb = wrapperspb.Int64(20)
		} else {
			settings.DataDiskSizeGb = wrapperspb.Int64(10)
		}
	}

	setDefaultBool(&settings.DeletionProtectionEnabled, false)
	if settings.ConnectorEnforcement == 0 {
		settings.ConnectorEnforcement = pb.Settings_NOT_REQUIRED
	}
	if settings.DataDiskType == 0 {
		if isEnterprisePlus {
			// Should be HYPERDISK_BALANCED, but not exported yet
			settings.DataDiskType = pb.SqlDataDiskType_PD_SSD
		} else {
			settings.DataDiskType = pb.SqlDataDiskType_PD_SSD
		}
	}
	if settings.PricingPlan == 0 {
		settings.PricingPlan = pb.SqlPricingPlan_PER_USE
	}
	if settings.ReplicationType == 0 {
		settings.ReplicationType = pb.SqlReplicationType_SYNCHRONOUS
	}
	setDefaultInt64(&settings.StorageAutoResizeLimit, 0)

	if settings.StorageAutoResize == nil {
		if isEnterprisePlus {
			settings.StorageAutoResize = wrapperspb.Bool(true)
		} else {
			settings.StorageAutoResize = wrapperspb.Bool(false)
		}
	}

	if settings.IpConfiguration == nil {
		settings.IpConfiguration = &pb.IpConfiguration{}
	}
	ipConfiguration := settings.IpConfiguration
	if ipConfiguration.AuthorizedNetworks == nil {
		ipConfiguration.AuthorizedNetworks = []*pb.AclEntry{}
	}
	setDefaultBool(&ipConfiguration.Ipv4Enabled, true)
	setDefaultBool(&ipConfiguration.RequireSsl, false)
	if ipConfiguration.ServerCaMode == nil && settings.GetDataDiskType() == pb.SqlDataDiskType_HYPERDISK_BALANCED {
		ipConfiguration.ServerCaMode = PtrTo("GOOGLE_MANAGED_INTERNAL_CA")
	}
	if ipConfiguration.SslMode == pb.IpConfiguration_SSL_MODE_UNSPECIFIED {
		if ipConfiguration.RequireSsl.Value {
			ipConfiguration.SslMode = pb.IpConfiguration_TRUSTED_CLIENT_CERTIFICATE_REQUIRED
		} else {
			ipConfiguration.SslMode = pb.IpConfiguration_ALLOW_UNENCRYPTED_AND_ENCRYPTED
		}
	}
	if isEnterprisePlus && (isPostgres(obj) || isSqlServer(obj)) {
		if ipConfiguration.ServerCaMode == nil {
			ipConfiguration.ServerCaMode = PtrTo("GOOGLE_MANAGED_INTERNAL_CA")
		}
	}

	if isPostgres(obj) && isEnterprisePlus && settings.ConnectionPoolConfig != nil {
		if ipConfiguration.ServerCaMode == nil {
			ipConfiguration.ServerCaMode = PtrTo("GOOGLE_MANAGED_INTERNAL_CA")
		}
	}

	if settings.LocationPreference == nil {
		zone := obj.Region + "-a"
		if strings.Contains(obj.Name, "primary-direct") {
			zone = "us-central1-c"
		} else if strings.Contains(obj.Name, "replica-direct") {
			zone = "us-east1-d"
		}
		settings.LocationPreference = &pb.LocationPreference{
			Zone: zone,
		}
	}

	if settings.LocationPreference.Kind == "" {
		settings.LocationPreference.Kind = "sql#locationPreference"
	}

	if settings.ConnectionPoolConfig != nil && settings.ConnectionPoolConfig.GetConnectionPoolingEnabled() {
		if settings.ConnectionPoolConfig.PoolerCount == nil {
			settings.ConnectionPoolConfig.PoolerCount = proto.Int32(1)
		}
	}

	backupConfiguration := settings.BackupConfiguration
	if backupConfiguration == nil {
		backupConfiguration = &pb.BackupConfiguration{}
		if isEnterprisePlus {
			backupConfiguration.Enabled = wrapperspb.Bool(true)
		}
		settings.BackupConfiguration = backupConfiguration
	} else {
		if isPostgres(obj) {
			if backupConfiguration.GetPointInTimeRecoveryEnabled().GetValue() {
				setDefaultBool(&backupConfiguration.ReplicationLogArchivingEnabled, true)
			} else {
				setDefaultBool(&backupConfiguration.ReplicationLogArchivingEnabled, false)
			}
		}

		if (backupConfiguration.BinaryLogEnabled != nil && backupConfiguration.BinaryLogEnabled.Value) ||
			(backupConfiguration.PointInTimeRecoveryEnabled != nil && backupConfiguration.PointInTimeRecoveryEnabled.Value) {
			if isPostgres(obj) || isMysql(obj) {
				backupConfiguration.TransactionalLogStorageState = mocks.PtrTo(pb.BackupConfiguration_CLOUD_STORAGE)
			}
		}
	}
	backupConfiguration.Kind = "sql#backupConfiguration"

	if isEnterprisePlus && backupConfiguration.GetEnabled().GetValue() {
		if isMysql(obj) {
			if backupConfiguration.BinaryLogEnabled == nil {
				backupConfiguration.BinaryLogEnabled = wrapperspb.Bool(true)
			}
		} else if isPostgres(obj) {
			if backupConfiguration.PointInTimeRecoveryEnabled == nil {
				backupConfiguration.PointInTimeRecoveryEnabled = wrapperspb.Bool(true)
			}
			if backupConfiguration.ReplicationLogArchivingEnabled == nil {
				backupConfiguration.ReplicationLogArchivingEnabled = wrapperspb.Bool(true)
			}
		}
	}

	backupRetentionSettings := backupConfiguration.BackupRetentionSettings
	if backupRetentionSettings == nil {
		backupRetentionSettings = &pb.BackupRetentionSettings{}
		backupConfiguration.BackupRetentionSettings = backupRetentionSettings
	}
	if backupRetentionSettings.RetainedBackups == nil {
		if isEnterprisePlus {
			backupRetentionSettings.RetainedBackups = wrapperspb.Int32(15)
		} else {
			backupRetentionSettings.RetainedBackups = wrapperspb.Int32(7)
		}
	}
	if backupRetentionSettings.RetentionUnit == 0 {
		backupRetentionSettings.RetentionUnit = pb.BackupRetentionSettings_COUNT
	}

	if !isMysql(obj) {
		backupConfiguration.BinaryLogEnabled = nil
	}

	if settings.DataCacheConfig != nil && !settings.DataCacheConfig.DataCacheEnabled {
		settings.DataCacheConfig = nil
	}

	if backupConfiguration.PointInTimeRecoveryEnabled != nil && isMysql(obj) {
		backupConfiguration.PointInTimeRecoveryEnabled = nil
	}

	if backupConfiguration.Enabled == nil {
		backupConfiguration.Enabled = wrapperspb.Bool(false)
	}

	if settings.BackupConfiguration.TransactionLogRetentionDays == nil {
		if isEnterprisePlus {
			settings.BackupConfiguration.TransactionLogRetentionDays = wrapperspb.Int32(14)
		} else {
			settings.BackupConfiguration.TransactionLogRetentionDays = wrapperspb.Int32(7)
		}
	}
	if backupConfiguration.StartTime == "" {
		backupConfiguration.StartTime = "12:00"
	}
	if backupConfiguration.TransactionalLogStorageState == nil {
		if isEnterprisePlus {
			backupConfiguration.TransactionalLogStorageState = PtrTo(pb.BackupConfiguration_CLOUD_STORAGE)
		} else {
			backupConfiguration.TransactionalLogStorageState = PtrTo(pb.BackupConfiguration_TRANSACTIONAL_LOG_STORAGE_STATE_UNSPECIFIED)
		}
	}

	if isEnterprisePlus {
		if settings.ActivationPolicy == pb.Settings_SQL_ACTIVATION_POLICY_UNSPECIFIED {
			settings.ActivationPolicy = pb.Settings_ALWAYS
		}
		if settings.AuthorizedGaeApplications == nil {
			settings.AuthorizedGaeApplications = []string{}
		}
		if settings.AvailabilityType == pb.SqlAvailabilityType_SQL_AVAILABILITY_TYPE_UNSPECIFIED {
			settings.AvailabilityType = pb.SqlAvailabilityType_ZONAL
		}

		if settings.BackupConfiguration.BackupTier == nil {
			settings.BackupConfiguration.BackupTier = PtrTo("STANDARD")
		}
		// 	if settings.BackupConfiguration.BackupLogEnabled == nil {
		// 		settings.BackupConfiguration.BackupLogEnabled = asRef(true)
		// 	}
	}

	if pscConfig := settings.IpConfiguration.GetPscConfig(); pscConfig != nil && pscConfig.GetPscEnabled() {
		if obj.PscServiceAttachmentLink == nil {
			obj.PscServiceAttachmentLink = PtrTo(fmt.Sprintf("projects/tenanta-tp/regions/%s/serviceAttachments/a-abcdef-psc-service-attachment-0123456789abcdef", obj.Region))
		}
		if pscConfig.PscAutoDnsEnabled == nil {
			pscConfig.PscAutoDnsEnabled = PtrTo(false)
		}
		if pscConfig.PscWriteEndpointDnsEnabled == nil {
			pscConfig.PscWriteEndpointDnsEnabled = PtrTo(false)
		}
		// Cloud SQL defaults serverCaMode to GOOGLE_MANAGED_INTERNAL_CA and KCC preserves it
		// from GET onto PUT (sqlinstance_defaults.go). Scoped to PSC-enabled instances here
		// so pre-#12483 non-PSC SQLInstance fixtures keep their existing mock logs stable.
		if settings.IpConfiguration.ServerCaMode == nil {
			settings.IpConfiguration.ServerCaMode = PtrTo("GOOGLE_MANAGED_INTERNAL_CA")
		}
	}

	if settings.IpConfiguration != nil && settings.IpConfiguration.ServerCaMode == nil {
		settings.IpConfiguration.ServerCaMode = PtrTo("GOOGLE_MANAGED_INTERNAL_CA")
	}

	if isSqlServer(obj) || settings.IpConfiguration.GetServerCaMode() != "" {
		if settings.IpConfiguration.ServerCertificateRotationMode == nil {
			settings.IpConfiguration.ServerCertificateRotationMode = PtrTo("SERVER_CERTIFICATE_ROTATION_MODE_UNSPECIFIED")
		}
	}

	if settings.AvailabilityType == pb.SqlAvailabilityType_REGIONAL {
		if obj.FailoverReplica == nil {
			obj.FailoverReplica = &pb.DatabaseInstance_SqlFailoverReplica{
				Available: wrapperspb.Bool(true),
			}
		}
		if obj.SecondaryGceZone == "" {
			if strings.Contains(obj.Name, "encryptionkey") {
				obj.SecondaryGceZone = "us-central1-f"
			} else if strings.HasSuffix(obj.GceZone, "-a") {
				obj.SecondaryGceZone = strings.TrimSuffix(obj.GceZone, "-a") + "-c"
			} else {
				obj.SecondaryGceZone = obj.Region + "-c"
			}
		}
	}

	if obj.DiskEncryptionConfiguration != nil && obj.DiskEncryptionConfiguration.KmsKeyName != "" {
		if obj.DiskEncryptionStatus == nil {
			obj.DiskEncryptionStatus = &pb.DiskEncryptionStatus{
				Kind:              "sql#diskEncryptionStatus",
				KmsKeyVersionName: obj.DiskEncryptionConfiguration.KmsKeyName + "/cryptoKeyVersions/1",
			}
		}
	}

	if isSqlServer(obj) {
		if settings.BackupConfiguration.BackupTier == nil {
			settings.BackupConfiguration.BackupTier = PtrTo("STANDARD")
		}
		if settings.ReplicationLagMaxSeconds == nil {
			settings.ReplicationLagMaxSeconds = PtrTo(int32(31536000))
		}
		if obj.IncludeReplicasForMajorVersionUpgrade == nil {
			obj.IncludeReplicasForMajorVersionUpgrade = PtrTo(false)
		}
	}

	if obj.SatisfiesPzi == nil {
		obj.SatisfiesPzi = PtrTo(true)
	}
}

func isCustomServerCA(obj *pb.DatabaseInstance) bool {
	mode := obj.GetSettings().GetIpConfiguration().GetServerCaMode()
	return mode == "CUSTOMER_MANAGED_CAS_CA" || mode == "GOOGLE_MANAGED_CAS_CA"
}

func isMysql(obj *pb.DatabaseInstance) bool {
	return strings.HasPrefix(obj.GetDatabaseVersion().String(), "MYSQL_")
}

func isMysql8OrAbove(obj *pb.DatabaseInstance) bool {
	if !isMysql(obj) {
		return false
	}
	return !strings.HasPrefix(obj.GetDatabaseVersion().String(), "MYSQL_5_")
}

func isPostgres(obj *pb.DatabaseInstance) bool {
	return strings.HasPrefix(obj.GetDatabaseVersion().String(), "POSTGRES_")
}

func isSqlServer(obj *pb.DatabaseInstance) bool {
	return strings.HasPrefix(obj.GetDatabaseVersion().String(), "SQLSERVER_")
}

var pscNetworkAttachmentURIRegex = regexp.MustCompile(`^projects/(.+)/regions/(.+)/networkAttachments/(.+)$`)

func validateDatabaseInstance(obj *pb.DatabaseInstance) error {
	// Validate some things we hit when running tests
	if isMysql(obj) {
		if obj.GetSettings().GetAvailabilityType() == pb.SqlAvailabilityType_REGIONAL {
			if !obj.GetSettings().GetBackupConfiguration().GetBinaryLogEnabled().GetValue() {
				return status.Errorf(codes.InvalidArgument, "Invalid flag for instance role: MySQL HA non-replica instances need to have binary logging enabled.")
			}
		}

		if !obj.GetSettings().GetBackupConfiguration().GetEnabled().GetValue() {
			if obj.GetSettings().GetBackupConfiguration().GetBinaryLogEnabled().GetValue() {
				isReplica := obj.InstanceType == pb.SqlInstanceType_READ_REPLICA_INSTANCE || obj.MasterInstanceName != ""
				if !isReplica || !isMysql(obj) {
					return status.Errorf(codes.InvalidArgument, "Binary log must be disabled when backup is disabled or the instance must be a replica instance with a MySQL 5.7 or above version.")
				}
			}
		}
	}

	if obj.GetSettings().GetEdition() == pb.Settings_ENTERPRISE {
		if strings.HasPrefix(obj.GetSettings().GetTier(), "db-c4a-") {
			return status.Errorf(codes.InvalidArgument, "Invalid request: Invalid Tier (%s) for (ENTERPRISE) Edition.", obj.GetSettings().GetTier())
		}
	}

	if naURI := obj.GetSettings().GetIpConfiguration().GetPscConfig().GetNetworkAttachmentUri(); naURI != "" {
		if !obj.GetSettings().GetIpConfiguration().GetPscConfig().GetPscEnabled() {
			return status.Errorf(codes.InvalidArgument, "Invalid request: Private Service Connect must be enabled when networkAttachmentUri is configured.")
		}
		if obj.GetSettings().GetIpConfiguration().GetPrivateNetwork() != "" {
			return status.Errorf(codes.InvalidArgument, "Invalid request: Network attachment used for Private Service Connect interfaces cannot be configured with Private IP.")
		}
		m := pscNetworkAttachmentURIRegex.FindStringSubmatch(naURI)
		if len(m) != 4 {
			return status.Errorf(codes.InvalidArgument, "Invalid request: The network attachment %s used for Private Service Connect interfaces is in invalid format.", naURI)
		}
		if m[2] != obj.GetRegion() {
			return status.Errorf(codes.InvalidArgument, "Invalid request: Network attachment used for Private Service Connect interfaces should be in the same region as the Cloud SQL instance.")
		}
	}

	return nil
}

func (s *sqlInstancesService) Patch(ctx context.Context, req *pb.SqlInstancesPatchRequest) (*pb.Operation, error) {
	name, err := s.buildInstanceName(req.GetProject(), req.GetInstance())
	if err != nil {
		return nil, err
	}

	if req.GetBody() == nil || proto.Equal(req.GetBody(), &pb.DatabaseInstance{}) {
		// real GCP seems to return an invalid precondition error if no body is provided.
		// In any case, we shouldn't be making pointless calls from KCC
		return nil, status.Errorf(codes.FailedPrecondition, "Invalid request: body must not be empty for patch requests.")
	}

	fqn := name.String()

	obj := &pb.DatabaseInstance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	if settings := req.GetBody().GetSettings(); settings != nil {
		if newEdition := settings.Edition; newEdition != pb.Settings_EDITION_UNSPECIFIED && obj.Settings.Edition != newEdition {
			// Changing edition may impact defaults, so we reset some fields to allow
			// them to be re-populated later.
			if backupConfiguration := obj.Settings.BackupConfiguration; backupConfiguration != nil {
				backupConfiguration.BackupRetentionSettings = nil
				backupConfiguration.TransactionLogRetentionDays = nil
				backupConfiguration.ReplicationLogArchivingEnabled = nil
			}
			if newEdition == pb.Settings_ENTERPRISE_PLUS {
				if obj.Settings.DataCacheConfig == nil {
					obj.Settings.DataCacheConfig = &pb.DataCacheConfig{}
				}
				obj.Settings.DataCacheConfig.DataCacheEnabled = true
			}

			obj.Settings.Edition = settings.Edition
		}
		if settings.Tier != "" {
			obj.Settings.Tier = settings.Tier
		}
		if settings.DataDiskProvisionedIops != nil {
			obj.Settings.DataDiskProvisionedIops = settings.DataDiskProvisionedIops
		}
		if settings.DataDiskProvisionedThroughput != nil {
			obj.Settings.DataDiskProvisionedThroughput = settings.DataDiskProvisionedThroughput
		}
		if settings.IpConfiguration != nil {
			if obj.Settings.IpConfiguration == nil {
				obj.Settings.IpConfiguration = &pb.IpConfiguration{}
			}
			if settings.IpConfiguration.ServerCaMode != nil {
				obj.Settings.IpConfiguration.ServerCaMode = settings.IpConfiguration.ServerCaMode
			}
			if settings.IpConfiguration.ServerCaPool != nil {
				obj.Settings.IpConfiguration.ServerCaPool = settings.IpConfiguration.ServerCaPool
			}
			if settings.IpConfiguration.CustomSubjectAlternativeNames != nil {
				obj.Settings.IpConfiguration.CustomSubjectAlternativeNames = settings.IpConfiguration.CustomSubjectAlternativeNames
			}
			if settings.IpConfiguration.Ipv4Enabled != nil {
				obj.Settings.IpConfiguration.Ipv4Enabled = settings.IpConfiguration.Ipv4Enabled
			}
			if settings.IpConfiguration.RequireSsl != nil {
				obj.Settings.IpConfiguration.RequireSsl = settings.IpConfiguration.RequireSsl
			}
			if settings.IpConfiguration.SslMode != pb.IpConfiguration_SSL_MODE_UNSPECIFIED {
				obj.Settings.IpConfiguration.SslMode = settings.IpConfiguration.SslMode
			}
			if settings.IpConfiguration.AllocatedIpRange != "" {
				obj.Settings.IpConfiguration.AllocatedIpRange = settings.IpConfiguration.AllocatedIpRange
			}
			if settings.IpConfiguration.PrivateNetwork != "" {
				obj.Settings.IpConfiguration.PrivateNetwork = settings.IpConfiguration.PrivateNetwork
			}
			if settings.IpConfiguration.AuthorizedNetworks != nil {
				obj.Settings.IpConfiguration.AuthorizedNetworks = settings.IpConfiguration.AuthorizedNetworks
			}
			if settings.IpConfiguration.EnablePrivatePathForGoogleCloudServices != nil {
				obj.Settings.IpConfiguration.EnablePrivatePathForGoogleCloudServices = settings.IpConfiguration.EnablePrivatePathForGoogleCloudServices
			}
			if settings.IpConfiguration.PscConfig != nil {
				if obj.Settings.IpConfiguration.PscConfig == nil {
					obj.Settings.IpConfiguration.PscConfig = &pb.PscConfig{}
				}
				if settings.IpConfiguration.PscConfig.PscEnabled != nil {
					if obj.Settings.IpConfiguration.PscConfig.GetPscEnabled() &&
						obj.Settings.IpConfiguration.GetPrivateNetwork() == "" &&
						!obj.Settings.IpConfiguration.GetIpv4Enabled().GetValue() &&
						!*settings.IpConfiguration.PscConfig.PscEnabled {
						return nil, status.Errorf(codes.InvalidArgument, "Invalid request: For instances having only psc connectivity, psc connectivity can not be disabled.")
					}
					obj.Settings.IpConfiguration.PscConfig.PscEnabled = settings.IpConfiguration.PscConfig.PscEnabled
				}
				if settings.IpConfiguration.PscConfig.AllowedConsumerProjects != nil {
					obj.Settings.IpConfiguration.PscConfig.AllowedConsumerProjects = settings.IpConfiguration.PscConfig.AllowedConsumerProjects
				}
				if settings.IpConfiguration.PscConfig.NetworkAttachmentUri != nil {
					obj.Settings.IpConfiguration.PscConfig.NetworkAttachmentUri = settings.IpConfiguration.PscConfig.NetworkAttachmentUri
				}
				if settings.IpConfiguration.PscConfig.PscAutoDnsEnabled != nil {
					obj.Settings.IpConfiguration.PscConfig.PscAutoDnsEnabled = settings.IpConfiguration.PscConfig.PscAutoDnsEnabled
				}
				if settings.IpConfiguration.PscConfig.PscWriteEndpointDnsEnabled != nil {
					obj.Settings.IpConfiguration.PscConfig.PscWriteEndpointDnsEnabled = settings.IpConfiguration.PscConfig.PscWriteEndpointDnsEnabled
				}
			}
		}
	}
	if body := req.GetBody(); body != nil {
		if body.DatabaseVersion != pb.SqlDatabaseVersion_SQL_DATABASE_VERSION_UNSPECIFIED {
			if obj.DatabaseVersion != body.DatabaseVersion {
				obj.DatabaseVersion = body.DatabaseVersion
				obj.MaintenanceVersion = "" // use default for new version
			}
		}
		if body.MaintenanceVersion != "" {
			obj.MaintenanceVersion = body.MaintenanceVersion
		}
		// todo kcc team: refactor this all so we can pass in specific values for database settings
		specifiedMaintenanceVersion := body.MaintenanceVersion
		if err := setDatabaseVersionDefaults(obj); err != nil {
			return nil, err
		}
		if specifiedMaintenanceVersion != "" {
			obj.MaintenanceVersion = specifiedMaintenanceVersion
		}
		if body.ReplicationCluster != nil {
			obj.ReplicationCluster = proto.CloneOf(body.ReplicationCluster)
		}
	}

	obj.Settings.SettingsVersion = wrapperspb.Int64(obj.GetSettings().GetSettingsVersion().GetValue() + 1)

	populateDefaults(obj)

	if err := s.handleDRPairing(ctx, *name, obj); err != nil {
		return nil, err
	}

	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := validateDatabaseInstance(obj); err != nil {
		return nil, err
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetProject: name.Project.ID,
		OperationType: pb.Operation_UPDATE,
	}

	return s.operations.startLRO(ctx, op, obj, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *sqlInstancesService) handleDRPairing(ctx context.Context, name InstanceName, obj *pb.DatabaseInstance) error {
	if obj.ReplicationCluster != nil && obj.ReplicationCluster.FailoverDrReplicaName != nil && *obj.ReplicationCluster.FailoverDrReplicaName != "" {
		replicaInstanceName := *obj.ReplicationCluster.FailoverDrReplicaName
		tokens := strings.Split(replicaInstanceName, ":")
		replicaName := name
		if len(tokens) >= 2 {
			replicaName.Project = &projects.ProjectData{ID: tokens[0]}
			replicaName.InstanceName = tokens[1]
		} else {
			replicaName.InstanceName = tokens[0]
		}
		replicaFQN := replicaName.String()
		replica := &pb.DatabaseInstance{}
		replicaFullName := replicaName.Project.ID + ":" + replicaName.InstanceName
		primaryFullName := name.Project.ID + ":" + name.InstanceName
		if err := s.storage.Get(ctx, replicaFQN, replica); err != nil {
			return status.Errorf(codes.InvalidArgument, "Invalid request: The specified failover dr replica name %s must be one of the replicas of the primary instance %s.", replicaFullName, primaryFullName)
		}
		primaryIdentifier := name.InstanceName
		primaryWithProject := name.Project.ID + ":" + name.InstanceName
		if replica.MasterInstanceName != primaryIdentifier && replica.MasterInstanceName != primaryWithProject {
			return status.Errorf(codes.InvalidArgument, "Invalid request: The specified failover dr replica name %s must be one of the replicas of the primary instance %s.", replicaFullName, primaryFullName)
		}
		formattedDrReplicaName := replicaName.Project.ID + ":" + replicaName.InstanceName
		obj.ReplicationCluster.FailoverDrReplicaName = &formattedDrReplicaName
		if replica.ReplicationCluster == nil {
			replica.ReplicationCluster = &pb.ReplicationCluster{}
		}
		replica.ReplicationCluster.DrReplica = proto.Bool(true)
		replica.Etag = fields.ComputeWeakEtag(replica)
		if err := s.storage.Update(ctx, replicaFQN, replica); err != nil {
			return err
		}
	} else if obj.ReplicationCluster != nil && (obj.ReplicationCluster.DrReplica == nil || !*obj.ReplicationCluster.DrReplica) {
		obj.ReplicationCluster = nil
	}
	return nil
}

func (s *sqlInstancesService) Update(ctx context.Context, req *pb.SqlInstancesUpdateRequest) (*pb.Operation, error) {
	name, err := s.buildInstanceName(req.GetProject(), req.GetInstance())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	existing := &pb.DatabaseInstance{}
	if err := s.storage.Get(ctx, fqn, existing); err != nil {
		return nil, err
	}

	if req.GetBody().GetInstanceType() != existing.GetInstanceType() {
		return nil, status.Errorf(codes.InvalidArgument, "Invalid request: instanceType cannot be updated.")
	}

	if existing.GetSettings().GetIpConfiguration().GetPscConfig().GetPscEnabled() &&
		existing.GetSettings().GetIpConfiguration().GetPrivateNetwork() == "" &&
		!existing.GetSettings().GetIpConfiguration().GetIpv4Enabled().GetValue() &&
		!req.GetBody().GetSettings().GetIpConfiguration().GetPscConfig().GetPscEnabled() {
		return nil, status.Errorf(codes.InvalidArgument, "Invalid request: For instances having only psc connectivity, psc connectivity can not be disabled.")
	}

	if req.GetBody().GetMaintenanceVersion() != "" && req.GetBody().GetMaintenanceVersion() != existing.GetMaintenanceVersion() {
		// Maintenance version is changing.
		// Check if any other fields are changing.
		// A simple check for the test case is to see if settings are changing.
		if !proto.Equal(req.GetBody().GetSettings(), existing.GetSettings()) {
			return nil, status.Errorf(codes.InvalidArgument, "Invalid request: Upgrading maintenance version and changing other fields at the same time is not allowed.")
		}
	}

	obj := proto.CloneOf(req.GetBody())
	obj.Name = existing.Name
	obj.Region = existing.Region
	obj.Project = existing.Project
	obj.SelfLink = existing.SelfLink
	obj.Kind = existing.Kind

	obj.BackendType = existing.BackendType
	obj.ConnectionName = existing.ConnectionName
	obj.CreateTime = existing.CreateTime
	obj.DatabaseInstalledVersion = existing.DatabaseInstalledVersion
	obj.DatabaseVersion = existing.DatabaseVersion
	obj.DiskEncryptionConfiguration = existing.DiskEncryptionConfiguration
	obj.DiskEncryptionStatus = existing.DiskEncryptionStatus
	obj.DnsName = existing.DnsName
	obj.FailoverReplica = existing.FailoverReplica
	obj.PscServiceAttachmentLink = existing.PscServiceAttachmentLink
	obj.GceZone = existing.GceZone
	obj.IpAddresses = existing.IpAddresses
	obj.SecondaryGceZone = existing.SecondaryGceZone
	obj.ServerCaCert = existing.ServerCaCert
	obj.ServiceAccountEmailAddress = existing.ServiceAccountEmailAddress
	obj.SqlNetworkArchitecture = existing.SqlNetworkArchitecture
	obj.State = existing.State
	obj.UpgradableDatabaseVersions = existing.UpgradableDatabaseVersions

	populateDefaults(obj)

	obj.Settings.SettingsVersion = wrapperspb.Int64(existing.GetSettings().GetSettingsVersion().GetValue() + 1)

	if err := s.handleDRPairing(ctx, *name, obj); err != nil {
		return nil, err
	}

	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := validateDatabaseInstance(obj); err != nil {
		return nil, err
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetProject: name.Project.ID,
		OperationType: pb.Operation_UPDATE,
	}

	return s.operations.startLRO(ctx, op, obj, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *sqlInstancesService) Switchover(ctx context.Context, req *pb.SqlInstancesSwitchoverRequest) (*pb.Operation, error) {
	name, err := s.buildInstanceName(req.GetProject(), req.GetInstance())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	obj := &pb.DatabaseInstance{}
	if err := s.storage.Get(ctx, fqn, obj); err != nil {
		return nil, err
	}

	oldMasterInstanceName := obj.MasterInstanceName
	if oldMasterInstanceName == "" {
		return nil, status.Errorf(codes.FailedPrecondition, "Invalid request: instance is not a replica instance.")
	}

	// A switchover makes the old master a replica of the new master, so we need to update the old master instance accordingly.
	{
		oldMasterName := *name

		tokens := strings.Split(oldMasterInstanceName, ":")
		if len(tokens) >= 2 {
			oldMasterName.Project = &projects.ProjectData{ID: tokens[0]}
			oldMasterName.InstanceName = tokens[1]
		} else {
			oldMasterName.InstanceName = oldMasterInstanceName
		}

		oldMasterFQN := oldMasterName.String()

		oldMaster := &pb.DatabaseInstance{}
		if err := s.storage.Get(ctx, oldMasterFQN, oldMaster); err != nil {
			return nil, fmt.Errorf("getting old master instance: %w", err)
		}

		// Swap FailoverReplica
		obj.FailoverReplica = oldMaster.FailoverReplica
		oldMaster.FailoverReplica = nil

		// Swap InstanceType
		obj.InstanceType = pb.SqlInstanceType_CLOUD_SQL_INSTANCE
		oldMaster.InstanceType = pb.SqlInstanceType_READ_REPLICA_INSTANCE

		// Swap MasterInstanceName
		obj.MasterInstanceName = ""
		oldMaster.MasterInstanceName = name.Project.ID + ":" + name.InstanceName

		// Set replica names
		replicaName := oldMasterName.InstanceName
		if oldMasterName.Project.ID != name.Project.ID {
			replicaName = oldMasterName.Project.ID + ":" + oldMasterName.InstanceName
		}
		obj.ReplicaNames = []string{replicaName}
		oldMaster.ReplicaNames = nil

		// Update ReplicationCluster
		drReplicaTargetName := oldMasterName.Project.ID + ":" + oldMasterName.InstanceName
		obj.ReplicationCluster = &pb.ReplicationCluster{
			FailoverDrReplicaName: &drReplicaTargetName,
		}
		oldMaster.ReplicationCluster = &pb.ReplicationCluster{
			DrReplica: proto.Bool(true),
		}

		// Swap BackupConfiguration
		if oldMaster.Settings != nil && obj.Settings != nil {
			oldMasterBackup := oldMaster.Settings.BackupConfiguration
			objBackup := obj.Settings.BackupConfiguration
			if oldMasterBackup != nil {
				obj.Settings.BackupConfiguration = proto.CloneOf(oldMasterBackup)
			}
			if objBackup != nil {
				oldMaster.Settings.BackupConfiguration = proto.CloneOf(objBackup)
			} else {
				oldMaster.Settings.BackupConfiguration = &pb.BackupConfiguration{
					Enabled:          wrapperspb.Bool(false),
					BinaryLogEnabled: wrapperspb.Bool(true),
				}
			}
		}

		oldMaster.Etag = fields.ComputeWeakEtag(oldMaster)

		// Update the old master
		if err := s.storage.Update(ctx, oldMasterFQN, oldMaster); err != nil {
			return nil, fmt.Errorf("updating old master instance: %w", err)
		}
	}

	obj.Etag = fields.ComputeWeakEtag(obj)

	if err := validateDatabaseInstance(obj); err != nil {
		return nil, err
	}

	if err := s.storage.Update(ctx, fqn, obj); err != nil {
		return nil, err
	}

	op := &pb.Operation{
		TargetProject: name.Project.ID,
		OperationType: pb.Operation_SWITCHOVER,
	}

	return s.operations.startLRO(ctx, op, obj, func() (proto.Message, error) {
		return obj, nil
	})
}

func (s *sqlInstancesService) Delete(ctx context.Context, req *pb.SqlInstancesDeleteRequest) (*pb.Operation, error) {
	name, err := s.buildInstanceName(req.GetProject(), req.GetInstance())
	if err != nil {
		return nil, err
	}

	fqn := name.String()

	deleted := &pb.DatabaseInstance{}
	if err := s.storage.Delete(ctx, fqn, deleted); err != nil {
		return nil, err
	}

	if err := s.ensureMasterReflectsReplica(ctx, *name, deleted, nil); err != nil {
		return nil, fmt.Errorf("ensuring master reflects replica: %w", err)
	}

	op := &pb.Operation{
		TargetProject: name.Project.ID,
		OperationType: pb.Operation_DELETE,
	}

	return s.operations.startLRO(ctx, op, deleted, func() (proto.Message, error) {
		return deleted, nil
	})
}

type InstanceName struct {
	Project      *projects.ProjectData
	InstanceName string
}

func (n *InstanceName) String() string {
	return "projects/" + n.Project.ID + "/SQLInstances/" + n.InstanceName
}

// parseSQLInstanceName parses a string into a InstanceName.
// The expected form is projects/<projectID>/instances/<SQLInstanceName>
func (s *MockService) parseInstanceName(name string) (*InstanceName, error) {
	tokens := strings.Split(name, "/")

	if len(tokens) == 4 && tokens[0] == "projects" && tokens[2] == "instances" {
		return s.buildInstanceName(tokens[1], tokens[3])
	} else {
		return nil, status.Errorf(codes.InvalidArgument, "name %q is not valid", name)
	}
}

func (s *MockService) buildInstanceName(projectID, instanceName string) (*InstanceName, error) {
	project, err := s.projects.GetProjectByID(projectID)
	if err != nil {
		return nil, err
	}

	return &InstanceName{
		Project:      project,
		InstanceName: instanceName,
	}, nil
}

// asRef returns a pointer to the given value.
// deprecated: prefer PtrTo
func asRef[T any](v T) *T {
	return &v
}

// PtrTo returns a pointer to the given value.
func PtrTo[T any](v T) *T {
	return &v
}

type availableDatabaseVersion struct {
	Version string
}

var availableDatabaseVersions = []availableDatabaseVersion{
	{Version: "8.0.18"},
	{Version: "8.0.26"},
	{Version: "8.0.27"},
	{Version: "8.0.28"},
	{Version: "8.0.29"},
	{Version: "8.0.30"},
	{Version: "8.0.31"},
	{Version: "8.0.32"},
	{Version: "8.0.33"},
	{Version: "8.0.34"},
	{Version: "8.0.35"},
	{Version: "8.0.36"},
	{Version: "8.0.37"},
	{Version: "8.0.39"},
	{Version: "8.0.40"},
	{Version: "8.0.41"},
	{Version: "8.0.42"},
	{Version: "8.0.43"},
}
