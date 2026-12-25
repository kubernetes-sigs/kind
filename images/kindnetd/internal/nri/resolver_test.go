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

package nri

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/cache"
	nriapi "sigs.k8s.io/kind/images/kindnetd/third_party/forked/containerd/nri/pkg/api"
	"sigs.k8s.io/kind/images/kindnetd/third_party/forked/containerd/nri/pkg/net/multiplex"
	"sigs.k8s.io/kind/images/kindnetd/third_party/forked/containerd/ttrpc"
	"sigs.k8s.io/kube-network-policies/pkg/podinfo"
)

// fakeRuntime speaks the NRI protocol using the forked multiplex + ttrpc packages.
type fakeRuntime struct {
	m            multiplex.Mux
	runtimeSrv   *ttrpc.Server
	runtimeLn    net.Listener
	pluginClient *ttrpc.Client
	plugin       nriapi.PluginService
	registerFn   func(context.Context, *nriapi.RegisterPluginRequest) (*nriapi.Empty, error)
	serveDone    chan struct{}
}

func newFakeRuntime(t *testing.T, conn net.Conn, registerFn func(context.Context, *nriapi.RegisterPluginRequest, nriapi.PluginService) (*nriapi.Empty, error)) *fakeRuntime {
	t.Helper()
	m := multiplex.Multiplex(conn, multiplex.WithBlockedRead())
	pluginConn, err := m.Open(multiplex.PluginServiceConn)
	if err != nil {
		t.Fatalf("open plugin stream: %v", err)
	}
	runtimeLn, err := m.Listen(multiplex.RuntimeServiceConn)
	if err != nil {
		t.Fatalf("listen runtime stream: %v", err)
	}
	runtimeSrv, err := ttrpc.NewServer()
	if err != nil {
		t.Fatalf("new runtime ttrpc server: %v", err)
	}
	pluginClient := ttrpc.NewClient(pluginConn)
	pluginSvc := nriapi.NewPluginClient(pluginClient)

	rt := &fakeRuntime{
		m:            m,
		runtimeSrv:   runtimeSrv,
		runtimeLn:    runtimeLn,
		pluginClient: pluginClient,
		plugin:       pluginSvc,
		serveDone:    make(chan struct{}),
	}
	rt.registerFn = func(ctx context.Context, req *nriapi.RegisterPluginRequest) (*nriapi.Empty, error) {
		return registerFn(ctx, req, pluginSvc)
	}
	nriapi.RegisterRuntimeService(runtimeSrv, rt)
	m.Unblock()

	go func() {
		_ = runtimeSrv.Serve(context.Background(), runtimeLn)
		close(rt.serveDone)
	}()
	return rt
}

func (rt *fakeRuntime) RegisterPlugin(ctx context.Context, req *nriapi.RegisterPluginRequest) (*nriapi.Empty, error) {
	return rt.registerFn(ctx, req)
}

func (rt *fakeRuntime) UpdateContainers(_ context.Context, _ *nriapi.UpdateContainersRequest) (*nriapi.UpdateContainersResponse, error) {
	return &nriapi.UpdateContainersResponse{}, nil
}

func (rt *fakeRuntime) close() {
	_ = rt.pluginClient.Close()
	_ = rt.runtimeSrv.Close()
	_ = rt.runtimeLn.Close()
	_ = rt.m.Close()
	<-rt.serveDone
}

func makePodSandbox(id, name, uid, ns string, podLabels map[string]string, netnsPath string, ips ...string) *nriapi.PodSandbox {
	pod := &nriapi.PodSandbox{
		Id:        id,
		Name:      name,
		Uid:       uid,
		Namespace: ns,
		Labels:    podLabels,
		Ips:       ips,
	}
	if netnsPath != "" {
		pod.Linux = &nriapi.LinuxPodSandbox{
			Namespaces: []*nriapi.LinuxNamespace{
				{Type: "ipc", Path: "/proc/123/ns/ipc"},
				{Type: "network", Path: netnsPath},
			},
		}
	}
	return pod
}

