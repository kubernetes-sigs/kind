---
title: "Resource Requirements"
menu:
  main:
    parent: "user"
    identifier: "user-resource-requirements"
    weight: 3
description: |-
  Notes on the resources kind clusters consume and how to measure usage on a running cluster.
---

## Overview

kind runs Kubernetes node containers on the host's container runtime, so the
host's CPU, memory, and disk I/O budgets apply directly to the cluster.

There is no single recommended figure that holds across workloads. Real
resource usage is dominated by what you run on top of the cluster, the
Kubernetes version, and the CNI in use, so the most reliable approach is to
measure against your own scenario rather than aim at a fixed number.

## What Tends to Limit Small Hosts

On very constrained hosts the bottleneck is usually **disk I/O for etcd**
rather than CPU or memory. etcd is sensitive to fsync latency, so SSD-backed
storage and a host that is not heavily contended for I/O make the largest
difference for cluster stability.

If you primarily plan to **build kind node images** (for example, with
`kind build node-image` on macOS or Windows), the floor is higher and is
about VM resources rather than cluster resources; see
[Settings for Docker Desktop](#settings-for-docker-desktop).

## Settings for Docker Desktop

If you are building Kubernetes (for example - `kind build node-image`) on MacOS or Windows then you need a minimum of 6GB of RAM
dedicated to the virtual machine (VM) running the Docker engine. 8GB is recommended.

> **Note**: Resource requirements vary depending on usage.
> The values listed here are minimums for basic clusters.
> Workloads such as building node images, multi-node clusters,
> or running additional components may require more CPU and memory.

To change the resource limits for the Docker on Mac, you'll need to open the
**Preferences** menu.

<img src="/docs/user/images/docker-pref-1.png"/>

Now, go to the **Advanced** settings page, and change the
settings there, see [changing Docker's resource limits][Docker resource lims].

<img src="/docs/user/images/docker-pref-build.png" alt="Setting 8Gb of memory in Docker for Mac" />

To change the resource limits for the Docker on Windows, you'll need to right-click the Moby
icon on the taskbar, and choose "Settings". If you see "Switch to Linux Containers", then you'll need
to do that first before opening "Settings"

<img src="/docs/user/images/docker-pref-1-win.png"/>

Now, go to the **Advanced** settings page, and change the
settings there, see [changing Docker's resource limits][Docker resource lims].

<img src="/docs/user/images/docker-pref-build-win.png" alt="Setting 8Gb of memory in Docker for Windows" />


You may also try removing any unused data left by the Docker engine - e.g.,
`docker system prune`.

## Measuring Cluster Usage

kind labels every node container with `io.x-k8s.kind.cluster=<name>`. Combine
that label with the runtime's `stats` command to watch live CPU and memory
use for a specific cluster (`kind` by default).

For Docker:

```
docker ps --filter label=io.x-k8s.kind.cluster=kind --format '{{.Names}}'
docker stats $(docker ps --filter label=io.x-k8s.kind.cluster=kind --format '{{.Names}}')
```

For [Podman][podman]:

```
podman ps --filter label=io.x-k8s.kind.cluster=kind --format '{{.Names}}'
podman stats $(podman ps --filter label=io.x-k8s.kind.cluster=kind --format '{{.Names}}')
```

For [nerdctl][nerdctl]:

```
nerdctl ps --filter label=io.x-k8s.kind.cluster=kind --format '{{.Names}}'
nerdctl stats $(nerdctl ps --filter label=io.x-k8s.kind.cluster=kind --format '{{.Names}}')
```

For per-pod measurements, install [metrics-server] (not bundled by default)
and use `kubectl top nodes` / `kubectl top pods -A`.

[Docker resource lims]: https://docs.docker.com/docker-for-mac/#advanced
[podman]: https://podman.io/
[nerdctl]: https://github.com/containerd/nerdctl
[metrics-server]: https://github.com/kubernetes-sigs/metrics-server
