# SubNode

A self-hosted, invite-only community platform inspired by **Reddit** and **Lobsters**.

## 🎯 Vision

SubNode brings the best of Reddit-style threading and Lobsters-style technical curation into a **self-hosted, invite-only** experience. The person hosting a SubNode instance controls who gets in through invite codes—no public signups, no noise, just your community.

## ✨ Key Features

- **Reddit-style**: Sub-nodes (subreddits), posts, upvotes/downvotes (comments are planned)
- **Lobsters-inspired**: Tagged posts, clean minimal UI
- **Invite-only**: Host generates invite codes; only invited users can join
- **Self-hosted**: Runs on your local Kubernetes cluster (or even a single machine)
- **Lightweight**: Minimal resource footprint, easy to maintain

## 🏗️ Architecture

```
┌─────────────────────────────────────────────┐
│                 Kubernetes                   │
│                                              │
│  ┌──────────┐  ┌──────────┐  ┌───────────┐  │
│  │  Frontend│  │  Backend │  │  Postgres  │  │
│  │  (Nginx) │  │  (Go)    │  │  (DB)      │  │
│  └──────────┘  └──────────┘  └───────────┘  │
│                                              │
│  ┌──────────────────────────────────────┐    │
│  │         Ingress Controller            │    │
│  └──────────────────────────────────────┘    │
└─────────────────────────────────────────────┘
```

## 🚀 Quick Start

### Docker Compose (Recommended for Local Dev)

```bash
make dev
```

Open http://localhost:3000 and log in as `admin`/`admin`. For production, see
[Docker Deployment](docs/DOCKER.md).

### Kubernetes

```bash
# Build and load images
minikube start
eval $(minikube docker-env)
make build-all

# Create the namespace and secrets: see docs/KUBERNETES.md, step 2

# Deploy
kubectl apply -f k8s/deployment.yaml

# Access
minikube service frontend -n subnode
```

## 📚 Documentation

- [API Documentation](docs/API.md) - Complete API reference
- [Docker Deployment](docs/DOCKER.md) - Docker Compose setup
- [Kubernetes Deployment](docs/KUBERNETES.md) - K8s setup and scaling
- [Architecture](docs/ARCHITECTURE.md) - System architecture overview

## 📁 Project Structure

```
SubNode/
├── backend/          # Go API server
│   ├── cmd/          # Entry points
│   └── internal/     # Business logic, including database migrations
├── frontend/         # React + TypeScript UI
│   └── src/
├── k8s/              # Kubernetes manifests
│   └── sqlite/       # Deployment without a database server
├── docs/             # Documentation
├── tools/ui-cli/     # Browser tests
└── compose/          # Docker Compose
```

## 🛠️ Tech Stack

- **Backend**: Go (Gin framework)
- **Frontend**: React + TypeScript + Tailwind CSS
- **Database**: PostgreSQL or SQLite
- **Deployment**: Docker Compose or Kubernetes
- **Auth**: JWT + Invite code system

## 🔑 Invite System

The host generates one-time or multi-use invite codes. These codes:
- Link a new user to the hosting instance
- Can expire or be revoked
- Can be single-use or multi-use
- Are the ONLY way to join (no public registration)

## 📜 License

MIT
