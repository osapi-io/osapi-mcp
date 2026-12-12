<p align="center">
  <picture>
    <source srcset="asset/logo-dark.svg" media="(prefers-color-scheme: dark)">
    <source srcset="asset/logo-light.svg" media="(prefers-color-scheme: light)">
    <img src="asset/logo-dark.svg" alt="osapi-mcp" width="250">
  </picture>
</p>

<p align="center">An MCP server with typed tools for the osapi lab, for agents.</p>

<p align="center">
  <a href="https://github.com/osapi-io/osapi-mcp/releases/latest"><img alt="release" src="https://img.shields.io/github/v/release/osapi-io/osapi-mcp?style=for-the-badge"></a>
  <a href="https://codecov.io/gh/osapi-io/osapi-mcp"><img alt="codecov" src="https://img.shields.io/codecov/c/github/osapi-io/osapi-mcp?style=for-the-badge"></a>
  <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/license-MIT-brightgreen.svg?style=for-the-badge"></a>
  <a href="https://github.com/osapi-io/osapi-mcp/actions/workflows/go.yml"><img alt="build" src="https://img.shields.io/github/actions/workflow/status/osapi-io/osapi-mcp/go.yml?style=for-the-badge"></a>
  <a href="https://github.com/goreleaser"><img alt="powered by" src="https://img.shields.io/badge/powered%20by-goreleaser-green.svg?style=for-the-badge"></a>
  <a href="https://conventionalcommits.org"><img alt="conventional commits" src="https://img.shields.io/badge/Conventional%20Commits-1.0.0-yellow.svg?style=for-the-badge"></a>
  <a href="https://just.systems"><img alt="built with just" src="https://img.shields.io/badge/Built_with-Just-black?style=for-the-badge&logo=just&logoColor=white"></a>
  <img alt="gitHub commit activity" src="https://img.shields.io/github/commit-activity/m/osapi-io/osapi-mcp?style=for-the-badge">
</p>

