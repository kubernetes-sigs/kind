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

// Package nri implements a minimal, zero-extra-dependency NRI plugin that
// tracks local pod sandbox IP ownership for kindnetd's network policy engine.
package nri

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	coreinformers "k8s.io/client-go/informers/core/v1"
	corelisters "k8s.io/client-go/listers/core/v1"
	"k8s.io/klog/v2"
	nriapi "sigs.k8s.io/kind/images/kindnetd/third_party/forked/containerd/nri/pkg/api"
	"sigs.k8s.io/kind/images/kindnetd/third_party/forked/containerd/nri/pkg/net/multiplex"
	"sigs.k8s.io/kind/images/kindnetd/third_party/forked/containerd/ttrpc"
	"sigs.k8s.io/kube-network-policies/pkg/api"
	"sigs.k8s.io/kube-network-policies/pkg/podinfo"
)

const (
	defaultSocketPath          = "/var/run/nri/nri.sock"
	defaultPluginName          = "kindnet-podip-resolver"
	defaultPluginIdx           = "10"
	defaultRegistrationTimeout = 5 * time.Second
	defaultRetryInterval       = 5 * time.Second
	defaultMaxRetries          = 10
	defaultStabilityThreshold  = 5 * time.Minute
)

var _ podinfo.LocalResolver = &Resolver{}

// Resolver connects to containerd's NRI socket and tracks which local pod
// sandbox currently owns each pod IP. A sandbox owns its IPs from
// RunPodSandbox until StopPodSandbox or RemovePodSandbox.
type Resolver struct {
	nodeName   string
	socketPath string
	pluginName string
	pluginIdx  string
	nsLister   corelisters.NamespaceLister

	// Timing and retry settings, initialized to defaults and overridable in tests.
	registrationTimeout time.Duration
	retryInterval       time.Duration
	maxRetries          int
	stabilityThreshold  time.Duration

	// statFn checks whether a pod's network namespace path still exists during
	// Synchronize; injectable for unit tests.
	statFn func(string) (os.FileInfo, error)

	mu          sync.Mutex
	podInfoByIP map[string]*api.PodInfo
	sandboxes   map[string]*api.PodInfo
	pendingSync []*nriapi.PodSandbox
	onChange    func(context.Context)
}

// NewResolver creates an NRI Resolver for nodeName. Call Run(ctx) to start
// connecting to the NRI socket.
func NewResolver(nodeName string, namespaceInformer coreinformers.NamespaceInformer) *Resolver {
	r := &Resolver{
		nodeName:            nodeName,
		socketPath:          defaultSocketPath,
		pluginName:          defaultPluginName,
		pluginIdx:           defaultPluginIdx,
		registrationTimeout: defaultRegistrationTimeout,
		retryInterval:       defaultRetryInterval,
		maxRetries:          defaultMaxRetries,
		stabilityThreshold:  defaultStabilityThreshold,
		statFn:              os.Stat,
		podInfoByIP:         make(map[string]*api.PodInfo),
		sandboxes:           make(map[string]*api.PodInfo),
	}
	if namespaceInformer != nil {
		r.nsLister = namespaceInformer.Lister()
	}
	return r
}

// SetOnChange registers a callback invoked synchronously outside r.mu whenever
// active local pod IP ownership changes.
func (r *Resolver) SetOnChange(fn func(context.Context)) {
	r.mu.Lock()
	r.onChange = fn
	r.mu.Unlock()
}

// LookupPod implements podinfo.IPResolver.
func (r *Resolver) LookupPod(ip string) (string, bool) {
	podInfo, found := r.GetPodInfoByIP(ip)
	if !found {
		return "", false
	}
	return podInfo.UID, true
}

// GetPodInfoByIP implements api.PodInfoProvider.
func (r *Resolver) GetPodInfoByIP(ip string) (*api.PodInfo, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	podInfo, found := r.podInfoByIP[ip]
	return podInfo, found
}

