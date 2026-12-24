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

package binaryauthorization

import (
	pb "cloud.google.com/go/binaryauthorization/apiv1/binaryauthorizationpb"
	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/binaryauthorization/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/controller/direct"
)

func BinaryAuthorizationAttestorSpec_FromProto(mapCtx *direct.MapContext, in *pb.Attestor) *krm.BinaryAuthorizationAttestorSpec {
	if in == nil {
		return nil
	}
	out := &krm.BinaryAuthorizationAttestorSpec{}
	out.Description = direct.LazyPtr(in.GetDescription())
	if note := in.GetUserOwnedGrafeasNote(); note != nil {
		out.UserOwnedDrydockNote = AttestorUserOwnedDrydockNote_FromProto(mapCtx, note)
	}
	return out
}

func BinaryAuthorizationAttestorSpec_ToProto(mapCtx *direct.MapContext, in *krm.BinaryAuthorizationAttestorSpec) *pb.Attestor {
	if in == nil {
		return nil
	}
	out := &pb.Attestor{}
	out.Description = direct.ValueOf(in.Description)
	if in.UserOwnedDrydockNote != nil {
		out.AttestorType = &pb.Attestor_UserOwnedGrafeasNote{
			UserOwnedGrafeasNote: AttestorUserOwnedDrydockNote_ToProto(mapCtx, in.UserOwnedDrydockNote),
		}
	}
	return out
}

func AttestorUserOwnedDrydockNote_FromProto(mapCtx *direct.MapContext, in *pb.UserOwnedGrafeasNote) *krm.AttestorUserOwnedDrydockNote {
	if in == nil {
		return nil
	}
	out := &krm.AttestorUserOwnedDrydockNote{}
	if in.GetNoteReference() != "" {
		out.NoteRef = krm.AttestorNoteRef{
			External: in.GetNoteReference(),
		}
	}
	out.PublicKeys = direct.Slice_FromProto(mapCtx, in.GetPublicKeys(), AttestorPublicKeys_FromProto)
	return out
}

func AttestorUserOwnedDrydockNote_ToProto(mapCtx *direct.MapContext, in *krm.AttestorUserOwnedDrydockNote) *pb.UserOwnedGrafeasNote {
	if in == nil {
		return nil
	}
	out := &pb.UserOwnedGrafeasNote{}
	out.NoteReference = in.NoteRef.External
	out.PublicKeys = direct.Slice_ToProto(mapCtx, in.PublicKeys, AttestorPublicKeys_ToProto)
	return out
}

func AttestorPublicKeys_FromProto(mapCtx *direct.MapContext, in *pb.AttestorPublicKey) *krm.AttestorPublicKeys {
	if in == nil {
		return nil
	}
	out := &krm.AttestorPublicKeys{}
	out.Comment = direct.LazyPtr(in.GetComment())
	out.Id = direct.LazyPtr(in.GetId())
	if in.GetAsciiArmoredPgpPublicKey() != "" {
		out.AsciiArmoredPgpPublicKey = direct.LazyPtr(in.GetAsciiArmoredPgpPublicKey())
	}
	if in.GetPkixPublicKey() != nil {
		out.PkixPublicKey = AttestorPkixPublicKey_FromProto(mapCtx, in.GetPkixPublicKey())
	}
	return out
}

func AttestorPublicKeys_ToProto(mapCtx *direct.MapContext, in *krm.AttestorPublicKeys) *pb.AttestorPublicKey {
	if in == nil {
		return nil
	}
	out := &pb.AttestorPublicKey{}
	out.Comment = direct.ValueOf(in.Comment)
	out.Id = direct.ValueOf(in.Id)
	if in.AsciiArmoredPgpPublicKey != nil {
		out.PublicKey = &pb.AttestorPublicKey_AsciiArmoredPgpPublicKey{
			AsciiArmoredPgpPublicKey: direct.ValueOf(in.AsciiArmoredPgpPublicKey),
		}
	}
	if in.PkixPublicKey != nil {
		out.PublicKey = &pb.AttestorPublicKey_PkixPublicKey{
			PkixPublicKey: AttestorPkixPublicKey_ToProto(mapCtx, in.PkixPublicKey),
		}
	}
	return out
}

func AttestorPkixPublicKey_FromProto(mapCtx *direct.MapContext, in *pb.PkixPublicKey) *krm.AttestorPkixPublicKey {
	if in == nil {
		return nil
	}
	out := &krm.AttestorPkixPublicKey{}
	out.PublicKeyPem = direct.LazyPtr(in.GetPublicKeyPem())
	out.SignatureAlgorithm = direct.Enum_FromProto(mapCtx, in.GetSignatureAlgorithm())
	return out
}

func AttestorPkixPublicKey_ToProto(mapCtx *direct.MapContext, in *krm.AttestorPkixPublicKey) *pb.PkixPublicKey {
	if in == nil {
		return nil
	}
	out := &pb.PkixPublicKey{}
	out.PublicKeyPem = direct.ValueOf(in.PublicKeyPem)
	out.SignatureAlgorithm = direct.Enum_ToProto[pb.PkixPublicKey_SignatureAlgorithm](mapCtx, in.SignatureAlgorithm)
	return out
}