osapi-mcp gives an agent typed tools for the
[osapi lab](https://github.com/osapi-io/osapi-lab), in place of recipes and text
output. It runs on the machine that drives the lab, reads the checkout of
osapi-lab there, and answers over streamable HTTP on loopback and on the tailnet
addresses of that machine. It names each caller and writes one audit line for
each call of a tool.

## 📦 Install

```bash
curl -fsSL https://github.com/osapi-io/osapi-mcp/raw/main/install.sh | bash
```

The script installs to `~/.local/bin`, or to `/usr/local/bin` as root. It
verifies the SHA-256 checksums. To change the directory, set
`OSAPI_MCP_INSTALL_DIR=/some/path`. To install one version, set
`OSAPI_MCP_VERSION=0.1.0`.

<details>
<summary>Other install methods</summary>

### Go install

```bash
go install github.com/osapi-io/osapi-mcp@latest
```

### Build from source

```bash
git clone https://github.com/osapi-io/osapi-mcp.git
cd osapi-mcp
go build -o osapi-mcp .
```

</details>

In the lab, `just mcp` installs it at the version that the lab pins, and runs it
under launchd.

## ✨ Features

| Tool            | Gives                                                                                       |
| --------------- | ------------------------------------------------------------------------------------------- |
| `lab_status`    | the holder of the lock, the controller and its build, each agent, the last build            |
| `int_summary`   | the integration suite for each VM and client, with new and known failures                   |
| `denials`       | the SELinux and AppArmor denials of the VMs, grouped                                        |
| `pr_status`     | the review labels, the review comments that name the head, and the checks of a pull request |
| `feedback`      | keeps a note of a workflow that was slow, and the tool that would help                      |
| `feedback_list` | the notes, the newest first                                                                 |
| `lab_session`   | takes or gives back the lock of the lab for a session                                       |
| `bump`          | puts a build of osapi into the running processes of the lab, in the background              |
| `int`           | runs the integration suite on the VMs, in the background                                    |
| `run_status`    | the status of a run or a request, with the end of its output                                |
| `vm_exec`       | runs one command on a VM, as a user with no rights, and gives its output                    |
| `teardown`      | records a request to remove the lab from the hub                                            |
| `approve`       | starts the run of a request, for an owner                                                   |

- The caller of each request comes from Tailscale `WhoIs` on the tailnet, and
  from `lsof` on loopback. A request that neither names gets 403.
- The server answers only when the host of the URL is an IP address, `localhost`
  or the tailnet name of its machine. Each other host gets 403.
- Each call of a tool writes one line of JSON to the audit log. A tool that
  changes the lab writes one before it acts too, and does not act without it.
- Only a process of the machine of the server may use a tool that changes the
  lab, and each caller of the tailnet that `callers.acting` of the config file
  lists.
- Each call of a tool is a trace, which the server sends to an OTLP endpoint
  when the config has one. No span has an argument, a command line or an output.
- `teardown` only records a request. It runs after a caller of the tailnet that
  `callers.owners` lists calls `approve`, in one hour, and only one time. The
  list is empty by default, and then nobody can make a request. A process of the
  machine of the server cannot approve, and nobody can approve their own
  request.
- No tool changes the sudo rules of the lab, or takes a setting of the firewall
  from a caller. The recipe of `bump` admits osapi and Jaeger in the firewall of
  the hub, and turns off "block all incoming connections" there. The recipe of
  `teardown` removes the two entries.

## 🚀 Usage

Run the server from the checkout of osapi-lab:

```bash
osapi-mcp serve --lab-dir ~/git/osapi-io/osapi-lab
```

Connect a client on the same machine over loopback, or from a different machine
on the tailnet:

```bash
claude mcp add --transport http osapi-lab http://127.0.0.1:8765/mcp
claude mcp add --transport http osapi-lab http://<driver>.<tailnet>.ts.net:8765/mcp
```

`--debug` (`-d`) logs at the debug level, and `--config` (`-f`) names a YAML
file. Each command has both flags. A flag of `serve` sets a key first, then its
`OSAPI_MCP_` environment variable, then the YAML file of `--config`, then the
default:

```yaml
lab:
  dir: /path/to/osapi-lab
  hub_state: .osapi-lab
server:
  port: 8765
github:
  owner: osapi-io
audit:
  path: .lab/mcp/audit.log
feedback:
  path: .lab/mcp/feedback.log
callers:
  acting:
    - node: laptop
      login: alice@example.com
    - tags: ["tag:ci"]
  owners:
    - node: phone
      login: alice@example.com
telemetry:
  tracing:
    otlp_endpoint: ""
    tls:
      enabled: false
```

An unknown key in the file stops the start.

## 🧪 Examples

Ask what runs in the lab, then why a test failed:

```bash
claude -p "Use lab_status, then int_summary. Which failures are new?"
```

## 📚 Documentation

The
[design page](https://github.com/osapi-io/specs/blob/main/components/osapi-mcp/server.md)
tells where the server runs, who may call it, the config, and what each tool
reads.

## 🔗 Related works

- [osapi-lab](https://github.com/osapi-io/osapi-lab). The lab that the tools
  read. Its `just mcp` installs osapi-mcp and runs it as a launchd agent.
- [osapi](https://github.com/osapi-io/osapi). The system that the lab tests. Its
  controller will serve an MCP server of its own for the API
  ([design](https://github.com/osapi-io/specs/blob/main/components/osapi/mcp.md),
  osapi-io/osapi#2019). osapi-mcp stays the server of the lab.
- [MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk). The server, the
  schemas of the tools and the streamable HTTP transport.
- [Tailscale](https://tailscale.com). The local API of Tailscale names each
  caller from a different machine.

## 🤝 Contributing

Refer to the [Contributing](CONTRIBUTING.md) guide for the prerequisites, the
setup, the conventions and the PR workflow.

## 📄 License

The [MIT] License.

[mit]: LICENSE
