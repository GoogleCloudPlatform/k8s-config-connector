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

package bigqueryreservation

import (
	pb "cloud.google.com/go/bigquery/reservation/apiv1/reservationpb"
	bigqueryreservationv1alpha1 "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryreservation/v1alpha1"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/bigqueryreservation/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func BigQueryReservationReservationSpec_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryReservationReservationSpec) *pb.Reservation {
	if in == nil {
		return nil
	}
	out := &pb.Reservation{}
	// MISSING: Name
	out.SlotCapacity = direct.ValueOf(in.SlotCapacity)
	out.IgnoreIdleSlots = direct.ValueOf(in.IgnoreIdleSlots)
	out.Autoscale = AutoscaleSpec_v1beta1_ToProto(mapCtx, in.Autoscale)
	out.Concurrency = direct.ValueOf(in.Concurrency)
	// MISSING: CreationTime
	// MISSING: UpdateTime
	// MISSING: MultiRegionAuxiliary
	out.Edition = direct.Enum_ToProto[pb.Edition](mapCtx, in.Edition)
	if in.MaxSlots != nil {
		out.MaxSlots = direct.PtrTo(*in.MaxSlots)
	}
	out.ScalingMode = direct.Enum_ToProto[pb.Reservation_ScalingMode](mapCtx, in.ScalingMode)
	// MISSING: ReplicationStatus
	out.SecondaryLocation = FailoverSpec_ToProto(mapCtx, in.FailOver)
	out.SchedulingPolicy = SchedulingPolicy_ToProto(mapCtx, in.SchedulingPolicy)
	if in.ReservationGroupRef != nil {
		out.ReservationGroup = in.ReservationGroupRef.External
	}
	return out
}

func BigQueryReservationReservationObservedState_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryReservationReservationObservedState) *pb.Reservation {
	if in == nil {
		return nil
	}
	out := &pb.Reservation{}
	// MISSING: Name
	out.Autoscale = AutoscaleObservedState_v1beta1_ToProto(mapCtx, in.Autoscale)
	out.PrimaryLocation, out.SecondaryLocation, out.OriginalPrimaryLocation = FailoverObservedState_ToProto(mapCtx, in.FailOver)
	// MISSING: CreationTime
	// MISSING: UpdateTime
	// MISSING: MultiRegionAuxiliary
	// MISSING: MaxSlots
	// MISSING: ScalingMode
	// MISSING: ReplicationStatus
	return out
}

func BigQueryReservationReservationObservedState_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Reservation) *krm.BigQueryReservationReservationObservedState {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryReservationReservationObservedState{}
	// MISSING: Name
	out.Autoscale = AutoscaleObservedState_v1beta1_FromProto(mapCtx, in.GetAutoscale())
	// MISSING: CreationTime
	// MISSING: CreationTime
	// MISSING: UpdateTime
	out.FailOver = FailoverObservedState_FromProto(mapCtx, in)
	return out
}

func FailoverSpec_ToProto(mapCtx *direct.MapContext, in *krm.FailoverSpec) string {
	if in == nil {
		return ""
	}
	return direct.ValueOf(in.SecondaryLocation)
}

func FailoverObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Reservation) *krm.FailoverObservedState {
	if in == nil {
		return nil
	}
	if in.PrimaryLocation == "" && in.SecondaryLocation == "" && in.OriginalPrimaryLocation == "" {
		return nil
	}
	out := &krm.FailoverObservedState{}
	out.PrimaryLocation = direct.LazyPtr(in.PrimaryLocation)
	out.SecondaryLocation = direct.LazyPtr(in.SecondaryLocation)
	out.OriginalPrimaryLocation = direct.LazyPtr(in.OriginalPrimaryLocation)
	return out
}

func FailoverObservedState_ToProto(mapCtx *direct.MapContext, in *krm.FailoverObservedState) (string, string, string) {
	if in == nil {
		return "", "", ""
	}
	return direct.ValueOf(in.PrimaryLocation), direct.ValueOf(in.SecondaryLocation), direct.ValueOf(in.OriginalPrimaryLocation)
}

func AutoscaleSpec_v1beta1_ToProto(mapCtx *direct.MapContext, in *krm.AutoscaleSpec) *pb.Reservation_Autoscale {
	if in == nil {
		return nil
	}
	out := &pb.Reservation_Autoscale{}
	out.MaxSlots = direct.ValueOf(in.MaxSlots)
	return out
}

