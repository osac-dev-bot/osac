/*
Copyright (c) 2026 Red Hat Inc.

Licensed under the Apache License, Version 2.0 (the "License"); you may not use this file except in compliance with the
License. You may obtain a copy of the License at

  http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software distributed under the License is distributed on an
"AS IS" BASIS, WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the License for the specific
language governing permissions and limitations under the License.
*/

package it

import (
	"context"
	"slices"
	"testing"

	privatev1 "github.com/osac-project/osac/proto/gen/osac/private/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

type concurrentSubnetFinalizerClient struct {
	privatev1.SubnetsClient
	object         *privatev1.Subnet
	getCalls       int
	updateRequests []*privatev1.SubnetsUpdateRequest
}

func (c *concurrentSubnetFinalizerClient) Get(
	_ context.Context, request *privatev1.SubnetsGetRequest, _ ...grpc.CallOption,
) (*privatev1.SubnetsGetResponse, error) {
	c.getCalls++
	if request.GetId() != c.object.GetId() {
		return nil, status.Error(codes.NotFound, "Subnet not found")
	}
	return privatev1.SubnetsGetResponse_builder{
		Object: proto.Clone(c.object).(*privatev1.Subnet),
	}.Build(), nil
}

func (c *concurrentSubnetFinalizerClient) Update(
	_ context.Context, request *privatev1.SubnetsUpdateRequest, _ ...grpc.CallOption,
) (*privatev1.SubnetsUpdateResponse, error) {
	c.updateRequests = append(c.updateRequests, proto.Clone(request).(*privatev1.SubnetsUpdateRequest))
	if len(c.updateRequests) == 1 {
		// A controller adds a finalizer after the fixture's first Get.
		c.object.GetMetadata().SetFinalizers(append(c.object.GetMetadata().GetFinalizers(), "controller-added"))
		c.object.GetMetadata().SetVersion(c.object.GetMetadata().GetVersion() + 1)
		return nil, status.Error(codes.Aborted, "object has been modified")
	}
	if request.GetObject().GetMetadata().GetVersion() != c.object.GetMetadata().GetVersion() {
		return nil, status.Error(codes.Aborted, "object has been modified")
	}
	c.object = proto.Clone(request.GetObject()).(*privatev1.Subnet)
	return privatev1.SubnetsUpdateResponse_builder{
		Object: proto.Clone(c.object).(*privatev1.Subnet),
	}.Build(), nil
}

func TestAddSubnetHoldFinalizerRetriesAbortedAndPreservesCurrentFinalizers(t *testing.T) {
	client := &concurrentSubnetFinalizerClient{object: privatev1.Subnet_builder{
		Id: "subnet-123",
		Metadata: privatev1.Metadata_builder{
			Version:    1,
			Finalizers: []string{"controller-existing"},
		}.Build(),
	}.Build()}

	if err := addSubnetHoldFinalizer(context.Background(), client, "subnet-123"); err != nil {
		t.Fatalf("add hold finalizer: %v", err)
	}
	if client.getCalls != 2 || len(client.updateRequests) != 2 {
		t.Fatalf("expected a fresh Get and Update after conflict, got %d Gets and %d Updates",
			client.getCalls, len(client.updateRequests))
	}
	for i, request := range client.updateRequests {
		if len(request.GetUpdateMask().GetPaths()) != 1 || request.GetUpdateMask().GetPaths()[0] != "metadata.finalizers" {
			t.Fatalf("update %d must change only metadata.finalizers: %v", i, request.GetUpdateMask().GetPaths())
		}
	}
	want := []string{"controller-existing", "controller-added", "test.osac.openshift.io/hold"}
	if got := client.object.GetMetadata().GetFinalizers(); !slices.Equal(got, want) {
		t.Fatalf("finalizers = %v, want %v", got, want)
	}
}
