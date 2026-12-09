// Copyright 2025 Google LLC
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

package mockdns

import (
	pb "github.com/GoogleCloudPlatform/k8s-config-connector/mockgcp/generated/google/cloud/dns/v1"
)

func PtrTo[T any](t T) *T {
	return &t
}

func ValueOf[T any](ptr *T) T {
	if ptr == nil {
		var zero T
		return zero
	}
	return *ptr
}

func populateGeoPolicy(geo *pb.RRSetRoutingPolicyGeoPolicy) {
	if geo == nil {
		return
	}
	if geo.Kind == nil {
		geo.Kind = PtrTo("dns#rRSetRoutingPolicyGeoPolicy")
	}
	if geo.EnableFencing == nil {
		geo.EnableFencing = PtrTo(false)
	}
	for _, item := range geo.Items {
		if item.Kind == nil {
			item.Kind = PtrTo("dns#rRSetRoutingPolicyGeoPolicyGeoPolicyItem")
		}
		if item.SignatureRrdatas == nil {
			item.SignatureRrdatas = []string{}
		}
		if item.Rrdatas == nil {
			item.Rrdatas = []string{}
		}
	}
}

func populateWrrPolicy(wrr *pb.RRSetRoutingPolicyWrrPolicy) {
	if wrr == nil {
		return
	}
	if wrr.Kind == nil {
		wrr.Kind = PtrTo("dns#rRSetRoutingPolicyWrrPolicy")
	}
	for _, item := range wrr.Items {
		if item.Kind == nil {
			item.Kind = PtrTo("dns#rRSetRoutingPolicyWrrPolicyWrrPolicyItem")
		}
		if item.SignatureRrdatas == nil {
			item.SignatureRrdatas = []string{}
		}
		if item.Rrdatas == nil {
			item.Rrdatas = []string{}
		}
	}
}

func populateHealthCheckTargets(targets *pb.RRSetRoutingPolicyHealthCheckTargets) {
	if targets == nil {
		return
	}
	for _, lb := range targets.InternalLoadBalancers {
		if lb.Kind == nil {
			lb.Kind = PtrTo("dns#rRSetRoutingPolicyLoadBalancerTarget")
		}
	}
}

func populatePrimaryBackupPolicy(pbPolicy *pb.RRSetRoutingPolicyPrimaryBackupPolicy) {
	if pbPolicy == nil {
		return
	}
	if pbPolicy.Kind == nil {
		pbPolicy.Kind = PtrTo("dns#rRSetRoutingPolicyPrimaryBackupPolicy")
	}
	if pbPolicy.TrickleTraffic == nil {
		pbPolicy.TrickleTraffic = PtrTo(float64(0))
	}
	populateGeoPolicy(pbPolicy.BackupGeoTargets)
	populateHealthCheckTargets(pbPolicy.PrimaryTargets)
}

func populateResourceRecordSet(obj *pb.ResourceRecordSet) {
	if obj == nil {
		return
	}
	if obj.Kind == nil {
		obj.Kind = PtrTo("dns#resourceRecordSet")
	}
	if obj.SignatureRrdatas == nil {
		obj.SignatureRrdatas = []string{}
	}
	if obj.Rrdatas == nil {
		obj.Rrdatas = []string{}
	}
	if obj.RoutingPolicy != nil {
		if obj.RoutingPolicy.Kind == nil {
			obj.RoutingPolicy.Kind = PtrTo("dns#rRSetRoutingPolicy")
		}
		populateWrrPolicy(obj.RoutingPolicy.Wrr)
		populateGeoPolicy(obj.RoutingPolicy.Geo)
		populatePrimaryBackupPolicy(obj.RoutingPolicy.PrimaryBackup)
	}
}

func populateChange(change *pb.Change) {
	if change == nil {
		return
	}
	if change.Kind == nil {
		change.Kind = PtrTo("dns#change")
	}
	if change.Additions == nil {
		change.Additions = []*pb.ResourceRecordSet{}
	}
	if change.Deletions == nil {
		change.Deletions = []*pb.ResourceRecordSet{}
	}
	for _, rrset := range change.Additions {
		populateResourceRecordSet(rrset)
	}
	for _, rrset := range change.Deletions {
		populateResourceRecordSet(rrset)
	}
}