// ListPods implements podinfo.LocalPodLister, returning active local pod
// sandboxes currently owning at least one IP.
func (r *Resolver) ListPods() []*api.PodInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := make(map[*api.PodInfo]struct{}, len(r.sandboxes))
	res := make([]*api.PodInfo, 0, len(r.sandboxes))
	for _, podInfo := range r.podInfoByIP {
		if _, ok := seen[podInfo]; ok {
			continue
		}
		seen[podInfo] = struct{}{}
		res = append(res, podInfo)
	}
	return res
}

// Run connects to the NRI Unix socket and processes pod lifecycle events until
// ctx is canceled or retries are exhausted. When disconnected, cached local
// state is cleared so InformerProvider falls back to the apiserver informer.
func (r *Resolver) Run(ctx context.Context) {
	retriesLeft := r.maxRetries
	var lastErr error

	for retriesLeft > 0 {
		if ctx.Err() != nil {
			return
		}
		startTime := time.Now()
		lastErr = r.dialAndServe(ctx)
		if ctx.Err() != nil {
			return
		}
		if time.Since(startTime) > r.stabilityThreshold {
			klog.Infof("NRI resolver ran for more than %v, resetting retry counter", r.stabilityThreshold)
			retriesLeft = r.maxRetries
		}
		retriesLeft--
		if lastErr != nil {
			klog.Infof("NRI resolver exited (%v), %d retries remaining", lastErr, retriesLeft)
		}
		if retriesLeft == 0 {
			break
		}
		timer := time.NewTimer(r.retryInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
	klog.Infof("NRI resolver stopped, falling back to apiserver informer: %v", lastErr)
}

func (r *Resolver) dialAndServe(ctx context.Context) error {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", r.socketPath)
	if err != nil {
		return fmt.Errorf("dialing %s: %w", r.socketPath, err)
	}
	return r.serveConn(ctx, conn)
}

func (r *Resolver) serveConn(ctx context.Context, conn net.Conn) error {
	m := multiplex.Multiplex(conn, multiplex.WithBlockedRead())
	pluginListener, err := m.Listen(multiplex.PluginServiceConn)
	if err != nil {
		_ = m.Close()
		return fmt.Errorf("listening on plugin mux stream: %w", err)
	}
	runtimeConn, err := m.Open(multiplex.RuntimeServiceConn)
	if err != nil {
		_ = pluginListener.Close()
		_ = m.Close()
		return fmt.Errorf("opening runtime mux stream: %w", err)
	}

	srv, err := ttrpc.NewServer()
	if err != nil {
		_ = pluginListener.Close()
		_ = m.Close()
		return fmt.Errorf("creating plugin ttrpc server: %w", err)
	}
	nriapi.RegisterPluginService(srv, &pluginService{r: r})

	connCtx, cancelConn := context.WithCancel(ctx)
	defer cancelConn()

	var closeOnce sync.Once
	closeAll := func() {
		closeOnce.Do(func() {
			cancelConn()
			_ = srv.Close()
			_ = pluginListener.Close()
			_ = m.Close()
		})
	}

	runtimeClient := ttrpc.NewClient(runtimeConn, ttrpc.WithOnClose(closeAll))
	runtimeSvc := nriapi.NewRuntimeClient(runtimeClient)
	m.Unblock()

	go func() {
		<-connCtx.Done()
		_ = runtimeClient.Close()
		closeAll()
	}()

	defer func() {
		_ = runtimeClient.Close()
		closeAll()
		r.onClose(ctx)
	}()

	// Serve Plugin RPCs concurrently because the runtime invokes Configure and
	// Synchronize before returning from RegisterPlugin.
	serverDone := make(chan error, 1)
	go func() {
		err := srv.Serve(connCtx, pluginListener)
		if errors.Is(err, ttrpc.ErrServerClosed) || connCtx.Err() != nil {
			err = nil
		}
		serverDone <- err
	}()

	regCtx, cancelReg := context.WithTimeout(connCtx, r.registrationTimeout)
	_, err = runtimeSvc.RegisterPlugin(regCtx, &nriapi.RegisterPluginRequest{
		PluginName: r.pluginName,
		PluginIdx:  r.pluginIdx,
	})
	cancelReg()
	if err != nil {
		closeAll()
		if serveErr := <-serverDone; serveErr != nil {
			return errors.Join(fmt.Errorf("registering NRI plugin: %w", err), serveErr)
		}
		return fmt.Errorf("registering NRI plugin: %w", err)
	}

	return <-serverDone
}

func subscribedEventMask() int32 {
	var mask nriapi.EventMask
	mask.Set(
		nriapi.Event_RUN_POD_SANDBOX,
		nriapi.Event_STOP_POD_SANDBOX,
		nriapi.Event_REMOVE_POD_SANDBOX,
	)
	return int32(mask)
}

func (r *Resolver) handleSynchronize(ctx context.Context, req *nriapi.SynchronizeRequest) {
	r.mu.Lock()
	r.pendingSync = append(r.pendingSync, req.GetPods()...)
	if req.GetMore() {
		r.mu.Unlock()
		return
	}
	pods := r.pendingSync
	r.pendingSync = nil
	r.mu.Unlock()

	klog.Infof("Synchronized NRI resolver state (%d pods)", len(pods))

	podInfoByIP := make(map[string]*api.PodInfo)
	sandboxes := make(map[string]*api.PodInfo, len(pods))
	for _, pod := range pods {
		if pod == nil || pod.GetId() == "" {
			continue
		}
		ips := nonEmptyIPs(pod.GetIps())
		if len(ips) == 0 {
			continue
		}
		nsPath := getNetworkNamespace(pod)
		if nsPath == "" {
			klog.V(4).Infof("Ignoring hostNetwork or stopped pod %s/%s sandbox=%s", pod.GetNamespace(), pod.GetName(), pod.GetId())
			continue
		}
		if _, err := r.statFn(nsPath); err != nil {
			klog.Infof("Ignoring pod %s/%s sandbox=%s ips=%v, network namespace %q not found, is /var/run/netns mounted?", pod.GetNamespace(), pod.GetName(), pod.GetId(), ips, nsPath)
			continue
		}
		info := r.buildPodInfo(pod, ips)
		sandboxes[pod.GetId()] = info
		for _, ip := range ips {
			podInfoByIP[ip] = info
		}
	}

	r.mu.Lock()
	changed := len(r.podInfoByIP) > 0 || len(podInfoByIP) > 0
	r.podInfoByIP = podInfoByIP
	r.sandboxes = sandboxes
	cb := r.onChange
	r.mu.Unlock()

	if changed && cb != nil {
		cb(ctx)
	}
}

func (r *Resolver) handleRunPodSandbox(ctx context.Context, pod *nriapi.PodSandbox) {
	if pod == nil || pod.GetId() == "" {
		return
	}
	nsPath := getNetworkNamespace(pod)
	if nsPath == "" {
		klog.V(4).Infof("Ignoring hostNetwork or stopped pod %s/%s sandbox=%s", pod.GetNamespace(), pod.GetName(), pod.GetId())
		return
	}
	ips := nonEmptyIPs(pod.GetIps())
	if len(ips) == 0 {
		klog.V(4).Infof("Ignoring pod %s/%s sandbox=%s with no IPs", pod.GetNamespace(), pod.GetName(), pod.GetId())
		return
	}
	klog.V(4).Infof("Starting pod %s/%s sandbox=%s netns=%s ips=%v", pod.GetNamespace(), pod.GetName(), pod.GetId(), nsPath, ips)
	info := r.buildPodInfo(pod, ips)

	r.mu.Lock()
	r.releaseLocked(pod.GetId())
	r.sandboxes[pod.GetId()] = info
	for _, ip := range ips {
		r.podInfoByIP[ip] = info
	}
	cb := r.onChange
	r.mu.Unlock()

	if cb != nil {
		cb(ctx)
	}
}

func (r *Resolver) handleStopOrRemovePodSandbox(ctx context.Context, pod *nriapi.PodSandbox) {
	if pod == nil || pod.GetId() == "" {
		return
	}
	klog.V(4).Infof("Releasing pod %s/%s sandbox=%s", pod.GetNamespace(), pod.GetName(), pod.GetId())

	r.mu.Lock()
	released := r.releaseLocked(pod.GetId())
	cb := r.onChange
	r.mu.Unlock()

	if released && cb != nil {
		cb(ctx)
	}
}

func (r *Resolver) releaseLocked(id string) bool {
	info, ok := r.sandboxes[id]
	if !ok {
		return false
	}
	delete(r.sandboxes, id)
	released := false
	for _, ip := range info.IPs {
		if r.podInfoByIP[ip] == info {
			delete(r.podInfoByIP, ip)
			released = true
		}
	}
	return released
}

func (r *Resolver) onClose(ctx context.Context) {
	r.mu.Lock()
	hadIPs := len(r.podInfoByIP) > 0
	r.podInfoByIP = make(map[string]*api.PodInfo)
	r.sandboxes = make(map[string]*api.PodInfo)
	r.pendingSync = nil
	cb := r.onChange
	r.mu.Unlock()

	if hadIPs {
		klog.Infof("Connection to NRI runtime lost, cleared local pod state")
		if cb != nil && ctx.Err() == nil {
			cb(ctx)
		}
	}
}

func (r *Resolver) buildPodInfo(pod *nriapi.PodSandbox, ips []string) *api.PodInfo {
	var labelsCopy map[string]string
	if labels := pod.GetLabels(); len(labels) > 0 {
		labelsCopy = make(map[string]string, len(labels))
		for k, v := range labels {
			labelsCopy[k] = v
		}
	}
	info := &api.PodInfo{
		Name:   pod.GetName(),
		Labels: labelsCopy,
		Namespace: &api.Namespace{
			Name: pod.GetNamespace(),
		},
		Node: &api.Node{
			Name: r.nodeName,
		},
		LastUpdated: time.Now().Unix(),
		UID:         pod.GetUid(),
		IPs:         ips,
	}
	if r.nsLister != nil {
		if ns, err := r.nsLister.Get(pod.GetNamespace()); err == nil {
			info.Namespace.Labels = ns.Labels
		}
	}
	return info
}

func getNetworkNamespace(pod *nriapi.PodSandbox) string {
	for _, ns := range pod.GetLinux().GetNamespaces() {
		if ns.GetType() == "network" && ns.GetPath() != "" {
			return ns.GetPath()
		}
	}
	return ""
}

func nonEmptyIPs(ips []string) []string {
	var out []string
	for _, ip := range ips {
		if ip != "" {
			out = append(out, ip)
		}
	}
	return out
}

// pluginService adapts Resolver to nriapi.PluginService without exposing NRI
// RPC methods on Resolver.
type pluginService struct {
	r *Resolver
}

func (s *pluginService) Configure(_ context.Context, req *nriapi.ConfigureRequest) (*nriapi.ConfigureResponse, error) {
	klog.Infof("Configured NRI resolver %s-%s for runtime %s/%s", s.r.pluginIdx, s.r.pluginName, req.GetRuntimeName(), req.GetRuntimeVersion())
	return &nriapi.ConfigureResponse{Events: subscribedEventMask()}, nil
}

func (s *pluginService) Synchronize(ctx context.Context, req *nriapi.SynchronizeRequest) (*nriapi.SynchronizeResponse, error) {
	s.r.handleSynchronize(ctx, req)
	return &nriapi.SynchronizeResponse{More: req.GetMore()}, nil
}

func (s *pluginService) Shutdown(_ context.Context, _ *nriapi.Empty) (*nriapi.Empty, error) {
	klog.Infof("NRI runtime shutting down")
	return &nriapi.Empty{}, nil
}

func (s *pluginService) RunPodSandbox(ctx context.Context, req *nriapi.RunPodSandboxRequest) (*nriapi.RunPodSandboxResponse, error) {
	s.r.handleRunPodSandbox(ctx, req.GetPod())
	return &nriapi.RunPodSandboxResponse{}, nil
}

func (s *pluginService) StopPodSandbox(ctx context.Context, req *nriapi.StopPodSandboxRequest) (*nriapi.StopPodSandboxResponse, error) {
	s.r.handleStopOrRemovePodSandbox(ctx, req.GetPod())
	return &nriapi.StopPodSandboxResponse{}, nil
}

func (s *pluginService) RemovePodSandbox(ctx context.Context, req *nriapi.RemovePodSandboxRequest) (*nriapi.RemovePodSandboxResponse, error) {
	s.r.handleStopOrRemovePodSandbox(ctx, req.GetPod())
	return &nriapi.RemovePodSandboxResponse{}, nil
}

func (s *pluginService) StateChange(ctx context.Context, evt *nriapi.StateChangeEvent) (*nriapi.Empty, error) {
	switch evt.GetEvent() {
	case nriapi.Event_RUN_POD_SANDBOX:
		s.r.handleRunPodSandbox(ctx, evt.GetPod())
	case nriapi.Event_STOP_POD_SANDBOX, nriapi.Event_REMOVE_POD_SANDBOX:
		s.r.handleStopOrRemovePodSandbox(ctx, evt.GetPod())
	}
	return &nriapi.Empty{}, nil
}

func (s *pluginService) UpdatePodSandbox(_ context.Context, _ *nriapi.UpdatePodSandboxRequest) (*nriapi.UpdatePodSandboxResponse, error) {
	return &nriapi.UpdatePodSandboxResponse{}, nil
}

func (s *pluginService) PostUpdatePodSandbox(_ context.Context, _ *nriapi.PostUpdatePodSandboxRequest) (*nriapi.PostUpdatePodSandboxResponse, error) {
	return &nriapi.PostUpdatePodSandboxResponse{}, nil
}

func (s *pluginService) CreateContainer(_ context.Context, _ *nriapi.CreateContainerRequest) (*nriapi.CreateContainerResponse, error) {
	return &nriapi.CreateContainerResponse{}, nil
}

func (s *pluginService) PostCreateContainer(_ context.Context, _ *nriapi.PostCreateContainerRequest) (*nriapi.PostCreateContainerResponse, error) {
	return &nriapi.PostCreateContainerResponse{}, nil
}

func (s *pluginService) StartContainer(_ context.Context, _ *nriapi.StartContainerRequest) (*nriapi.StartContainerResponse, error) {
	return &nriapi.StartContainerResponse{}, nil
}

func (s *pluginService) PostStartContainer(_ context.Context, _ *nriapi.PostStartContainerRequest) (*nriapi.PostStartContainerResponse, error) {
	return &nriapi.PostStartContainerResponse{}, nil
}

func (s *pluginService) UpdateContainer(_ context.Context, _ *nriapi.UpdateContainerRequest) (*nriapi.UpdateContainerResponse, error) {
	return &nriapi.UpdateContainerResponse{}, nil
}

func (s *pluginService) PostUpdateContainer(_ context.Context, _ *nriapi.PostUpdateContainerRequest) (*nriapi.PostUpdateContainerResponse, error) {
	return &nriapi.PostUpdateContainerResponse{}, nil
}

func (s *pluginService) StopContainer(_ context.Context, _ *nriapi.StopContainerRequest) (*nriapi.StopContainerResponse, error) {
	return &nriapi.StopContainerResponse{}, nil
}

func (s *pluginService) RemoveContainer(_ context.Context, _ *nriapi.RemoveContainerRequest) (*nriapi.RemoveContainerResponse, error) {
	return &nriapi.RemoveContainerResponse{}, nil
}

func (s *pluginService) ValidateContainerAdjustment(_ context.Context, _ *nriapi.ValidateContainerAdjustmentRequest) (*nriapi.ValidateContainerAdjustmentResponse, error) {
	return &nriapi.ValidateContainerAdjustmentResponse{}, nil
}
