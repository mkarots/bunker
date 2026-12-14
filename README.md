<p align="center">
  <img src="assets/bunker-logo-light.png" alt="bunker" width="320" />
</p>

## What it is

`bunker` lets developers run coding agents within isolated & configurable
environments in their local machine. (for remote see ROADMAP.md)

Developers can use the `bunker` CLI tool to create, run and observe
sandboxes on their local machine.

## Why are you building this, what problem does it solve?

Developers are running agents locally and on remote servers either directly
on the host machine or using some container runtime like docker. This makes
most agents unsafe by default.

When agents are given access to a filesystem and a shell, they are capable
of compromising the host system. An agent could be: 
    
    1. prompt injected to reveal sensitive information
    2. read/write files that it should not be able to access
    3. execute malicious binaries
    4. deploy fork bombs
    5. send/receive data from malicious 3rd party hosts.

That should not stop us from writing and running powerful agents that use
powerful tools. It should instead, encourage us, to design sandboxes around
those failure modes so that we guarantee isolation and security by design. 
This is exactly the problem that `bunker` aims to solve. 


## How does it work

`bunker` consists of a CLI client and a daemon process that communicate
through a unix domain socket.

Internally, it uses [`libkrun`](https://github.com/containers/libkrun) to embed and boot lightweight Linux microVMs directly — without running a separate 
hypervisor daemon like [QEMU](https://www.qemu.org/) or [Docker Desktop](https://www.docker.com/products/docker-desktop/). `libkrun` calls out to
the [`Hypervisor.framework`](https://developer.apple.com/documentation/hypervisor) on macOS and [`KVM`](https://www.linux-kvm.org/) on Linux, so `bunker` works for both of
these operating systems out of the box.


