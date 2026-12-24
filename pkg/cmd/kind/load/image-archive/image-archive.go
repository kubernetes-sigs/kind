/*
Copyright 2019 The Kubernetes Authors.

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

// Package load implements the `load` command
package load

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"sigs.k8s.io/kind/pkg/errors"

	"sigs.k8s.io/kind/pkg/cluster"
	"sigs.k8s.io/kind/pkg/cluster/nodes"
	"sigs.k8s.io/kind/pkg/cluster/nodeutils"
	"sigs.k8s.io/kind/pkg/cmd"
	"sigs.k8s.io/kind/pkg/cmd/kind/internal/completion"
	"sigs.k8s.io/kind/pkg/log"

	"sigs.k8s.io/kind/pkg/internal/cli"
	"sigs.k8s.io/kind/pkg/internal/runtime"
)

type flagpole struct {
	Name  string
	Nodes []string
}

// NewCommand returns a new cobra.Command for loading an image into a cluster
func NewCommand(logger log.Logger, streams cmd.IOStreams) *cobra.Command {
	flags := &flagpole{}
	cmd := &cobra.Command{
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) < 1 {
				return fmt.Errorf("name of image archive is required")
			}
			return nil
		},
		PreRun: func(cmd *cobra.Command, args []string) {
			if len(args) > 1 {
				logger.Warn("It is suggested that you save multiple images into a common archive and load that instead of loading multiple archives for better performance")
			}
		},
		Use:   "image-archive <IMAGE.tar>",
		Short: "Loads docker image from archive into nodes",
		Long:  "Loads docker image from archive into all or specified nodes by name",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runE(logger, flags, args)
		},
	}
	cmd.Flags().StringVarP(
		&flags.Name,
		"name",
		"n",
		cli.DefaultName(),
		cli.NameFlagHelp,
	)
	cmd.Flags().StringSliceVar(
		&flags.Nodes,
		"nodes",
		nil,
		"comma separated list of nodes to load images into",
	)
	cobra.CheckErr(cmd.RegisterFlagCompletionFunc("name", completion.ClusterNames(logger)))
	cobra.CheckErr(cmd.RegisterFlagCompletionFunc("nodes", completion.NodeNames(logger)))
	return cmd
}

func runE(logger log.Logger, flags *flagpole, args []string) error {
	provider := cluster.NewProvider(
		cluster.ProviderWithLogger(logger),
		runtime.GetDefault(logger),
	)

	for _, imageTarPath := range args {
		if _, err := os.Stat(imageTarPath); err != nil {
			return err
		}
	}

	for _, imageTarPath := range args {
		if err := loadArchiveToNodes(logger, provider, flags.Name, flags.Nodes, imageTarPath); err != nil {
			return err
		}
	}
	return nil
}

func loadArchiveToNodes(logger log.Logger, provider *cluster.Provider, clusterName string, nodeNames []string, imageArchivePath string) error {
	// Check if the cluster nodes exist
	nodeList, err := provider.ListInternalNodes(clusterName)
	if err != nil {
		return err
	}
	if len(nodeList) == 0 {
		return fmt.Errorf("no nodes found for cluster %q", clusterName)
	}

	// map cluster nodes by their name
	nodesByName := map[string]nodes.Node{}
	for _, node := range nodeList {
		// TODO(bentheelder): this depends on the fact that ListByCluster()
		// will have name for nameOrId.
		nodesByName[node.String()] = node
	}

	// pick only the user selected nodes and ensure they exist
	// the default is all nodes unless flags.Nodes is set
	selectedNodes := nodeList
	if len(nodeNames) > 0 {
		selectedNodes = []nodes.Node{}
		for _, name := range nodeNames {
			node, ok := nodesByName[name]
			if !ok {
				return fmt.Errorf("unknown node: %s", name)
			}
			selectedNodes = append(selectedNodes, node)
		}
	}

	info, err := os.Stat(imageArchivePath)
	if err != nil {
		return errors.Wrap(err, "failed to open image")
	}
	// A pipe such as <(...) or /dev/stdin can be read only once, so read it
	// once and stream it to all nodes instead of opening it for each node.
	if !info.Mode().IsRegular() && len(selectedNodes) > 1 {
		f, err := os.Open(imageArchivePath)
		if err != nil {
			return errors.Wrap(err, "failed to open image")
		}
		defer f.Close()
		logger.V(2).Infof("Loading Docker Image from archive %s to %d nodes", imageArchivePath, len(selectedNodes))
		return fanOut(f, len(selectedNodes), func(i int, r io.Reader) error {
			return nodeutils.LoadImageArchive(selectedNodes[i], r)
		})
	}

	// Load the image on the selected nodes
	fns := []func() error{}
	for _, selectedNode := range selectedNodes {
		selectedNode := selectedNode // capture loop variable
		fns = append(fns, func() error {
			return loadImage(logger, imageArchivePath, selectedNode)
		})
	}
	return errors.UntilErrorConcurrent(fns)
}

// loads an image tarball onto a node
func loadImage(logger log.Logger, imageTarName string, node nodes.Node) error {
	f, err := os.Open(imageTarName)
	if err != nil {
		return errors.Wrap(err, "failed to open image")
	}
	defer f.Close()
	logger.V(2).Infof("Loading Docker Image from archive %s to node %s", imageTarName, node.String())
	return nodeutils.LoadImageArchive(node, f)
}

// fanOut streams src to n concurrent load calls, each with its own reader.
// It fails as soon as the copy or any load fails, and stops the others then.
func fanOut(src io.Reader, n int, load func(i int, r io.Reader) error) error {
	readers := make([]*io.PipeReader, n)
	pipeWriters := make([]*io.PipeWriter, n)
	writers := make([]io.Writer, n)
	for i := range readers {
		readers[i], pipeWriters[i] = io.Pipe()
		writers[i] = pipeWriters[i]
	}
	fns := []func() error{func() error {
		_, err := io.Copy(io.MultiWriter(writers...), src)
		for _, w := range pipeWriters {
			// a nil error gives the readers io.EOF
			_ = w.CloseWithError(err)
		}
		return err
	}}
	for i := range readers {
		i := i // capture loop variable
		fns = append(fns, func() error {
			if err := load(i, readers[i]); err != nil {
				_ = readers[i].CloseWithError(err)
				return err
			}
			// a load may stop reading before the end of the archive,
			// drain the rest so that the other loads still get it
			_, err := io.Copy(io.Discard, readers[i])
			return err
		})
	}
	return errors.UntilErrorConcurrent(fns)
}
