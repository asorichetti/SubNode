# SubNode Kubernetes Deployment

## Prerequisites

- Kubernetes cluster (minikube, kind, or cloud provider)
- kubectl configured
- Docker or container runtime for building images

## Quick Start

### 1. Build and Load Images

```bash
# Using minikube
minikube start
eval $(minikube docker-env)

# Build images
make build-all

# For kind
kind load docker-image subnode-backend:latest
kind load docker-image subnode-frontend:latest
```

### 2. Create Namespace and Secrets

```bash
# Create namespace
kubectl create namespace subnode

# Create database secret
kubectl create secret generic subnode-db \
  --namespace=subnode \
  --from-literal=POSTGRES_USER=subnode \
  --from-literal=POSTGRES_PASSWORD="$(openssl rand -hex 24)" \
  --from-literal=POSTGRES_DB=subnode

# Create JWT secret and admin account
kubectl create secret generic subnode-secrets \
  --namespace=subnode \
  --from-literal=JWT_SECRET="$(openssl rand -base64 48)" \
  --from-literal=ADMIN_USERNAME=admin \
  --from-literal=ADMIN_PASSWORD=change-me
```

> The server refuses to start in release mode (`SERVER_MODE=release`, the
> default) unless `JWT_SECRET` has at least 32 characters and
> `ADMIN_PASSWORD` is set to a non-default value. The admin credentials are
> used for the initial seed (first boot on an empty database). If an existing
> admin still has the development password `admin`, it is replaced with
> `ADMIN_PASSWORD`.

The manifests don't contain these secrets, so applying them again keeps yours.

### 3. Set the trusted proxies

Set `TRUSTED_PROXIES` in the manifest to your cluster's pod network. The
backend only believes `X-Forwarded-For` from those addresses. If it doesn't
cover the frontend and ingress controller pods, all clients share one rate
limit. Requests to the NodePort must come straight from the clients: an address in
`TRUSTED_PROXIES` in front of it would let them choose the IP they are limited by.

### 4. Deploy

```bash
# Apply manifests
kubectl apply -f k8s/deployment.yaml

# Check deployment
kubectl get pods -n subnode
kubectl get services -n subnode
```

### 5. Access the Application

```bash
minikube service frontend -n subnode
```

The NodePort (30080) only answers on nodes that run a frontend pod. That way the
backend sees the clients' own IPs.

## Production Deployment

First follow the Quick Start up to and including step 4, with your own images.
`k8s/deployment.yaml` has the database, the services and the namespace, and
`k8s/deployment.prod.yaml` changes the rest for production.

### 1. Configure TLS

```bash
# Generate self-signed certificate (for testing)
openssl req -x509 -newkey rsa:4096 -keyout tls.key -out tls.crt -days 365 -nodes

# Create TLS secret
kubectl create secret tls subnode-tls \
  --namespace=subnode \
  --key=tls.key \
  --cert=tls.crt
```

### 2. Set the domain

Replace `subnode.example.com` in `k8s/deployment.prod.yaml`. Don't add a rewrite
annotation: the frontend needs the original paths.

### 3. Deploy the production manifest

```bash
kubectl apply -f k8s/deployment.prod.yaml
```

## SQLite Deployment

`k8s/sqlite` runs SubNode without a database server: one backend with its data in
an SQLite file on a persistent volume. It suits small instances. The backend
can't be scaled up, and each update of it causes a few seconds of downtime.

The pods run without root and with read-only filesystems.

### 1. Adjust the manifests

- `kustomization.yaml`: your image registry and tags
- `ingress.yaml`: your domain, and `ingressClassName` if the cluster has no default
- `networkpolicy.yaml`: the namespace of your ingress controller
- `backend.yaml`: `TRUSTED_PROXIES`, set to your pod network
- `pvc.yaml`: a `storageClassName` on local or block storage if the default is a
  network filesystem such as NFS, where SQLite's write-ahead log doesn't work

### 2. Create the namespace and secrets

```bash
kubectl apply -f k8s/sqlite/namespace.yaml

kubectl create secret generic subnode-secrets \
  --namespace=subnode \
  --from-literal=JWT_SECRET="$(openssl rand -base64 48)" \
  --from-literal=ADMIN_PASSWORD=choose-a-password

kubectl create secret tls subnode-tls \
  --namespace=subnode --key=tls.key --cert=tls.crt
```

### 3. Deploy

```bash
kubectl apply -k k8s/sqlite
kubectl rollout status deployment/backend -n subnode
```

### Backups

Take a volume snapshot if your storage supports it. Otherwise stop the backend
(`kubectl scale deployment backend -n subnode --replicas=0`) and copy every
`subnode.db*` file. Recent writes can be in `subnode.db-wal`, so `subnode.db` on
its own is not a complete backup.

`kubectl delete -k k8s/sqlite` deletes the volume claim too, and usually the data
with it.

## Scaling

This applies to the PostgreSQL deployments. With SQLite, scale only the frontend.

```bash
# Scale backend
kubectl scale deployment backend -n subnode --replicas=3

# Scale frontend
kubectl scale deployment frontend -n subnode --replicas=3
```

## Monitoring

```bash
# View logs
kubectl logs -n subnode -l app=backend -f
kubectl logs -n subnode -l app=frontend -f

# View events
kubectl get events -n subnode --sort-by='.lastTimestamp'
```

## Cleanup

```bash
# Delete everything
kubectl delete -f k8s/deployment.yaml
kubectl delete namespace subnode
```