func AutoscaleSpec_v1beta1_FromProto(mapctx *direct.MapContext, in *pb.Reservation_Autoscale) *krm.AutoscaleSpec {
	if in == nil {
		return nil
	}
	out := &krm.AutoscaleSpec{}
	out.MaxSlots = direct.LazyPtr(in.MaxSlots)
	return out
}

func AutoscaleObservedState_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Reservation_Autoscale) *krm.AutoscaleObservedState {
	if in == nil {
		return nil
	}
	out := &krm.AutoscaleObservedState{}
	if out.CurrentSlots = direct.LazyPtr(in.GetCurrentSlots()); out.CurrentSlots == nil {
		return nil
	}
	return out
}

func BigQueryReservationReservationSpec_v1beta1_FromProto(mapCtx *direct.MapContext, in *pb.Reservation) *krm.BigQueryReservationReservationSpec {
	if in == nil {
		return nil
	}
	out := &krm.BigQueryReservationReservationSpec{}
	// MISSING: Name
	out.SlotCapacity = direct.LazyPtr(in.GetSlotCapacity())
	out.IgnoreIdleSlots = direct.LazyPtr(in.GetIgnoreIdleSlots())
	out.Autoscale = AutoscaleSpec_v1beta1_FromProto(mapCtx, in.GetAutoscale())
	out.Concurrency = direct.LazyPtr(in.GetConcurrency())
	// MISSING: CreationTime
	// MISSING: UpdateTime
	// MISSING: MultiRegionAuxiliary
	out.Edition = direct.Enum_FromProto(mapCtx, in.GetEdition())

	out.FailOver = FailoverSpec_FromProto(mapCtx, in)
	if in.GetReservationGroup() != "" {
		out.ReservationGroupRef = &bigqueryreservationv1alpha1.BigQueryReservationReservationGroupRef{
			External: in.GetReservationGroup(),
		}
	}
	if in.MaxSlots != nil {
		out.MaxSlots = direct.PtrTo(*in.MaxSlots)
	}
	out.ScalingMode = direct.Enum_FromProto(mapCtx, in.GetScalingMode())
	// MISSING: ReplicationStatus
	out.SchedulingPolicy = SchedulingPolicy_FromProto(mapCtx, in.GetSchedulingPolicy())
	return out
}
func FailoverSpec_FromProto(mapCtx *direct.MapContext, in *pb.Reservation) *krm.FailoverSpec {
	if in == nil {
		return nil
	}
	out := &krm.FailoverSpec{}
	out.SecondaryLocation = &in.SecondaryLocation
	return out
}

func BigQueryReservationReservationSpec_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryReservationReservationSpec) *pb.Reservation {
	return BigQueryReservationReservationSpec_v1beta1_ToProto(mapCtx, in)
}

func BigQueryReservationReservationSpec_FromProto(mapCtx *direct.MapContext, in *pb.Reservation) *krm.BigQueryReservationReservationSpec {
	return BigQueryReservationReservationSpec_v1beta1_FromProto(mapCtx, in)
}

func BigQueryReservationReservationObservedState_ToProto(mapCtx *direct.MapContext, in *krm.BigQueryReservationReservationObservedState) *pb.Reservation {
	return BigQueryReservationReservationObservedState_v1beta1_ToProto(mapCtx, in)
}

func BigQueryReservationReservationObservedState_FromProto(mapCtx *direct.MapContext, in *pb.Reservation) *krm.BigQueryReservationReservationObservedState {
	return BigQueryReservationReservationObservedState_v1beta1_FromProto(mapCtx, in)
}

func SchedulingPolicy_ToProto(mapCtx *direct.MapContext, in *krm.SchedulingPolicy) *pb.SchedulingPolicy {
	if in == nil {
		return nil
	}
	out := &pb.SchedulingPolicy{}
	out.Concurrency = in.Concurrency
	out.MaxSlots = in.MaxSlots
	return out
}

func SchedulingPolicy_FromProto(mapCtx *direct.MapContext, in *pb.SchedulingPolicy) *krm.SchedulingPolicy {
	if in == nil {
		return nil
	}
	out := &krm.SchedulingPolicy{}
	out.Concurrency = in.Concurrency
	out.MaxSlots = in.MaxSlots
	return out
}
