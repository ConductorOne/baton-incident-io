![Baton Logo](./baton-logo.png)

# `baton-incident-io` [![Go Reference](https://pkg.go.dev/badge/github.com/conductorone/baton-incident-io.svg)](https://pkg.go.dev/github.com/conductorone/baton-incident-io) ![ci](https://github.com/conductorone/baton-incident-io/actions/workflows/ci.yaml/badge.svg)

`baton-incident-io` is a connector for built using the [Baton SDK](https://github.com/conductorone/baton-sdk).

Check out [Baton](https://github.com/conductorone/baton-sdk) to learn more the project in general.

# Getting Started

## brew

```
brew install conductorone/baton/baton conductorone/baton/baton-incident-io
baton-incident-io
baton resources
```

## docker

```
docker run --rm -v $(pwd):/out -e BATON_DOMAIN_URL=domain_url -e BATON_API_KEY=apiKey -e BATON_USERNAME=username public.ecr.aws/conductorone/baton-incident-io:latest -f "/out/sync.c1z"
```

## source

```
git clone --depth 1 https://github.com/ConductorOne/baton-sdk && (cd baton-sdk && go install ./cmd/baton)
go install github.com/conductorone/baton-incident-io/cmd/baton-incident-io@main

baton-incident-io

baton resources
```

# Data Model

`baton-incident-io` will pull down information about the following resources:
- Users
- Teams and their direct user memberships when a team members attribute ID is configured. See the [connector setup guide](docs/connector.mdx#enable-team-memberships-optional).

# Contributing, Support and Issues

We started Baton because we were tired of taking screenshots and manually
building spreadsheets. We welcome contributions, and ideas, no matter how
small&mdash;our goal is to make identity and permissions sprawl less painful for
everyone. If you have questions, problems, or ideas: Please open a GitHub Issue!

See [CONTRIBUTING.md](https://github.com/ConductorOne/baton/blob/main/CONTRIBUTING.md) for more details.

# `baton-incident-io` Command Line Usage

```
baton-incident-io

Usage:
  baton-incident-io [flags]
  baton-incident-io [command]

Available Commands:
  capabilities       Get connector capabilities
  completion         Generate the autocompletion script for the specified shell
  help               Help about any command

Flags:
      --client-id string             The client ID used to authenticate with ConductorOne ($BATON_CLIENT_ID)
      --client-secret string         The client secret used to authenticate with ConductorOne ($BATON_CLIENT_SECRET)
  -f, --file string                  The path to the c1z file to sync with ($BATON_FILE) (default "sync.c1z")
  -h, --help                         help for baton-incident-io
      --log-format string            The output format for logs: json, console ($BATON_LOG_FORMAT) (default "json")
      --log-level string             The log level: debug, info, warn, error ($BATON_LOG_LEVEL) (default "info")
  -p, --provisioning                 If this connector supports provisioning, this must be set in order for provisioning actions to be enabled ($BATON_PROVISIONING)
      --ticketing                    This must be set to enable ticketing support ($BATON_TICKETING)
  -v, --version                      version for baton-incident-io

Use "baton-incident-io [command] --help" for more information about a command.
```
