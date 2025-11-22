# HackEPS Orchestrator (scaffold)

Lightweight Go scaffolding for exploring multi-cloud + edge orchestration. Commands are intentionally simple so you can extend them with real AWS/GCP calls, SSH provisioning, and cluster installers (K3s/Nomad/etc).

## Requirements

- Go 1.21+

## Quickstart

```bash
go run ./cmd/hackeps version
go run ./cmd/hackeps list-machines
go run ./cmd/hackeps list-machines --provider aws
go run ./cmd/hackeps plan-cluster --count 3 --vcpu 4 --memory 8
go run ./cmd/hackeps edge-register --name rpi --addr 192.168.1.50:22 --owner alex
go run ./cmd/hackeps edge-list
go run ./cmd/hackeps edge-remove --name rpi

# GCP example parity (from python examples)
go run ./cmd/hackeps gcp-find-instance --credentials path/to/key.json --zone us-central1-a --region us-central1 --cpus 2 --ram 4
go run ./cmd/hackeps gcp-create-instance --credentials path/to/key.json --zone us-central1-a --name demo --machine-type e2-medium --ssh-key \"user:ssh-rsa AAA...\"
go run ./cmd/hackeps gcp-list-instances --credentials path/to/key.json --zone us-central1-a
go run ./cmd/hackeps gcp-delete-instance --credentials path/to/key.json --name demo --zone us-central1-a

# AWS examples (use env/profile for credentials)
go run ./cmd/hackeps aws-list-instance-types --region us-east-1 --vcpu 2 --memory 4
go run ./cmd/hackeps aws-create-instance --region us-east-1 --name demo --instance-type t3.micro --ami ami-xxxxxxxx --key-name my-keypair
go run ./cmd/hackeps aws-list-instances --region us-east-1
go run ./cmd/hackeps aws-delete-instance --region us-east-1 --id i-0123456789abcdef0
```

## Project layout

- `cmd/hackeps`: CLI entry point.
- `internal/provider`: Provider interface and sample AWS/GCP stubs; swap for real SDK calls.
- `internal/edge`: In-memory edge node registry; replace with persistence + SSH bootstrap.
- `internal/cluster`: Simple planner that picks the cheapest matching machine types.

## Next steps

- Wire real AWS/GCP SDK calls to fetch machine catalogs and launch instances.
- Add persistence (SQLite/Postgres) for accounts, clusters, and edge nodes.
- Add bootstrap routines (cloud-init/SSH) to install your chosen cluster runtime.
- Expose an HTTP API or web UI on top of the CLI for user flows and monitoring.
