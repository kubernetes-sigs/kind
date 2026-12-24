/*
Copyright The Kubernetes Authors.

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

// Package completion provides shared shell completion helpers for kind CLI commands.
package completion

import (
	"strings"

	"github.com/spf13/cobra"

	"sigs.k8s.io/kind/pkg/cluster"
	"sigs.k8s.io/kind/pkg/internal/runtime"
	"sigs.k8s.io/kind/pkg/log"
)

// ClusterNames returns a cobra completion function that lists existing kind clusters.
func ClusterNames(logger log.Logger) func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return clusterNames(func() ([]string, error) {
		return cluster.NewProvider(
			cluster.ProviderWithLogger(logger),
			runtime.GetDefault(logger),
		).List()
	})
}

func clusterNames(listClusters func() ([]string, error)) func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		clusters, err := listClusters()
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		return clusters, cobra.ShellCompDirectiveNoFileComp
	}
}

// NodeNames returns a cobra completion function that lists the internal nodes
// in the cluster selected by the command's --name flag.
func NodeNames(logger log.Logger) func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		name, err := cmd.Flags().GetString("name")
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		provider := cluster.NewProvider(cluster.ProviderWithLogger(logger), runtime.GetDefault(logger))
		nodes, err := provider.ListInternalNodes(name)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}

		// --nodes is a comma-separated list; keep any values already typed.
		prefix := toComplete[:strings.LastIndex(toComplete, ",")+1]
		names := make([]string, 0, len(nodes))
		for _, node := range nodes {
			names = append(names, prefix+node.String())
		}
		return names, cobra.ShellCompDirectiveNoFileComp
	}
}
