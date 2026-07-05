# docker-webhook

A minimal Go HTTP server that triggers a Docker redeploy when called. On each webhook request it:

1. Pulls the latest image
2. Inspects the running container to capture its full configuration
3. Stops and removes the old container
4. Recreates the container from the saved config with the new image
5. Starts it

Uses the official [Moby SDK](https://github.com/moby/moby) (`github.com/moby/moby/client`) and communicates with Docker via the Unix socket.

---

## Endpoint

```
POST /update_container
Authorization: Bearer <WEBHOOK_SECRET>
```

| Response | Meaning |
|---|---|
| `200 OK` | Redeploy succeeded |
| `401 Unauthorized` | Missing or wrong Bearer token |
| `500 Internal Server Error` | Docker operation failed (body contains the error) |

---

## Configuration

All configuration is done through environment variables. Copy `.env.example` to `.env` and fill in the values.

| Variable | Required | Default | Description |
|---|---|---|---|
| `WEBHOOK_SECRET` | yes | — | Bearer token expected in the `Authorization` header |
| `DOCKER_IMAGE` | yes | — | Full image reference to pull, e.g. `myrepo/myapp:latest` |
| `DOCKER_CONTAINER` | yes | — | Name of the container to stop, remove, and recreate |
| `PORT` | no | `8080` | Port the server listens on |

---

## Quickstart

### From the pre-built GHCR image (recommended)

```bash
cp .env.example .env
# edit .env with your values

docker compose -f docker-compose.example.yml up -d
```

### Build from source with Docker Compose

```bash
cp .env.example .env
docker compose up -d --build
```

The webhook container mounts `/var/run/docker.sock` so it can manage other containers on the same host.

### Triggering a redeploy

```bash
curl -X POST http://localhost:8080/update_container \
  -H "Authorization: Bearer your-secret-here"
```

---

## How it fits into a CI/CD pipeline

A typical setup: your registry (GitHub Actions, GitLab CI, etc.) builds and pushes a new image, then calls this webhook to redeploy the running container.

```
[CI push image] --> [POST /update_container] --> [pull image + recreate container]
```

GitHub Actions example step:

```yaml
- name: Trigger redeploy
  run: |
    curl -fsS -X POST ${{ secrets.WEBHOOK_URL }} \
      -H "Authorization: Bearer ${{ secrets.WEBHOOK_SECRET }}"
```

---

## Security notes

- Use HTTPS in front of this service (e.g. Caddy, Nginx, a cloud load balancer). The server itself speaks plain HTTP.
- Choose a long random `WEBHOOK_SECRET` — treat it like a password.
- The Docker socket mount grants full Docker daemon access. Run the container on a trusted host and avoid exposing the webhook port publicly without a reverse proxy.

---

## Building locally

Requires Go 1.24+.

```bash
go build -o webhook .
WEBHOOK_SECRET=secret DOCKER_IMAGE=myrepo/myapp:latest DOCKER_CONTAINER=myapp ./webhook
```

---

## CI/CD — GitHub Actions

The workflow at `.github/workflows/release.yml` builds a multi-platform image (`linux/amd64` + `linux/arm64`) and pushes it to GHCR automatically.

| Trigger | Tags pushed |
|---|---|
| Push to `main` | `latest` |
| Tag `v1.2.3` | `v1.2.3`, `1.2.3`, `1.2`, `1` |
| Pull request | image built but **not** pushed |

No secrets need to be configured — the workflow uses the built-in `GITHUB_TOKEN` with `packages: write` permission.

To use the published image, update the `image:` line in `docker-compose.example.yml`:

```yaml
image: ghcr.io/domints/DockerWebHook:latest
```

---

## File structure

```
.
├── main.go                          # HTTP server, Bearer auth middleware, webhook handler
├── docker.go                        # Docker pull + inspect + stop/remove/recreate/start
├── Dockerfile                       # Multi-stage build: golang:1.24-alpine → alpine:3.20
├── docker-compose.yml               # Build-from-source Compose service
├── docker-compose.example.yml       # Compose service using the GHCR image
├── .github/workflows/release.yml    # Build & push to GHCR on push/tag
├── .env.example                     # Environment variable reference
├── go.mod
└── go.sum
```
