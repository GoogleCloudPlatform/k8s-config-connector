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

package compute

import (
	"context"
	"fmt"

	krm "github.com/GoogleCloudPlatform/k8s-config-connector/apis/compute/v1beta1"
	krm_memorystore "github.com/GoogleCloudPlatform/k8s-config-connector/apis/memorystore/v1beta1"
	krm_redis "github.com/GoogleCloudPlatform/k8s-config-connector/apis/redis/v1beta1"
	"github.com/GoogleCloudPlatform/k8s-config-connector/pkg/k8s"

	refs "github.com/GoogleCloudPlatform/k8s-config-connector/apis/refs/v1beta1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func ResolveComputeAddress(ctx context.Context, reader client.Reader, src client.Object, ref *krm.ComputeAddressRef) (*krm.ComputeAddressRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeAddress, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeAddress",
	})
	if err != nil {
		return nil, err
	}

	if fwdRule, ok := src.(*krm.ComputeForwardingRule); ok && isPSCForwardingRule(&fwdRule.Spec) {
		selfLink, _, _ := unstructured.NestedString(computeAddress.Object, "status", "selfLink")
		if selfLink != "" {
			return &krm.ComputeAddressRef{External: selfLink}, nil
		}
		externalRef, _, _ := unstructured.NestedString(computeAddress.Object, "status", "externalRef")
		if externalRef != "" {
			return &krm.ComputeAddressRef{External: externalRef}, nil
		}
	}

	// targetField: address
	// See compute servicemappings for details
	// Because `spec.address` field is optional, we can't guarantee it always
	// exists in a successfully reconciled ComputeAddress CR, so we should use
	// the `status.observedState.address` instead.
	address, _, err := unstructured.NestedString(computeAddress.Object, "status", "observedState", "address")
	if err != nil || address == "" {
		return nil, fmt.Errorf("cannot get address for referenced %s %v (status.observedState.address is empty)", computeAddress.GetKind(), computeAddress.GetNamespace())
	}
	return &krm.ComputeAddressRef{
		External: address}, nil
}

func ResolveComputeServiceAttachment(ctx context.Context, reader client.Reader, src client.Object, ref *refs.ComputeServiceAttachmentRef) (*refs.ComputeServiceAttachmentRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeServiceAttachment, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeServiceAttachment",
	})
	if err != nil {
		return nil, err
	}

	// targetField: self_link
	// See compute servicemappings for details
	selfLink, _, err := unstructured.NestedString(computeServiceAttachment.Object, "status", "selfLink")
	if err != nil || selfLink == "" {
		return nil, fmt.Errorf("cannot get selfLink for referenced %s %v (status.selfLink is empty)", computeServiceAttachment.GetKind(), computeServiceAttachment.GetNamespace())
	}
	return &refs.ComputeServiceAttachmentRef{
		External: selfLink}, nil
}

func ResolveComputeTargetGrpcProxy(ctx context.Context, reader client.Reader, src client.Object, ref *refs.ComputeTargetGrpcProxyRef) (*refs.ComputeTargetGrpcProxyRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeTargetGrpcProxy, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeTargetGRPCProxy",
	})
	if err != nil {
		return nil, err
	}

	// targetField: self_link
	// See compute servicemappings for details
	selfLink, _, err := unstructured.NestedString(computeTargetGrpcProxy.Object, "status", "selfLink")
	if err != nil || selfLink == "" {
		return nil, fmt.Errorf("cannot get selfLink for referenced %s %v (status.selfLink is empty)", computeTargetGrpcProxy.GetKind(), computeTargetGrpcProxy.GetNamespace())
	}
	return &refs.ComputeTargetGrpcProxyRef{
		External: selfLink}, nil
}

func ResolveComputeTargetHTTPProxy(ctx context.Context, reader client.Reader, src client.Object, ref *refs.ComputeTargetHTTPProxyRef) (*refs.ComputeTargetHTTPProxyRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeTargetHTTPProxy, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeTargetHTTPProxy",
	})
	if err != nil {
		return nil, err
	}

	// targetField: self_link
	// See compute servicemappings for details
	selfLink, _, err := unstructured.NestedString(computeTargetHTTPProxy.Object, "status", "selfLink")
	if err != nil || selfLink == "" {
		return nil, fmt.Errorf("cannot get selfLink for referenced %s %v (status.selfLink is empty)", computeTargetHTTPProxy.GetKind(), computeTargetHTTPProxy.GetNamespace())
	}
	return &refs.ComputeTargetHTTPProxyRef{
		External: selfLink}, nil
}

