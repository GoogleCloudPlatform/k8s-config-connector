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

package oracledatabase

import (
	pb "cloud.google.com/go/oracledatabase/apiv1/oracledatabasepb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/oracledatabase/v1alpha1"
	refsv1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	storagev1beta1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/storage/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
	datetime "google.golang.org/genproto/googleapis/type/datetime"
	timeofdaypb "google.golang.org/genproto/googleapis/type/timeofday"
)

func TimeOfDay_FromProto(mapCtx *direct.MapContext, in *timeofdaypb.TimeOfDay) *krm.TimeOfDay {
	if in == nil {
		return nil
	}
	out := &krm.TimeOfDay{}
	out.Hours = direct.LazyPtr(in.GetHours())
	out.Minutes = direct.LazyPtr(in.GetMinutes())
	out.Seconds = direct.LazyPtr(in.GetSeconds())
	out.Nanos = direct.LazyPtr(in.GetNanos())
	return out
}

func TimeOfDay_ToProto(mapCtx *direct.MapContext, in *krm.TimeOfDay) *timeofdaypb.TimeOfDay {
	if in == nil {
		return nil
	}
	out := &timeofdaypb.TimeOfDay{}
	out.Hours = direct.ValueOf(in.Hours)
	out.Minutes = direct.ValueOf(in.Minutes)
	out.Seconds = direct.ValueOf(in.Seconds)
	out.Nanos = direct.ValueOf(in.Nanos)
	return out
}

func TimeZone_FromProto(mapCtx *direct.MapContext, in *datetime.TimeZone) *krm.TimeZone {
	if in == nil {
		return nil
	}
	out := &krm.TimeZone{}
	out.ID = direct.LazyPtr(in.GetId())
	out.Version = direct.LazyPtr(in.GetVersion())
	return out
}

func TimeZone_ToProto(mapCtx *direct.MapContext, in *krm.TimeZone) *datetime.TimeZone {
	if in == nil {
		return nil
	}
	out := &datetime.TimeZone{}
	out.Id = direct.ValueOf(in.ID)
	out.Version = direct.ValueOf(in.Version)
	return out
}

func ExadbVMClusterStorageDetails_FromProto(mapCtx *direct.MapContext, in *pb.ExadbVmClusterStorageDetails) *krm.ExadbVMClusterStorageDetails {
	if in == nil {
		return nil
	}
	out := &krm.ExadbVMClusterStorageDetails{}
	out.SizeInGBsPerNode = direct.LazyPtr(in.GetSizeInGbsPerNode())
	return out
}

func ExadbVMClusterStorageDetails_ToProto(mapCtx *direct.MapContext, in *krm.ExadbVMClusterStorageDetails) *pb.ExadbVmClusterStorageDetails {
	if in == nil {
		return nil
	}
	out := &pb.ExadbVmClusterStorageDetails{}
	out.SizeInGbsPerNode = direct.ValueOf(in.SizeInGBsPerNode)
	return out
}

func GoldengateAmazonRedshiftConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateAmazonRedshiftConnectionProperties) *krm.GoldengateAmazonRedshiftConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateAmazonRedshiftConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.ConnectionURL = direct.LazyPtr(in.GetConnectionUrl())
	out.Username = direct.LazyPtr(in.GetUsername())
	return out
}

func GoldengateAmazonRedshiftConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateAmazonRedshiftConnectionProperties) *pb.GoldengateAmazonRedshiftConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateAmazonRedshiftConnectionProperties{}
	if oneof := GoldengateAmazonRedshiftConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateAmazonRedshiftConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.ConnectionUrl = direct.ValueOf(in.ConnectionURL)
	out.Username = direct.ValueOf(in.Username)
	return out
}

func GoldengateAzureSynapseAnalyticsConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateAzureSynapseAnalyticsConnectionProperties) *krm.GoldengateAzureSynapseAnalyticsConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateAzureSynapseAnalyticsConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.ConnectionString = direct.LazyPtr(in.GetConnectionString())
	out.Username = direct.LazyPtr(in.GetUsername())
	return out
}

func GoldengateAzureSynapseAnalyticsConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateAzureSynapseAnalyticsConnectionProperties) *pb.GoldengateAzureSynapseAnalyticsConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateAzureSynapseAnalyticsConnectionProperties{}
	if oneof := GoldengateAzureSynapseAnalyticsConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateAzureSynapseAnalyticsConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.ConnectionString = direct.ValueOf(in.ConnectionString)
	out.Username = direct.ValueOf(in.Username)
	return out
}

func GoldengateDatabricksConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateDatabricksConnectionProperties) *krm.GoldengateDatabricksConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateDatabricksConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.AuthenticationType = direct.Enum_FromProto(mapCtx, in.GetAuthenticationType())
	out.ConnectionURL = direct.LazyPtr(in.GetConnectionUrl())
	out.ClientID = direct.LazyPtr(in.GetClientId())
	out.ClientSecret = direct.LazyPtr(in.GetClientSecret())
	out.StorageCredential = direct.LazyPtr(in.GetStorageCredential())
	return out
}

func GoldengateDatabricksConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateDatabricksConnectionProperties) *pb.GoldengateDatabricksConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateDatabricksConnectionProperties{}
	if oneof := GoldengateDatabricksConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateDatabricksConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.AuthenticationType = direct.Enum_ToProto[pb.GoldengateDatabricksConnectionProperties_DatabricksAuthenticationType](mapCtx, in.AuthenticationType)
	out.ConnectionUrl = direct.ValueOf(in.ConnectionURL)
	out.ClientId = direct.ValueOf(in.ClientID)
	out.ClientSecret = direct.ValueOf(in.ClientSecret)
	out.StorageCredential = direct.ValueOf(in.StorageCredential)
	return out
}

func GoldengateDb2ConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateDb2ConnectionProperties) *krm.GoldengateDb2ConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateDb2ConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.Host = direct.LazyPtr(in.GetHost())
	out.Port = direct.LazyPtr(in.GetPort())
	out.Database = direct.LazyPtr(in.GetDatabase())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.AdditionalAttributes = direct.Slice_FromProto(mapCtx, in.AdditionalAttributes, NameValuePair_FromProto)
	out.SSLClientKeystoredbFile = direct.LazyPtr(in.GetSslClientKeystoredbFile())
	out.SSLClientKeystashFile = direct.LazyPtr(in.GetSslClientKeystashFile())
	out.SSLServerCertificateFile = direct.LazyPtr(in.GetSslServerCertificateFile())
	return out
}

func GoldengateDb2ConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateDb2ConnectionProperties) *pb.GoldengateDb2ConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateDb2ConnectionProperties{}
	if oneof := GoldengateDb2ConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateDb2ConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Host = direct.ValueOf(in.Host)
	out.Port = direct.ValueOf(in.Port)
	out.Database = direct.ValueOf(in.Database)
	out.Username = direct.ValueOf(in.Username)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateDb2ConnectionProperties_Db2SecurityProtocol](mapCtx, in.SecurityProtocol)
	out.AdditionalAttributes = direct.Slice_ToProto(mapCtx, in.AdditionalAttributes, NameValuePair_ToProto)
	out.SslClientKeystoredbFile = direct.ValueOf(in.SSLClientKeystoredbFile)
	out.SslClientKeystashFile = direct.ValueOf(in.SSLClientKeystashFile)
	out.SslServerCertificateFile = direct.ValueOf(in.SSLServerCertificateFile)
	return out
}

func GoldengateElasticsearchConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateElasticsearchConnectionProperties) *krm.GoldengateElasticsearchConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateElasticsearchConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.Servers = direct.LazyPtr(in.GetServers())
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.AuthenticationType = direct.Enum_FromProto(mapCtx, in.GetAuthenticationType())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.Fingerprint = direct.LazyPtr(in.GetFingerprint())
	return out
}

func GoldengateElasticsearchConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateElasticsearchConnectionProperties) *pb.GoldengateElasticsearchConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateElasticsearchConnectionProperties{}
	if oneof := GoldengateElasticsearchConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateElasticsearchConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Servers = direct.ValueOf(in.Servers)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateElasticsearchConnectionProperties_ElasticsearchSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.AuthenticationType = direct.Enum_ToProto[pb.GoldengateElasticsearchConnectionProperties_ElasticsearchAuthenticationType](mapCtx, in.AuthenticationType)
	out.Username = direct.ValueOf(in.Username)
	out.Fingerprint = direct.ValueOf(in.Fingerprint)
	return out
}

func GoldengateGoldengateConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateGoldengateConnectionProperties) *krm.GoldengateGoldengateConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateGoldengateConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	if in.GetGoldengateDeploymentId() != "" {
		out.GoldengateDeploymentRef = &krm.OracleDatabaseGoldengateDeploymentRef{External: in.GetGoldengateDeploymentId()}
	}
	out.Host = direct.LazyPtr(in.GetHost())
	out.Port = direct.LazyPtr(in.GetPort())
	out.Username = direct.LazyPtr(in.GetUsername())
	return out
}

func GoldengateGoldengateConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateGoldengateConnectionProperties) *pb.GoldengateGoldengateConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateGoldengateConnectionProperties{}
	if oneof := GoldengateGoldengateConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateGoldengateConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	if in.GoldengateDeploymentRef != nil {
		out.GoldengateDeploymentId = in.GoldengateDeploymentRef.External
	}
	out.Host = direct.ValueOf(in.Host)
	out.Port = direct.ValueOf(in.Port)
	out.Username = direct.ValueOf(in.Username)
	return out
}

func GoldengateJavaMessageServiceConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateJavaMessageServiceConnectionProperties) *krm.GoldengateJavaMessageServiceConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateJavaMessageServiceConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TrustStorePassword = direct.LazyPtr(in.GetTrustStorePassword())
	if in.GetTrustStorePasswordSecretVersion() != "" {
		out.TrustStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetTrustStorePasswordSecretVersion()}
	}
	out.KeyStorePassword = direct.LazyPtr(in.GetKeyStorePassword())
	if in.GetKeyStorePasswordSecretVersion() != "" {
		out.KeyStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetKeyStorePasswordSecretVersion()}
	}
	out.SSLKeyPassword = direct.LazyPtr(in.GetSslKeyPassword())
	if in.GetSslKeyPasswordSecretVersion() != "" {
		out.SSLKeyPasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetSslKeyPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.UseJndi = direct.LazyPtr(in.GetUseJndi())
	out.JndiConnectionFactory = direct.LazyPtr(in.GetJndiConnectionFactory())
	out.JndiProviderURL = direct.LazyPtr(in.GetJndiProviderUrl())
	out.JndiInitialContextFactory = direct.LazyPtr(in.GetJndiInitialContextFactory())
	out.JndiSecurityPrincipal = direct.LazyPtr(in.GetJndiSecurityPrincipal())
	out.JndiSecurityCredentialsSecret = direct.LazyPtr(in.GetJndiSecurityCredentialsSecret())
	out.ConnectionURL = direct.LazyPtr(in.GetConnectionUrl())
	out.ConnectionFactory = direct.LazyPtr(in.GetConnectionFactory())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.AuthenticationType = direct.Enum_FromProto(mapCtx, in.GetAuthenticationType())
	out.TrustStoreFile = direct.LazyPtr(in.GetTrustStoreFile())
	out.KeyStoreFile = direct.LazyPtr(in.GetKeyStoreFile())
	return out
}

func GoldengateJavaMessageServiceConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateJavaMessageServiceConnectionProperties) *pb.GoldengateJavaMessageServiceConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateJavaMessageServiceConnectionProperties{}
	if oneof := GoldengateJavaMessageServiceConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateJavaMessageServiceConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	if oneof := GoldengateJavaMessageServiceConnectionProperties_TrustStorePassword_ToProto(mapCtx, in.TrustStorePassword); oneof != nil {
		out.TrustStorePasswordOptions = oneof
	}
	if in.TrustStorePasswordSecretVersionRef != nil {
		out.TrustStorePasswordOptions = &pb.GoldengateJavaMessageServiceConnectionProperties_TrustStorePasswordSecretVersion{TrustStorePasswordSecretVersion: in.TrustStorePasswordSecretVersionRef.External}
	}
	if oneof := GoldengateJavaMessageServiceConnectionProperties_KeyStorePassword_ToProto(mapCtx, in.KeyStorePassword); oneof != nil {
		out.KeyStorePasswordOptions = oneof
	}
	if in.KeyStorePasswordSecretVersionRef != nil {
		out.KeyStorePasswordOptions = &pb.GoldengateJavaMessageServiceConnectionProperties_KeyStorePasswordSecretVersion{KeyStorePasswordSecretVersion: in.KeyStorePasswordSecretVersionRef.External}
	}
	if oneof := GoldengateJavaMessageServiceConnectionProperties_SslKeyPassword_ToProto(mapCtx, in.SSLKeyPassword); oneof != nil {
		out.SslKeyPasswordOptions = oneof
	}
	if in.SSLKeyPasswordSecretVersionRef != nil {
		out.SslKeyPasswordOptions = &pb.GoldengateJavaMessageServiceConnectionProperties_SslKeyPasswordSecretVersion{SslKeyPasswordSecretVersion: in.SSLKeyPasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.UseJndi = direct.ValueOf(in.UseJndi)
	out.JndiConnectionFactory = direct.ValueOf(in.JndiConnectionFactory)
	out.JndiProviderUrl = direct.ValueOf(in.JndiProviderURL)
	out.JndiInitialContextFactory = direct.ValueOf(in.JndiInitialContextFactory)
	out.JndiSecurityPrincipal = direct.ValueOf(in.JndiSecurityPrincipal)
	out.JndiSecurityCredentialsSecret = direct.ValueOf(in.JndiSecurityCredentialsSecret)
	out.ConnectionUrl = direct.ValueOf(in.ConnectionURL)
	out.ConnectionFactory = direct.ValueOf(in.ConnectionFactory)
	out.Username = direct.ValueOf(in.Username)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateJavaMessageServiceConnectionProperties_JmsSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.AuthenticationType = direct.Enum_ToProto[pb.GoldengateJavaMessageServiceConnectionProperties_JmsAuthenticationType](mapCtx, in.AuthenticationType)
	out.TrustStoreFile = direct.ValueOf(in.TrustStoreFile)
	out.KeyStoreFile = direct.ValueOf(in.KeyStoreFile)
	return out
}

func GoldengateKafkaConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateKafkaConnectionProperties) *krm.GoldengateKafkaConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateKafkaConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TrustStorePassword = direct.LazyPtr(in.GetTrustStorePassword())
	if in.GetTrustStorePasswordSecretVersion() != "" {
		out.TrustStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetTrustStorePasswordSecretVersion()}
	}
	out.KeyStorePassword = direct.LazyPtr(in.GetKeyStorePassword())
	if in.GetKeyStorePasswordSecretVersion() != "" {
		out.KeyStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetKeyStorePasswordSecretVersion()}
	}
	out.SSLKeyPassword = direct.LazyPtr(in.GetSslKeyPassword())
	if in.GetSslKeyPasswordSecretVersion() != "" {
		out.SSLKeyPasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetSslKeyPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.StreamPoolID = direct.LazyPtr(in.GetStreamPoolId())
	out.ClusterID = direct.LazyPtr(in.GetClusterId())
	out.BootstrapServers = direct.Slice_FromProto(mapCtx, in.BootstrapServers, KafkaBootstrapServer_FromProto)
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.TrustStoreFile = direct.LazyPtr(in.GetTrustStoreFile())
	out.KeyStoreFile = direct.LazyPtr(in.GetKeyStoreFile())
	out.ConsumerPropertiesFile = direct.LazyPtr(in.GetConsumerPropertiesFile())
	out.ProducerPropertiesFile = direct.LazyPtr(in.GetProducerPropertiesFile())
	out.UseResourcePrincipal = direct.LazyPtr(in.GetUseResourcePrincipal())
	return out
}

func GoldengateKafkaConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateKafkaConnectionProperties) *pb.GoldengateKafkaConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateKafkaConnectionProperties{}
	if oneof := GoldengateKafkaConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateKafkaConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	if oneof := GoldengateKafkaConnectionProperties_TrustStorePassword_ToProto(mapCtx, in.TrustStorePassword); oneof != nil {
		out.TrustStorePasswordOptions = oneof
	}
	if in.TrustStorePasswordSecretVersionRef != nil {
		out.TrustStorePasswordOptions = &pb.GoldengateKafkaConnectionProperties_TrustStorePasswordSecretVersion{TrustStorePasswordSecretVersion: in.TrustStorePasswordSecretVersionRef.External}
	}
	if oneof := GoldengateKafkaConnectionProperties_KeyStorePassword_ToProto(mapCtx, in.KeyStorePassword); oneof != nil {
		out.KeyStorePasswordOptions = oneof
	}
	if in.KeyStorePasswordSecretVersionRef != nil {
		out.KeyStorePasswordOptions = &pb.GoldengateKafkaConnectionProperties_KeyStorePasswordSecretVersion{KeyStorePasswordSecretVersion: in.KeyStorePasswordSecretVersionRef.External}
	}
	if oneof := GoldengateKafkaConnectionProperties_SslKeyPassword_ToProto(mapCtx, in.SSLKeyPassword); oneof != nil {
		out.SslKeyPasswordOptions = oneof
	}
	if in.SSLKeyPasswordSecretVersionRef != nil {
		out.SslKeyPasswordOptions = &pb.GoldengateKafkaConnectionProperties_SslKeyPasswordSecretVersion{SslKeyPasswordSecretVersion: in.SSLKeyPasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.StreamPoolId = direct.ValueOf(in.StreamPoolID)
	out.ClusterId = direct.ValueOf(in.ClusterID)
	out.BootstrapServers = direct.Slice_ToProto(mapCtx, in.BootstrapServers, KafkaBootstrapServer_ToProto)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateKafkaConnectionProperties_KafkaSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.Username = direct.ValueOf(in.Username)
	out.TrustStoreFile = direct.ValueOf(in.TrustStoreFile)
	out.KeyStoreFile = direct.ValueOf(in.KeyStoreFile)
	out.ConsumerPropertiesFile = direct.ValueOf(in.ConsumerPropertiesFile)
	out.ProducerPropertiesFile = direct.ValueOf(in.ProducerPropertiesFile)
	out.UseResourcePrincipal = direct.ValueOf(in.UseResourcePrincipal)
	return out
}

func GoldengateKafkaSchemaRegistryConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateKafkaSchemaRegistryConnectionProperties) *krm.GoldengateKafkaSchemaRegistryConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateKafkaSchemaRegistryConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TrustStorePassword = direct.LazyPtr(in.GetTrustStorePassword())
	if in.GetTrustStorePasswordSecretVersion() != "" {
		out.TrustStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetTrustStorePasswordSecretVersion()}
	}
	out.KeyStorePassword = direct.LazyPtr(in.GetKeyStorePassword())
	if in.GetKeyStorePasswordSecretVersion() != "" {
		out.KeyStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetKeyStorePasswordSecretVersion()}
	}
	out.SSLKeyPassword = direct.LazyPtr(in.GetSslKeyPassword())
	if in.GetSslKeyPasswordSecretVersion() != "" {
		out.SSLKeyPasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetSslKeyPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.URL = direct.LazyPtr(in.GetUrl())
	out.AuthenticationType = direct.Enum_FromProto(mapCtx, in.GetAuthenticationType())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.TrustStoreFile = direct.LazyPtr(in.GetTrustStoreFile())
	out.KeyStoreFile = direct.LazyPtr(in.GetKeyStoreFile())
	return out
}

func GoldengateKafkaSchemaRegistryConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateKafkaSchemaRegistryConnectionProperties) *pb.GoldengateKafkaSchemaRegistryConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateKafkaSchemaRegistryConnectionProperties{}
	if oneof := GoldengateKafkaSchemaRegistryConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateKafkaSchemaRegistryConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	if oneof := GoldengateKafkaSchemaRegistryConnectionProperties_TrustStorePassword_ToProto(mapCtx, in.TrustStorePassword); oneof != nil {
		out.TrustStorePasswordOptions = oneof
	}
	if in.TrustStorePasswordSecretVersionRef != nil {
		out.TrustStorePasswordOptions = &pb.GoldengateKafkaSchemaRegistryConnectionProperties_TrustStorePasswordSecretVersion{TrustStorePasswordSecretVersion: in.TrustStorePasswordSecretVersionRef.External}
	}
	if oneof := GoldengateKafkaSchemaRegistryConnectionProperties_KeyStorePassword_ToProto(mapCtx, in.KeyStorePassword); oneof != nil {
		out.KeyStorePasswordOptions = oneof
	}
	if in.KeyStorePasswordSecretVersionRef != nil {
		out.KeyStorePasswordOptions = &pb.GoldengateKafkaSchemaRegistryConnectionProperties_KeyStorePasswordSecretVersion{KeyStorePasswordSecretVersion: in.KeyStorePasswordSecretVersionRef.External}
	}
	if oneof := GoldengateKafkaSchemaRegistryConnectionProperties_SslKeyPassword_ToProto(mapCtx, in.SSLKeyPassword); oneof != nil {
		out.SslKeyPasswordOptions = oneof
	}
	if in.SSLKeyPasswordSecretVersionRef != nil {
		out.SslKeyPasswordOptions = &pb.GoldengateKafkaSchemaRegistryConnectionProperties_SslKeyPasswordSecretVersion{SslKeyPasswordSecretVersion: in.SSLKeyPasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Url = direct.ValueOf(in.URL)
	out.AuthenticationType = direct.Enum_ToProto[pb.GoldengateKafkaSchemaRegistryConnectionProperties_AuthenticationType](mapCtx, in.AuthenticationType)
	out.Username = direct.ValueOf(in.Username)
	out.TrustStoreFile = direct.ValueOf(in.TrustStoreFile)
	out.KeyStoreFile = direct.ValueOf(in.KeyStoreFile)
	return out
}

func GoldengateMicrosoftSqlserverConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateMicrosoftSqlserverConnectionProperties) *krm.GoldengateMicrosoftSqlserverConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateMicrosoftSqlserverConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.Database = direct.LazyPtr(in.GetDatabase())
	out.Host = direct.LazyPtr(in.GetHost())
	out.Port = direct.LazyPtr(in.GetPort())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.AdditionalAttributes = direct.Slice_FromProto(mapCtx, in.AdditionalAttributes, NameValuePair_FromProto)
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.SSLCAFile = direct.LazyPtr(in.GetSslCaFile())
	out.ServerCertificateValidationRequired = direct.LazyPtr(in.GetServerCertificateValidationRequired())
	return out
}

func GoldengateMicrosoftSqlserverConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateMicrosoftSqlserverConnectionProperties) *pb.GoldengateMicrosoftSqlserverConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateMicrosoftSqlserverConnectionProperties{}
	if oneof := GoldengateMicrosoftSqlserverConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateMicrosoftSqlserverConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Database = direct.ValueOf(in.Database)
	out.Host = direct.ValueOf(in.Host)
	out.Port = direct.ValueOf(in.Port)
	out.Username = direct.ValueOf(in.Username)
	out.AdditionalAttributes = direct.Slice_ToProto(mapCtx, in.AdditionalAttributes, NameValuePair_ToProto)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateMicrosoftSqlserverConnectionProperties_MicrosoftSqlserverSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.SslCaFile = direct.ValueOf(in.SSLCAFile)
	out.ServerCertificateValidationRequired = direct.ValueOf(in.ServerCertificateValidationRequired)
	return out
}

func GoldengateMongodbConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateMongodbConnectionProperties) *krm.GoldengateMongodbConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateMongodbConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TLSCertificateKeyFilePassword = direct.LazyPtr(in.GetTlsCertificateKeyFilePassword())
	if in.GetTlsCertificateKeyFilePasswordSecretVersion() != "" {
		out.TLSCertificateKeyFilePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetTlsCertificateKeyFilePasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.ConnectionString = direct.LazyPtr(in.GetConnectionString())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.DatabaseID = direct.LazyPtr(in.GetDatabaseId())
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.TLSCAFile = direct.LazyPtr(in.GetTlsCaFile())
	out.TLSCertificateKeyFile = direct.LazyPtr(in.GetTlsCertificateKeyFile())
	return out
}

func GoldengateMongodbConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateMongodbConnectionProperties) *pb.GoldengateMongodbConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateMongodbConnectionProperties{}
	if oneof := GoldengateMongodbConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateMongodbConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	if oneof := GoldengateMongodbConnectionProperties_TlsCertificateKeyFilePassword_ToProto(mapCtx, in.TLSCertificateKeyFilePassword); oneof != nil {
		out.TlsCertificateKeyFilePasswordOptions = oneof
	}
	if in.TLSCertificateKeyFilePasswordSecretVersionRef != nil {
		out.TlsCertificateKeyFilePasswordOptions = &pb.GoldengateMongodbConnectionProperties_TlsCertificateKeyFilePasswordSecretVersion{TlsCertificateKeyFilePasswordSecretVersion: in.TLSCertificateKeyFilePasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.ConnectionString = direct.ValueOf(in.ConnectionString)
	out.Username = direct.ValueOf(in.Username)
	out.DatabaseId = direct.ValueOf(in.DatabaseID)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateMongodbConnectionProperties_MongodbSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.TlsCaFile = direct.ValueOf(in.TLSCAFile)
	out.TlsCertificateKeyFile = direct.ValueOf(in.TLSCertificateKeyFile)
	return out
}

func GoldengateMysqlConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateMysqlConnectionProperties) *krm.GoldengateMysqlConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateMysqlConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.Host = direct.LazyPtr(in.GetHost())
	out.Port = direct.LazyPtr(in.GetPort())
	out.Database = direct.LazyPtr(in.GetDatabase())
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.SSLMode = direct.Enum_FromProto(mapCtx, in.GetSslMode())
	out.SSLCAFile = direct.LazyPtr(in.GetSslCaFile())
	out.SSLCrlFile = direct.LazyPtr(in.GetSslCrlFile())
	out.SSLCertFile = direct.LazyPtr(in.GetSslCertFile())
	out.SSLKeyFile = direct.LazyPtr(in.GetSslKeyFile())
	out.AdditionalAttributes = direct.Slice_FromProto(mapCtx, in.AdditionalAttributes, NameValuePair_FromProto)
	out.DbSystemID = direct.LazyPtr(in.GetDbSystemId())
	return out
}

func GoldengateMysqlConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateMysqlConnectionProperties) *pb.GoldengateMysqlConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateMysqlConnectionProperties{}
	if oneof := GoldengateMysqlConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateMysqlConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Username = direct.ValueOf(in.Username)
	out.Host = direct.ValueOf(in.Host)
	out.Port = direct.ValueOf(in.Port)
	out.Database = direct.ValueOf(in.Database)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateMysqlConnectionProperties_MysqlSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.SslMode = direct.Enum_ToProto[pb.GoldengateMysqlConnectionProperties_SSLMode](mapCtx, in.SSLMode)
	out.SslCaFile = direct.ValueOf(in.SSLCAFile)
	out.SslCrlFile = direct.ValueOf(in.SSLCrlFile)
	out.SslCertFile = direct.ValueOf(in.SSLCertFile)
	out.SslKeyFile = direct.ValueOf(in.SSLKeyFile)
	out.AdditionalAttributes = direct.Slice_ToProto(mapCtx, in.AdditionalAttributes, NameValuePair_ToProto)
	out.DbSystemId = direct.ValueOf(in.DbSystemID)
	return out
}

func GoldengateOracleConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateOracleConnectionProperties) *krm.GoldengateOracleConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateOracleConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.AuthenticationMode = direct.Enum_FromProto(mapCtx, in.GetAuthenticationMode())
	out.ConnectionString = direct.LazyPtr(in.GetConnectionString())
	out.SessionMode = direct.Enum_FromProto(mapCtx, in.GetSessionMode())
	if in.GetGcpOracleDatabaseId() != "" {
		out.GcpOracleDatabaseRef = &krm.OracleDatabaseAutonomousDatabaseRef{External: in.GetGcpOracleDatabaseId()}
	}
	out.WalletFile = direct.LazyPtr(in.GetWalletFile())
	return out
}

func GoldengateOracleConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateOracleConnectionProperties) *pb.GoldengateOracleConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateOracleConnectionProperties{}
	if oneof := GoldengateOracleConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateOracleConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Username = direct.ValueOf(in.Username)
	out.AuthenticationMode = direct.Enum_ToProto[pb.GoldengateOracleConnectionProperties_OracleAuthenticationMode](mapCtx, in.AuthenticationMode)
	out.ConnectionString = direct.ValueOf(in.ConnectionString)
	out.SessionMode = direct.Enum_ToProto[pb.GoldengateOracleConnectionProperties_SessionMode](mapCtx, in.SessionMode)
	if in.GcpOracleDatabaseRef != nil {
		out.GcpOracleDatabaseId = in.GcpOracleDatabaseRef.External
	}
	out.WalletFile = direct.ValueOf(in.WalletFile)
	return out
}

func GoldengatePostgresqlConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengatePostgresqlConnectionProperties) *krm.GoldengatePostgresqlConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengatePostgresqlConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.Database = direct.LazyPtr(in.GetDatabase())
	out.Host = direct.LazyPtr(in.GetHost())
	out.Port = direct.LazyPtr(in.GetPort())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.AdditionalAttributes = direct.Slice_FromProto(mapCtx, in.AdditionalAttributes, NameValuePair_FromProto)
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.SSLMode = direct.Enum_FromProto(mapCtx, in.GetSslMode())
	out.SSLCAFile = direct.LazyPtr(in.GetSslCaFile())
	out.SSLCrlFile = direct.LazyPtr(in.GetSslCrlFile())
	out.SSLCertFile = direct.LazyPtr(in.GetSslCertFile())
	out.SSLKeyFile = direct.LazyPtr(in.GetSslKeyFile())
	out.DbSystemID = direct.LazyPtr(in.GetDbSystemId())
	return out
}

func GoldengatePostgresqlConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengatePostgresqlConnectionProperties) *pb.GoldengatePostgresqlConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengatePostgresqlConnectionProperties{}
	if oneof := GoldengatePostgresqlConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengatePostgresqlConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Database = direct.ValueOf(in.Database)
	out.Host = direct.ValueOf(in.Host)
	out.Port = direct.ValueOf(in.Port)
	out.Username = direct.ValueOf(in.Username)
	out.AdditionalAttributes = direct.Slice_ToProto(mapCtx, in.AdditionalAttributes, NameValuePair_ToProto)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengatePostgresqlConnectionProperties_PostgresqlSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.SslMode = direct.Enum_ToProto[pb.GoldengatePostgresqlConnectionProperties_PostgresqlSslMode](mapCtx, in.SSLMode)
	out.SslCaFile = direct.ValueOf(in.SSLCAFile)
	out.SslCrlFile = direct.ValueOf(in.SSLCrlFile)
	out.SslCertFile = direct.ValueOf(in.SSLCertFile)
	out.SslKeyFile = direct.ValueOf(in.SSLKeyFile)
	out.DbSystemId = direct.ValueOf(in.DbSystemID)
	return out
}

func GoldengateRedisConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateRedisConnectionProperties) *krm.GoldengateRedisConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateRedisConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TrustStorePassword = direct.LazyPtr(in.GetTrustStorePassword())
	if in.GetTrustStorePasswordSecretVersion() != "" {
		out.TrustStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetTrustStorePasswordSecretVersion()}
	}
	out.KeyStorePassword = direct.LazyPtr(in.GetKeyStorePassword())
	if in.GetKeyStorePasswordSecretVersion() != "" {
		out.KeyStorePasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetKeyStorePasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.Servers = direct.LazyPtr(in.GetServers())
	out.SecurityProtocol = direct.Enum_FromProto(mapCtx, in.GetSecurityProtocol())
	out.AuthenticationType = direct.Enum_FromProto(mapCtx, in.GetAuthenticationType())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.RedisClusterID = direct.LazyPtr(in.GetRedisClusterId())
	out.TrustStoreFile = direct.LazyPtr(in.GetTrustStoreFile())
	out.KeyStoreFile = direct.LazyPtr(in.GetKeyStoreFile())
	return out
}

func GoldengateRedisConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateRedisConnectionProperties) *pb.GoldengateRedisConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateRedisConnectionProperties{}
	if oneof := GoldengateRedisConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateRedisConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	if oneof := GoldengateRedisConnectionProperties_TrustStorePassword_ToProto(mapCtx, in.TrustStorePassword); oneof != nil {
		out.TrustStorePasswordOptions = oneof
	}
	if in.TrustStorePasswordSecretVersionRef != nil {
		out.TrustStorePasswordOptions = &pb.GoldengateRedisConnectionProperties_TrustStorePasswordSecretVersion{TrustStorePasswordSecretVersion: in.TrustStorePasswordSecretVersionRef.External}
	}
	if oneof := GoldengateRedisConnectionProperties_KeyStorePassword_ToProto(mapCtx, in.KeyStorePassword); oneof != nil {
		out.KeyStorePasswordOptions = oneof
	}
	if in.KeyStorePasswordSecretVersionRef != nil {
		out.KeyStorePasswordOptions = &pb.GoldengateRedisConnectionProperties_KeyStorePasswordSecretVersion{KeyStorePasswordSecretVersion: in.KeyStorePasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.Servers = direct.ValueOf(in.Servers)
	out.SecurityProtocol = direct.Enum_ToProto[pb.GoldengateRedisConnectionProperties_RedisSecurityProtocol](mapCtx, in.SecurityProtocol)
	out.AuthenticationType = direct.Enum_ToProto[pb.GoldengateRedisConnectionProperties_RedisAuthenticationType](mapCtx, in.AuthenticationType)
	out.Username = direct.ValueOf(in.Username)
	out.RedisClusterId = direct.ValueOf(in.RedisClusterID)
	out.TrustStoreFile = direct.ValueOf(in.TrustStoreFile)
	out.KeyStoreFile = direct.ValueOf(in.KeyStoreFile)
	return out
}

func GoldengateSnowflakeConnectionProperties_FromProto(mapCtx *direct.MapContext, in *pb.GoldengateSnowflakeConnectionProperties) *krm.GoldengateSnowflakeConnectionProperties {
	if in == nil {
		return nil
	}
	out := &krm.GoldengateSnowflakeConnectionProperties{}
	out.Password = direct.LazyPtr(in.GetPassword())
	if in.GetPasswordSecretVersion() != "" {
		out.PasswordSecretVersionRef = &refsv1beta1.SecretManagerSecretVersionRef{External: in.GetPasswordSecretVersion()}
	}
	out.TechnologyType = direct.LazyPtr(in.GetTechnologyType())
	out.ConnectionURL = direct.LazyPtr(in.GetConnectionUrl())
	out.AuthenticationType = direct.Enum_FromProto(mapCtx, in.GetAuthenticationType())
	out.Username = direct.LazyPtr(in.GetUsername())
	out.PrivateKeyFile = direct.LazyPtr(in.GetPrivateKeyFile())
	out.PrivateKeyPassphraseSecret = direct.LazyPtr(in.GetPrivateKeyPassphraseSecret())
	return out
}

func GoldengateSnowflakeConnectionProperties_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateSnowflakeConnectionProperties) *pb.GoldengateSnowflakeConnectionProperties {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateSnowflakeConnectionProperties{}
	if oneof := GoldengateSnowflakeConnectionProperties_Password_ToProto(mapCtx, in.Password); oneof != nil {
		out.ConnectionPasswordOptions = oneof
	}
	if in.PasswordSecretVersionRef != nil {
		out.ConnectionPasswordOptions = &pb.GoldengateSnowflakeConnectionProperties_PasswordSecretVersion{PasswordSecretVersion: in.PasswordSecretVersionRef.External}
	}
	out.TechnologyType = direct.ValueOf(in.TechnologyType)
	out.ConnectionUrl = direct.ValueOf(in.ConnectionURL)
	out.AuthenticationType = direct.Enum_ToProto[pb.GoldengateSnowflakeConnectionProperties_AuthenticationType](mapCtx, in.AuthenticationType)
	out.Username = direct.ValueOf(in.Username)
	out.PrivateKeyFile = direct.ValueOf(in.PrivateKeyFile)
	out.PrivateKeyPassphraseSecret = direct.ValueOf(in.PrivateKeyPassphraseSecret)
	return out
}