func TestResolverLifecycleOverUnixSocket(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "prod",
			Labels: map[string]string{"env": "production"},
		},
	})
	factory := informers.NewSharedInformerFactory(client, 0)
	nsInformer := factory.Core().V1().Namespaces()
	_ = nsInformer.Informer()
	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), nsInformer.Informer().HasSynced) {
		t.Fatal("namespace informer did not sync")
	}

	sockPath := filepath.Join(t.TempDir(), "nri.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix socket: %v", err)
	}
	defer func() { _ = ln.Close() }()

	r := NewResolver("kind-worker", nsInformer)
	r.socketPath = sockPath
	r.retryInterval = 10 * time.Millisecond
	r.statFn = func(path string) (os.FileInfo, error) {
		if path == "/var/run/netns/live-sync" {
			return nil, nil
		}
		return nil, os.ErrNotExist
	}

	var changeCount atomic.Int32
	changeCh := make(chan int32, 16)
	r.SetOnChange(func(_ context.Context) {
		changeCh <- changeCount.Add(1)
	})

	runDone := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(runDone)
	}()

	conn, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept failed: %v", err)
	}

	registered := make(chan error, 1)
	rt := newFakeRuntime(t, conn, func(regCtx context.Context, req *nriapi.RegisterPluginRequest, plugin nriapi.PluginService) (*nriapi.Empty, error) {
		// Runtime invokes Configure and multi-chunk Synchronize BEFORE replying to RegisterPlugin.
		if req.GetPluginName() != defaultPluginName || req.GetPluginIdx() != defaultPluginIdx {
			registered <- errors.New("unexpected plugin identity")
			return nil, errors.New("unexpected plugin identity")
		}
		cfgResp, err := plugin.Configure(regCtx, &nriapi.ConfigureRequest{
			RuntimeName:    "containerd",
			RuntimeVersion: "2.4.3",
			RequestTimeout: 1500,
		})
		if err != nil {
			registered <- err
			return nil, err
		}
		if cfgResp.GetEvents() != subscribedEventMask() {
			err := errors.New("unexpected subscribed events mask")
			registered <- err
			return nil, err
		}

		// Synchronize chunk 1 (more=true).
		resp1, err := plugin.Synchronize(regCtx, &nriapi.SynchronizeRequest{
			Pods: []*nriapi.PodSandbox{
				makePodSandbox("sb-sync-live", "api-0", "uid-api-0", "prod", map[string]string{"app": "api"}, "/var/run/netns/live-sync", "10.244.0.10", "fd00:10:244::10"),
				makePodSandbox("sb-hostnet", "kindnet", "uid-hostnet", "kube-system", nil, "", "172.18.0.2"),
			},
			More: true,
		})
		if err != nil || !resp1.GetMore() {
			registered <- errors.New("chunk 1 synchronize failed")
			return nil, errors.New("chunk 1 synchronize failed")
		}
		if changeCount.Load() != 0 {
			registered <- errors.New("onChange fired before final Synchronize chunk")
			return nil, errors.New("onChange fired before final Synchronize chunk")
		}

		// Synchronize chunk 2 (more=false).
		resp2, err := plugin.Synchronize(regCtx, &nriapi.SynchronizeRequest{
			Pods: []*nriapi.PodSandbox{
				makePodSandbox("sb-stopped", "old-0", "uid-old-0", "prod", nil, "/var/run/netns/stale-deleted", "10.244.0.11"),
				makePodSandbox("sb-no-ip", "pending-0", "uid-pending-0", "prod", nil, "/var/run/netns/live-sync"),
			},
			More: false,
		})
		if err != nil || resp2.GetMore() {
			registered <- errors.New("chunk 2 synchronize failed")
			return nil, errors.New("chunk 2 synchronize failed")
		}

		registered <- nil
		return &nriapi.Empty{}, nil
	})
	defer rt.close()

	select {
	case err := <-registered:
		if err != nil {
			t.Fatalf("registration handshake failed: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for plugin registration")
	}

	if got := changeCount.Load(); got != 1 {
		t.Fatalf("expected 1 onChange after Synchronize, got %d", got)
	}
	if uid, ok := r.LookupPod("10.244.0.10"); !ok || uid != "uid-api-0" {
		t.Fatalf("LookupPod(10.244.0.10) = (%q, %v), want (uid-api-0, true)", uid, ok)
	}
	if uid, ok := r.LookupPod("fd00:10:244::10"); !ok || uid != "uid-api-0" {
		t.Fatalf("LookupPod(fd00:10:244::10) = (%q, %v), want (uid-api-0, true)", uid, ok)
	}
	if _, ok := r.LookupPod("10.244.0.11"); ok {
		t.Fatal("stopped sandbox with missing netns should have been filtered out")
	}
	if _, ok := r.LookupPod("172.18.0.2"); ok {
		t.Fatal("hostNetwork sandbox should have been filtered out")
	}
	info, ok := r.GetPodInfoByIP("10.244.0.10")
	if !ok || info.Namespace == nil || info.Namespace.Labels["env"] != "production" || info.Node.Name != "kind-worker" {
		t.Fatalf("unexpected PodInfo from Synchronize: %+v", info)
	}
	if pods := r.ListPods(); len(pods) != 1 {
		t.Fatalf("expected 1 deduplicated dual-stack pod in ListPods, got %d", len(pods))
	}

	// RunPodSandbox via StateChange must invoke onChange synchronously BEFORE returning.
	podA := makePodSandbox("sb-a", "pod-a", "uid-a", "prod", map[string]string{"app": "a"}, "/var/run/netns/cni-a", "10.244.0.20")
	before := changeCount.Load()
	if _, err := rt.plugin.StateChange(ctx, &nriapi.StateChangeEvent{
		Event: nriapi.Event_RUN_POD_SANDBOX,
		Pod:   podA,
	}); err != nil {
		t.Fatalf("StateChange RunPodSandbox failed: %v", err)
	}
	if got := changeCount.Load(); got != before+1 {
		t.Fatalf("onChange was not synchronous with RunPodSandbox: got %d, want %d", got, before+1)
	}
	if uid, ok := r.LookupPod("10.244.0.20"); !ok || uid != "uid-a" {
		t.Fatalf("LookupPod(10.244.0.20) = (%q, %v), want (uid-a, true)", uid, ok)
	}

	// Direct RunPodSandbox RPC takes over IP 10.244.0.20 before old sandbox sb-a stops.
	podB := makePodSandbox("sb-b", "pod-b", "uid-b", "prod", nil, "/var/run/netns/cni-b", "10.244.0.20")
	if _, err := rt.plugin.RunPodSandbox(ctx, &nriapi.RunPodSandboxRequest{Pod: podB}); err != nil {
		t.Fatalf("RunPodSandbox failed: %v", err)
	}
	if uid, ok := r.LookupPod("10.244.0.20"); !ok || uid != "uid-b" {
		t.Fatalf("IP takeover failed: got (%q, %v), want (uid-b, true)", uid, ok)
	}

	// Late StopPodSandbox for sb-a must NOT release sb-b's IP or fire onChange.
	before = changeCount.Load()
	if _, err := rt.plugin.StateChange(ctx, &nriapi.StateChangeEvent{
		Event: nriapi.Event_STOP_POD_SANDBOX,
		Pod:   &nriapi.PodSandbox{Id: "sb-a"},
	}); err != nil {
		t.Fatalf("StopPodSandbox failed: %v", err)
	}
	if uid, ok := r.LookupPod("10.244.0.20"); !ok || uid != "uid-b" {
		t.Fatalf("stale StopPodSandbox wiped new owner: got (%q, %v), want (uid-b, true)", uid, ok)
	}
	if got := changeCount.Load(); got != before {
		t.Fatalf("stale StopPodSandbox fired unexpected onChange: got %d, want %d", got, before)
	}

	// Direct RemovePodSandbox for sb-b (without IPs in payload) releases 10.244.0.20.
	before = changeCount.Load()
	if _, err := rt.plugin.RemovePodSandbox(ctx, &nriapi.RemovePodSandboxRequest{
		Pod: &nriapi.PodSandbox{Id: "sb-b"},
	}); err != nil {
		t.Fatalf("RemovePodSandbox failed: %v", err)
	}
	if _, ok := r.LookupPod("10.244.0.20"); ok {
		t.Fatal("RemovePodSandbox did not release 10.244.0.20")
	}
	if got := changeCount.Load(); got != before+1 {
		t.Fatalf("RemovePodSandbox did not trigger onChange: got %d, want %d", got, before+1)
	}

	// Shutdown + runtime close clears remaining synced pod and fires onChange.
	before = changeCount.Load()
	if _, err := rt.plugin.Shutdown(ctx, &nriapi.Empty{}); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	rt.close()

	deadline := time.After(2 * time.Second)
	for changeCount.Load() < before+1 {
		select {
		case <-changeCh:
		case <-deadline:
			t.Fatalf("timed out waiting for onChange after Shutdown (got %d, want %d)", changeCount.Load(), before+1)
		}
	}
	cancel()
	<-runDone

	if pods := r.ListPods(); len(pods) != 0 {
		t.Fatalf("expected empty cache after Shutdown, got %d pods", len(pods))
	}
	if _, ok := r.LookupPod("10.244.0.10"); ok {
		t.Fatal("expected synced pod IP to be cleared on close")
	}
}

