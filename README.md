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

Or with Go:

```bash
go install github.com/osapi-io/osapi-mcp@latest
```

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

- The caller of each request comes from Tailscale `WhoIs` on the tailnet, and
  from `lsof` on loopback. A request that neither names gets 403.
- Each call of a tool writes one line of JSON to the audit log.
- No tool runs `teardown` or changes a security setting of the lab.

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

A flag of `serve` sets a key first, then its `OSAPI_MCP_` environment variable,
then the YAML file of `--config`, then the default:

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
```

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

## 🤝 Contributing

Refer to the [Contributing](CONTRIBUTING.md) guide for the prerequisites, the
setup, the conventions and the PR workflow.

## 📄 License

The [MIT] License.

[mit]: LICENSE