func GoogleCloudStorageIcebergStorage_FromProto(mapCtx *direct.MapContext, in *pb.GoogleCloudStorageIcebergStorage) *krm.GoogleCloudStorageIcebergStorage {
	if in == nil {
		return nil
	}
	out := &krm.GoogleCloudStorageIcebergStorage{}
	if in.GetBucket() != "" {
		out.BucketRef = &storagev1beta1.StorageBucketRef{External: in.GetBucket()}
	}
	if in.GetProjectId() != "" {
		out.ProjectRef = &refsv1beta1.ProjectRef{External: in.GetProjectId()}
	}
	out.ServiceAccountKeyFile = direct.LazyPtr(in.GetServiceAccountKeyFile())
	return out
}

func GoogleCloudStorageIcebergStorage_ToProto(mapCtx *direct.MapContext, in *krm.GoogleCloudStorageIcebergStorage) *pb.GoogleCloudStorageIcebergStorage {
	if in == nil {
		return nil
	}
	out := &pb.GoogleCloudStorageIcebergStorage{}
	if in.BucketRef != nil {
		out.Bucket = in.BucketRef.External
	}
	if in.ProjectRef != nil {
		out.ProjectId = in.ProjectRef.External
	}
	out.ServiceAccountKeyFile = direct.ValueOf(in.ServiceAccountKeyFile)
	return out
}

func GoldengateOggDeployment_ToProto(mapCtx *direct.MapContext, in *krm.GoldengateOggDeployment) *pb.GoldengateOggDeployment {
	if in == nil {
		return nil
	}
	out := &pb.GoldengateOggDeployment{}
	if in.AdminPassword != nil {
		out.DeploymentPasswordOptions = &pb.GoldengateOggDeployment_AdminPassword{
			AdminPassword: *in.AdminPassword,
		}
	}
	if in.AdminPasswordSecretVersionRef != nil {
		out.DeploymentPasswordOptions = &pb.GoldengateOggDeployment_AdminPasswordSecretVersion{
			AdminPasswordSecretVersion: in.AdminPasswordSecretVersionRef.External,
		}
	}
	out.Deployment = direct.ValueOf(in.Deployment)
	out.AdminUsername = direct.ValueOf(in.AdminUsername)
	out.OggVersion = direct.ValueOf(in.OggVersion)
	return out
}

func OracleDatabaseDatabaseConnectionSpec_ToProto(mapCtx *direct.MapContext, in *krm.OracleDatabaseDatabaseConnectionSpec) *pb.DatabaseConnection {
	if in == nil {
		return nil
	}
	out := &pb.DatabaseConnection{}
	if in.WalletSecretVersionRef != nil {
		out.WalletSource = &pb.DatabaseConnection_WalletSecretVersion{
			WalletSecretVersion: in.WalletSecretVersionRef.External,
		}
	}
	if in.OdbNetworkRef != nil {
		out.NetworkConfiguration = &pb.DatabaseConnection_OdbNetwork{
			OdbNetwork: in.OdbNetworkRef.External,
		}
	}
	// MISSING: Name
	out.DisplayName = direct.ValueOf(in.DisplayName)
	out.Username = direct.ValueOf(in.Username)
	if in.PasswordSecretVersionRef != nil {
		out.PasswordSecretVersion = in.PasswordSecretVersionRef.External
	}
	out.ConnectionString = direct.ValueOf(in.ConnectionString)
	out.Labels = in.Labels
	return out
}