func ResolveComputeTargetHTTPSProxy(ctx context.Context, reader client.Reader, src client.Object, ref *refs.ComputeTargetHTTPSProxyRef) (*refs.ComputeTargetHTTPSProxyRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeTargetHTTPSProxy, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeTargetHTTPSProxy",
	})
	if err != nil {
		return nil, err
	}

	// targetField: self_link
	// See compute servicemappings for details
	selfLink, _, err := unstructured.NestedString(computeTargetHTTPSProxy.Object, "status", "selfLink")
	if err != nil || selfLink == "" {
		return nil, fmt.Errorf("cannot get selfLink for referenced %s %v (status.selfLink is empty)", computeTargetHTTPSProxy.GetKind(), computeTargetHTTPSProxy.GetNamespace())
	}
	return &refs.ComputeTargetHTTPSProxyRef{
		External: selfLink}, nil
}

func ResolveComputeTargetSSLProxy(ctx context.Context, reader client.Reader, src client.Object, ref *refs.ComputeTargetSSLProxyRef) (*refs.ComputeTargetSSLProxyRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeTargetSSLProxy, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeTargetSSLProxy",
	})
	if err != nil {
		return nil, err
	}

	// targetField: self_link
	// See compute servicemappings for details
	selfLink, _, err := unstructured.NestedString(computeTargetSSLProxy.Object, "status", "selfLink")
	if err != nil || selfLink == "" {
		return nil, fmt.Errorf("cannot get selfLink for referenced %s %v (status.selfLink is empty)", computeTargetSSLProxy.GetKind(), computeTargetSSLProxy.GetNamespace())
	}
	return &refs.ComputeTargetSSLProxyRef{
		External: selfLink}, nil
}

func ResolveComputeTargetTCPProxy(ctx context.Context, reader client.Reader, src client.Object, ref *refs.ComputeTargetTCPProxyRef) (*refs.ComputeTargetTCPProxyRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeTargetTCPProxy, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeTargetTCPProxy",
	})
	if err != nil {
		return nil, err
	}

	// targetField: self_link
	// See compute servicemappings for details
	selfLink, _, err := unstructured.NestedString(computeTargetTCPProxy.Object, "status", "selfLink")
	if err != nil || selfLink == "" {
		return nil, fmt.Errorf("cannot get selfLink for referenced %s %v (status.selfLink is empty)", computeTargetTCPProxy.GetKind(), computeTargetTCPProxy.GetNamespace())
	}
	return &refs.ComputeTargetTCPProxyRef{
		External: selfLink}, nil
}

