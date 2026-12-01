# Docker and Deployment

The app ships as a small Docker image that needs no other services. Two Makefile targets deploy it: `make deploy` copies the image to a host over SSH, and `make deploy-scw` pushes it to a Scaleway Serverless Container.

## The image

The `Dockerfile` has two stages:

1. **Builder** (`golang:alpine`, an unpinned tag). It runs on the build machine's own platform (`--platform=$BUILDPLATFORM`), downloads the Go modules, copies the repository and cross-compiles `./cmd/server` for the target platform with `CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH}`. This works without a C toolchain because the SQLite driver is pure Go (see [Data Model](data-model.md#database-driver)).
2. **Runtime** (`alpine:3.19` with `ca-certificates`). The working directory is `/app` and it contains:

| Path in the image | Copied from |
| --- | --- |
| `/app/server` | The binary built in the first stage |
| `/app/templates` | `templates/` |
| `/app/static` | `static/` |
| `/app/docs` | `docs/`, for the in-app `/docs` pages |

The image exposes port 8080 and starts the binary with `CMD ["./server"]`. `.dockerignore` keeps `.git`, `.gitignore`, `.kiro`, `.vscode`, `bin/`, the root `README.md`, a local `server` binary and `heidelberg.db` out of the build context.

## Build and run locally

```bash
make docker
docker run -p 8080:8080 heidelguide
```

`make docker` runs `docker build -t heidelguide .` without a `--platform` flag, so the image is built for the platform of your Docker engine. The server reads `PORT` (default 8080), so `docker run -e PORT=9000 -p 9000:9000 heidelguide` also works.

## The database in a container

The image contains no `heidelberg.db`. On start the server creates `/app/heidelberg.db` inside the container and seeds it, so every new container starts with the [seeded landmarks](data-model.md#seeded-landmarks) and no ratings. Ratings live in the container's filesystem and are lost when the container is removed. The Makefile configures no volume, and `make deploy` removes the old container on every deploy.

## Deploy over SSH: make deploy

`make deploy` first runs `make docker`, then:

1. `docker save heidelguide:latest | gzip | ssh $(DEPLOY_HOST) "gunzip | docker load"` copies the image to the host.
2. Stops and removes the container named `heidelguide` on the host, ignoring errors if it does not exist.
3. Starts a new one with `docker run -d --restart unless-stopped --name heidelguide -p 8080:8080 heidelguide:latest`.

`DEPLOY_HOST` defaults to `gimmebytes-apps-prod`, an SSH host name or alias; override it with `make deploy DEPLOY_HOST=myhost`. The host needs Docker. The image is copied as built, so its platform has to match the host.

## Deploy to Scaleway: make deploy-scw

`make deploy-scw` runs two commands:

1. `docker buildx build --platform=linux/amd64 -t $(SCW_REGISTRY)/heidelguide:latest --push .` builds an amd64 image and pushes it to the Scaleway container registry.
2. `scw container container redeploy container-id=$(SCW_CONTAINER_ID)` redeploys the Serverless Container.

`SCW_REGISTRY` and `SCW_CONTAINER_ID` have no defaults. The Makefile expects them in `.envrc`, which is gitignored (for example, loaded by [direnv](https://direnv.net)). Only `make deploy-scw` needs them; if they are missing, it stops with "SCW_REGISTRY is not set – add it to .envrc", and all other targets work as usual. Pushing requires a Docker login to the registry, and the `scw` CLI has to be configured.

## Deployment paths

```mermaid
flowchart LR
    repo["Repository"] -->|"make docker"| image["Local image heidelguide:latest"]
    image -->|"make deploy: docker save, gzip, ssh"| host["DEPLOY_HOST: docker load"]
    host --> container["docker run -d --restart unless-stopped -p 8080:8080 --name heidelguide"]
    repo -->|"make deploy-scw: docker buildx, linux/amd64, push"| registry["SCW_REGISTRY/heidelguide:latest"]
    registry -->|"scw container container redeploy"| scw["Scaleway Serverless Container SCW_CONTAINER_ID"]
```