func TestResolverReconnectsAfterDisconnect(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sockPath := filepath.Join(t.TempDir(), "nri.sock")
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix socket: %v", err)
	}
	defer func() { _ = ln.Close() }()

	r := NewResolver("kind-worker", nil)
	r.socketPath = sockPath
	r.retryInterval = 10 * time.Millisecond
	r.statFn = func(string) (os.FileInfo, error) { return nil, nil }

	clearedCh := make(chan struct{}, 4)
	r.SetOnChange(func(_ context.Context) {
		if len(r.ListPods()) == 0 {
			select {
			case clearedCh <- struct{}{}:
			default:
			}
		}
	})

	runDone := make(chan struct{})
	go func() {
		r.Run(ctx)
		close(runDone)
	}()

	// Connection 1: register pod, then drop connection abruptly.
	conn1, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept 1 failed: %v", err)
	}
	reg1 := make(chan struct{}, 1)
	rt1 := newFakeRuntime(t, conn1, func(_ context.Context, _ *nriapi.RegisterPluginRequest, _ nriapi.PluginService) (*nriapi.Empty, error) {
		reg1 <- struct{}{}
		return &nriapi.Empty{}, nil
	})
	<-reg1
	pod1 := makePodSandbox("sb-1", "p1", "uid-1", "default", nil, "/var/run/netns/p1", "10.244.0.30")
	if _, err := rt1.plugin.RunPodSandbox(ctx, &nriapi.RunPodSandboxRequest{Pod: pod1}); err != nil {
		t.Fatalf("RunPodSandbox 1 failed: %v", err)
	}
	if _, ok := r.LookupPod("10.244.0.30"); !ok {
		t.Fatal("expected 10.244.0.30 to be tracked before disconnect")
	}
	rt1.close()

	select {
	case <-clearedCh:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cache clear on disconnect")
	}
	if _, ok := r.LookupPod("10.244.0.30"); ok {
		t.Fatal("expected cache to be cleared after disconnect")
	}

	// Connection 2: resolver automatically reconnects and receives Synchronize.
	conn2, err := ln.Accept()
	if err != nil {
		t.Fatalf("accept 2 failed: %v", err)
	}
	reg2 := make(chan error, 1)
	rt2 := newFakeRuntime(t, conn2, func(regCtx context.Context, _ *nriapi.RegisterPluginRequest, plugin nriapi.PluginService) (*nriapi.Empty, error) {
		pod2 := makePodSandbox("sb-2", "p2", "uid-2", "default", nil, "/var/run/netns/p2", "10.244.0.31")
		_, err := plugin.Synchronize(regCtx, &nriapi.SynchronizeRequest{
			Pods: []*nriapi.PodSandbox{pod2},
		})
		reg2 <- err
		return &nriapi.Empty{}, err
	})
	defer rt2.close()
	if err := <-reg2; err != nil {
		t.Fatalf("Synchronize 2 failed: %v", err)
	}
	if uid, ok := r.LookupPod("10.244.0.31"); !ok || uid != "uid-2" {
		t.Fatalf("expected reconnected pod uid-2, got (%q, %v)", uid, ok)
	}

	cancel()
	<-runDone
}