func ResolveComputeTargetVPNGateway(ctx context.Context, reader client.Reader, src client.Object, ref *refs.ComputeTargetVPNGatewayRef) (*refs.ComputeTargetVPNGatewayRef, error) {
	if ref == nil {
		return nil, nil
	}

	if ref.External != "" {
		if ref.Name != "" {
			return nil, fmt.Errorf("cannot specify both name and external on reference")
		}
		return ref, nil
	}

	if ref.Name == "" {
		return nil, fmt.Errorf("must specify either name or external on reference")
	}

	key := types.NamespacedName{
		Namespace: ref.Namespace,
		Name:      ref.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	computeTargetVPNGateway, err := resolveResourceName(ctx, reader, key, schema.GroupVersionKind{
		Group:   "compute.cnrm.cloud.google.com",
		Version: "v1beta1",
		Kind:    "ComputeTargetVPNGateway",
	})
	if err != nil {
		return nil, err
	}

	// targetField: self_link
	// See compute servicemappings for details
	selfLink, _, err := unstructured.NestedString(computeTargetVPNGateway.Object, "status", "selfLink")
	if err != nil || selfLink == "" {
		return nil, fmt.Errorf("cannot get selfLink for referenced %s %v (status.selfLink is empty)", computeTargetVPNGateway.GetKind(), computeTargetVPNGateway.GetNamespace())
	}
	return &refs.ComputeTargetVPNGatewayRef{
		External: selfLink}, nil
}

func ResolveMemorystoreInstanceServiceAttachment(ctx context.Context, reader client.Reader, src client.Object, ref *krm.MemorystoreInstanceServiceAttachment) (*refs.ComputeServiceAttachmentRef, error) {
	if ref.MemorystoreInstanceRef == nil || ref.MemorystoreInstanceRef.Name == "" {
		return nil, fmt.Errorf("must provide memorystoreInstanceRef.Name")
	}

	key := types.NamespacedName{
		Namespace: ref.MemorystoreInstanceRef.Namespace,
		Name:      ref.MemorystoreInstanceRef.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm_memorystore.MemorystoreInstanceGVK)
	if err := reader.Get(ctx, key, u); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, k8s.NewReferenceNotFoundError(u.GroupVersionKind(), key)
		}
		return nil, fmt.Errorf("error reading referenced %v %v: %w", u.GroupVersionKind().Kind, key, err)
	}

	instance := &krm_memorystore.MemorystoreInstance{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, instance); err != nil {
		return nil, fmt.Errorf("error converting %v %v to MemorystoreInstance: %w", u.GroupVersionKind().Kind, key, err)
	}

	// Read status.observedState.pscAttachmentDetails[MemorystoreInstanceServiceAttachmentIndex]
	// to retrieve the service attachment external.

	desiredConnectionType := ""
	if ref.ConnectionType != nil {
		desiredConnectionType = *ref.ConnectionType
	}

	observedState := instance.Status.ObservedState
	if observedState != nil {
		for _, item := range observedState.PscAttachmentDetails {
			connectionType := valueOf(item.ConnectionType)
			serviceAttachment := valueOf(item.ServiceAttachment)

			if connectionType == desiredConnectionType {
				if serviceAttachment != "" {
					return &refs.ComputeServiceAttachmentRef{External: serviceAttachment}, nil
				}
			}
		}
	}

	return nil, fmt.Errorf("no pscAttachmentDetails found for %s %v with connection type %q", instance.GroupVersionKind(), key, desiredConnectionType)
}

func ResolveRedisClusterServiceAttachment(ctx context.Context, reader client.Reader, src client.Object, ref *krm.RedisClusterServiceAttachment) (*refs.ComputeServiceAttachmentRef, error) {
	if ref.RedisClusterRef == nil || ref.RedisClusterRef.Name == "" {
		return nil, fmt.Errorf("must provide memorystoreInstanceRef.Name")
	}

	key := types.NamespacedName{
		Namespace: ref.RedisClusterRef.Namespace,
		Name:      ref.RedisClusterRef.Name,
	}
	if key.Namespace == "" {
		key.Namespace = src.GetNamespace()
	}

	u := &unstructured.Unstructured{}
	u.SetGroupVersionKind(krm_redis.RedisClusterGVK)
	if err := reader.Get(ctx, key, u); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, k8s.NewReferenceNotFoundError(u.GroupVersionKind(), key)
		}
		return nil, fmt.Errorf("error reading referenced %v %v: %w", u.GroupVersionKind().Kind, key, err)
	}

	cluster := &krm_redis.RedisCluster{}
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(u.Object, cluster); err != nil {
		return nil, fmt.Errorf("error converting %v %v to RedisCluster: %w", u.GroupVersionKind().Kind, key, err)
	}

	// Read status.observedState.pscServiceAttachments
	// to retrieve the service attachment external.

	desiredConnectionType := ""
	if ref.ConnectionType != nil {
		desiredConnectionType = *ref.ConnectionType
	}

	observedState := cluster.Status.ObservedState
	if observedState != nil {
		for _, item := range observedState.PSCServiceAttachments {
			connectionType := valueOf(item.ConnectionType)
			serviceAttachment := valueOf(item.ServiceAttachment)

			if connectionType == desiredConnectionType {
				if serviceAttachment != "" {
					return &refs.ComputeServiceAttachmentRef{External: serviceAttachment}, nil
				}
			}
		}
	}

	return nil, fmt.Errorf("no pscServiceAttachments found for %s %v with connection type %q", cluster.GroupVersionKind(), key, desiredConnectionType)
}

func valueOf[T any](v *T) T {
	if v == nil {
		var zero T
		return zero
	}
	return *v
}

