/*
Copyright 2026 The Kubernetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package docker

import (
	"strings"
	"testing"

	"sigs.k8s.io/kind/pkg/internal/apis/config"
)

func TestRunArgsForNodeMacvlanOmitsPortMappings(t *testing.T) {
	node := &config.Node{
		Role:  config.ControlPlaneRole,
		Image: "node-image",
		ExtraPortMappings: []config.PortMapping{{
			HostPort:      6443,
			ContainerPort: 6443,
		}},
	}

	args, err := runArgsForNode(node, config.IPv4Family, "test-control-plane", nil, "macvlan")
	if err != nil {
		t.Fatalf("runArgsForNode() error = %v", err)
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, "--publish=") {
			t.Fatalf("macvlan network should not publish ports, got %q", arg)
		}
	}
}

func TestRunArgsForNodeBridgeKeepsPortMappings(t *testing.T) {
	node := &config.Node{
		Role:  config.ControlPlaneRole,
		Image: "node-image",
		ExtraPortMappings: []config.PortMapping{{
			HostPort:      6443,
			ContainerPort: 6443,
		}},
	}

	args, err := runArgsForNode(node, config.IPv4Family, "test-control-plane", nil, "bridge")
	if err != nil {
		t.Fatalf("runArgsForNode() error = %v", err)
	}
	if !containsPortPublishArg(args) {
		t.Fatalf("bridge network should publish ports, got args %v", args)
	}
}

func TestRunArgsForLoadBalancerMacvlanOmitsPortMapping(t *testing.T) {
	cfg := testLoadBalancerConfig()
	args, err := runArgsForLoadBalancer(cfg, "test-external-load-balancer", nil, "macvlan")
	if err != nil {
		t.Fatalf("runArgsForLoadBalancer() error = %v", err)
	}
	if containsPortPublishArg(args) {
		t.Fatalf("macvlan network should not publish ports, got args %v", args)
	}
}

func TestRunArgsForLoadBalancerBridgeKeepsPortMapping(t *testing.T) {
	cfg := testLoadBalancerConfig()
	args, err := runArgsForLoadBalancer(cfg, "test-external-load-balancer", nil, "bridge")
	if err != nil {
		t.Fatalf("runArgsForLoadBalancer() error = %v", err)
	}
	if !containsPortPublishArg(args) {
		t.Fatalf("bridge network should publish ports, got args %v", args)
	}
}

func TestAPIServerEndpointFromNodeIPs(t *testing.T) {
	tests := []struct {
		name string
		ipv4 string
		ipv6 string
		want string
	}{
		{name: "IPv4 preferred", ipv4: "192.0.2.10", ipv6: "2001:db8::10", want: "192.0.2.10:6443"},
		{name: "IPv6 only", ipv6: "2001:db8::10", want: "[2001:db8::10]:6443"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := apiServerEndpointFromNodeIPs(tt.ipv4, tt.ipv6)
			if err != nil {
				t.Fatalf("apiServerEndpointFromNodeIPs() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("apiServerEndpointFromNodeIPs() = %q, want %q", got, tt.want)
			}
		})
	}
}

func containsPortPublishArg(args []string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "--publish=") {
			return true
		}
	}
	return false
}

func testLoadBalancerConfig() *config.Cluster {
	return &config.Cluster{
		Name: "test",
		Networking: config.Networking{
			IPFamily:         config.IPv4Family,
			APIServerAddress: "127.0.0.1",
			APIServerPort:    6443,
		},
	}
}