func TestResolverRegisterErrors(t *testing.T) {
	t.Run("rejected registration", func(t *testing.T) {
		c1, c2 := net.Pipe()
		r := NewResolver("node-1", nil)
		r.registrationTimeout = time.Second

		rt := newFakeRuntime(t, c1, func(_ context.Context, _ *nriapi.RegisterPluginRequest, _ nriapi.PluginService) (*nriapi.Empty, error) {
			return nil, errors.New("duplicate plugin")
		})
		defer rt.close()

		if err := r.serveConn(context.Background(), c2); err == nil {
			t.Fatal("expected error for rejected RegisterPlugin, got nil")
		}
	})

	t.Run("registration timeout", func(t *testing.T) {
		c1, c2 := net.Pipe()
		r := NewResolver("node-1", nil)
		r.registrationTimeout = 50 * time.Millisecond

		rt := newFakeRuntime(t, c1, func(ctx context.Context, _ *nriapi.RegisterPluginRequest, _ nriapi.PluginService) (*nriapi.Empty, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		})
		defer rt.close()

		if err := r.serveConn(context.Background(), c2); err == nil {
			t.Fatal("expected timeout error for RegisterPlugin, got nil")
		}
	})
}

func TestResolverIntegrationWithLocalPodInformer(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	client := fake.NewSimpleClientset(&corev1.Namespace{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "app-ns",
			Labels: map[string]string{"team": "net"},
		},
	})
	factory := informers.NewSharedInformerFactory(client, 0)
	podInformer := factory.Core().V1().Pods()
	nsInformer := factory.Core().V1().Namespaces()
	nodeInformer := factory.Core().V1().Nodes()

	r := NewResolver("kind-worker", nsInformer)
	informerResolver, err := podinfo.NewInformerResolver(podInformer.Informer())
	if err != nil {
		t.Fatalf("NewInformerResolver: %v", err)
	}
	localPodInformer, err := podinfo.NewLocalPodInformer(podInformer, r)
	if err != nil {
		t.Fatalf("NewLocalPodInformer: %v", err)
	}
	provider, err := podinfo.NewInformerProvider(
		podInformer,
		nsInformer,
		nodeInformer,
		r,
		[]podinfo.IPResolver{informerResolver},
	)
	if err != nil {
		t.Fatalf("NewInformerProvider: %v", err)
	}

	_ = podInformer.Informer()
	_ = nsInformer.Informer()
	factory.Start(ctx.Done())
	if !cache.WaitForCacheSync(ctx.Done(), podInformer.Informer().HasSynced, nsInformer.Informer().HasSynced) {
		t.Fatal("informers failed to sync")
	}

	// Simulate a newly started sandbox before the apiserver informer receives the pod.
	r.handleRunPodSandbox(ctx, makePodSandbox(
		"sb-fast",
		"fast-pod",
		"uid-fast",
		"app-ns",
		map[string]string{"role": "server"},
		"/var/run/netns/cni-fast",
		"10.244.0.55",
	))

	pi, ok := provider.GetPodInfoByIP("10.244.0.55")
	if !ok {
		t.Fatal("InformerProvider did not resolve newly started NRI pod IP")
	}
	if pi.UID != "uid-fast" || pi.Name != "fast-pod" || pi.Namespace.Labels["team"] != "net" {
		t.Fatalf("unexpected PodInfo: %+v", pi)
	}

	pods, err := localPodInformer.Lister().Pods("app-ns").List(labels.SelectorFromSet(labels.Set{"role": "server"}))
	if err != nil {
		t.Fatalf("LocalPodInformer List failed: %v", err)
	}
	if len(pods) != 1 || pods[0].Name != "fast-pod" || !slices.Equal([]string{pods[0].Status.PodIP}, []string{"10.244.0.55"}) {
		t.Fatalf("unexpected pods from LocalPodInformer: %+v", pods)
	}

	// Verify Run stops gracefully when retries are exhausted on a missing socket.
	rMissing := NewResolver("kind-worker", nil)
	rMissing.socketPath = filepath.Join(t.TempDir(), "does-not-exist.sock")
	rMissing.maxRetries = 2
	rMissing.retryInterval = 5 * time.Millisecond
	rMissing.Run(ctx)

	if err := ctx.Err(); errors.Is(err, context.Canceled) {
		t.Fatal("context should still be active")
	}
}