func resolveForwardingRuleRefs(ctx context.Context, reader client.Reader, obj *krm.ComputeForwardingRule) error {
	// Get backend service
	if obj.Spec.BackendServiceRef != nil {
		normalizedExternal, err := obj.Spec.BackendServiceRef.NormalizedExternal(ctx, reader, obj.GetNamespace())
		if err != nil {
			return err

		}
		obj.Spec.BackendServiceRef.External = normalizedExternal
	}

	// Get target, target is optional
	if obj.Spec.Target != nil {
		// Get target MemorystoreInstanceServiceAttachmentRef
		if memorystoreInstanceServiceAttachment := obj.Spec.Target.MemorystoreInstanceServiceAttachment; memorystoreInstanceServiceAttachment != nil {
			serviceAttachmentRef, err := ResolveMemorystoreInstanceServiceAttachment(ctx, reader, obj, obj.Spec.Target.MemorystoreInstanceServiceAttachment)
			if err != nil {
				return err

			}
			obj.Spec.Target.MemorystoreInstanceServiceAttachment = nil
			obj.Spec.Target.ServiceAttachmentRef = serviceAttachmentRef
		}

		// Get target RedisClusterServiceAttachmentRef
		if redisClusterServiceAttachment := obj.Spec.Target.RedisClusterServiceAttachment; redisClusterServiceAttachment != nil {
			serviceAttachmentRef, err := ResolveRedisClusterServiceAttachment(ctx, reader, obj, obj.Spec.Target.RedisClusterServiceAttachment)
			if err != nil {
				return err

			}
			obj.Spec.Target.RedisClusterServiceAttachment = nil
			obj.Spec.Target.ServiceAttachmentRef = serviceAttachmentRef
		}

		// Get target ServiceAttachment
		if obj.Spec.Target.ServiceAttachmentRef != nil {
			serviceAttachmentRef, err := ResolveComputeServiceAttachment(ctx, reader, obj, obj.Spec.Target.ServiceAttachmentRef)
			if err != nil {
				return err

			}
			obj.Spec.Target.ServiceAttachmentRef.External = serviceAttachmentRef.External
		}

		// Get target ComputeTargetGRPCProxyRef
		if obj.Spec.Target.TargetGRPCProxyRef != nil {
			targetGRPCProxyRef, err := ResolveComputeTargetGrpcProxy(ctx, reader, obj, obj.Spec.Target.TargetGRPCProxyRef)
			if err != nil {
				return err

			}
			obj.Spec.Target.TargetGRPCProxyRef.External = targetGRPCProxyRef.External
		}

		// Get target ComputeTargetHTTPProxy
		if obj.Spec.Target.TargetHTTPProxyRef != nil {
			targetHTTPProxyRef, err := ResolveComputeTargetHTTPProxy(ctx, reader, obj, obj.Spec.Target.TargetHTTPProxyRef)
			if err != nil {
				return err

			}
			obj.Spec.Target.TargetHTTPProxyRef.External = targetHTTPProxyRef.External
		}

		// Get target ComputeTargetHTTPSProxy
		if obj.Spec.Target.TargetHTTPSProxyRef != nil {
			targetHTTPSProxyRef, err := ResolveComputeTargetHTTPSProxy(ctx, reader, obj, obj.Spec.Target.TargetHTTPSProxyRef)
			if err != nil {
				return err

			}
			obj.Spec.Target.TargetHTTPSProxyRef.External = targetHTTPSProxyRef.External
		}

		// Get target TargetVPNGateway
		if obj.Spec.Target.TargetVPNGatewayRef != nil {
			targetVPNGatewayRef, err := ResolveComputeTargetVPNGateway(ctx, reader, obj, obj.Spec.Target.TargetVPNGatewayRef)
			if err != nil {
				return err

			}
			obj.Spec.Target.TargetVPNGatewayRef.External = targetVPNGatewayRef.External
		}

		// Get target SSLProxy
		if obj.Spec.Target.TargetSSLProxyRef != nil {
			targetSSLProxyRef, err := ResolveComputeTargetSSLProxy(ctx, reader, obj, obj.Spec.Target.TargetSSLProxyRef)
			if err != nil {
				return err

			}
			obj.Spec.Target.TargetSSLProxyRef.External = targetSSLProxyRef.External
		}

		// Get target TCPProxy
		if obj.Spec.Target.TargetTCPProxyRef != nil {
			targetTCPProxyRef, err := ResolveComputeTargetTCPProxy(ctx, reader, obj, obj.Spec.Target.TargetTCPProxyRef)
			if err != nil {
				return err

			}
			obj.Spec.Target.TargetTCPProxyRef.External = targetTCPProxyRef.External
		}
	}
	return nil
}
