# bunker

## What it is

`bunker` lets developers run coding agents within isolated & configurable
environments in their local machine. (for remote see ROADMAP.md)

Developers can use the `bunker` CLI tool to create, run and observe
sandboxes on their local machine.

## Why are you building this, what problem does it solve?

When agents are given access to a filesystem and a shell, they are capable
of compromising the host system. An agent could read sensitive data that it
should not read, or it could overwrite memory or system configuration that
it should not be able to. It could execute a fork bomb, remove system
configuration files, or send and receive data to and from malicious hosts.

That should not stop us from writing and running good agent programs that
can use a filesystem and a shell. Instead, it should encourage us to build
runtime environments that are robust to unsafe agentic code execution. Such
a runtime environment would be able to contain even a malicious agent.

This is exactly the problem that `bunker` aims to solve. It provides 
micro-VM based sandboxes with strong kernel isolation that sit behind
an egress that enforces a network policy.
