# Deployment (Portainer)

Same flow as the music project: GitHub Actions builds an image, pushes it to
GHCR, then redeploys the matching Portainer stack. Two stacks share the Docker
network `platform`: this API (`brewflow-api`, port 3061) and the web UI in
`../point-of-sale-ui` (`brewflow-web`, port 3060). The UI proxies `/api/*` to
`http://brewflow-api:3061`, so the browser only ever talks to the UI's own domain.

## One-time setup

1. Create the Docker network `platform` on the Portainer endpoint (skip if it exists).
2. Create a PostgreSQL database and user for the app (default names `brewflow` /
   `brewflow`) on a Postgres reachable as host `postgres` on `platform`
   (override with `DATABASE_MAIN_HOST`). Migrations run on start
   (`DATABASE_MAIN_AUTOMIGRATE=true`).
3. In each repository (API and UI) set the Actions secrets
   `PORTAINER_URL`, `PORTAINER_USERNAME`, `PORTAINER_PASSWORD`,
   `PORTAINER_STACK_ID`, `PORTAINER_ENDPOINT_ID`.
4. Create the Portainer stacks from `docker-compose.portainer.yml` (API first,
   then UI) and note each stack's id for `PORTAINER_STACK_ID`.
5. If the GHCR packages are private, add GHCR registry credentials in Portainer.

## API stack variables

- Required: `SERVER_JWT_SECRETKEY` (32+ random chars, e.g. `openssl rand -base64 48`),
  `DATABASE_MAIN_PASSWORD`.
- Optional: `IMAGE_OWNER` (default `raymondsugiarto`), `DATABASE_MAIN_HOST`,
  `DATABASE_MAIN_PORT`, `DATABASE_MAIN_USERNAME`, `DATABASE_MAIN_DBNAME`,
  `DATABASE_MAIN_AUTOMIGRATE`, `SERVER_JWT_TTL`, `LOGGER_LEVEL`, `LOGGER_FORMAT`.

The UI stack only needs `IMAGE_OWNER` (optional).

## First deploy: seed data

Seeding is a one-off CLI run against the production database, not part of the
stack. After the API stack is up, run inside the container (or from a machine with
the same database env set):

```sh
docker exec brewflow-api /server seed access
docker exec brewflow-api /server seed user --password '<strong password>'
docker exec brewflow-api /server seed organization --domain <your-public-domain>
```

An organization is matched by the request's domain (`origin`), so the domain you
seed must equal the host users open in the browser (e.g. `pos.example.com`).

## Domain / reverse proxy

Point the public domain at the UI (`brewflow-web`, host port 3060) through your
reverse proxy and forward `Host`/`X-Forwarded-Host` unchanged. The API resolves the
organization from `Origin`, then `X-Forwarded-Host`, then `Host`. Do not expose
the API port publicly unless you need it.

## Release flow

- Push to `main`/`master`: image `<branch>-<sha>` + `latest`, then the stack is redeployed.
- Tag `vX.Y.Z`: versioned image, then redeploy.
- Pull request: build only, nothing is pushed or deployed.

Keep per-machine `config/resources/` and `.env*` out of images; the image uses the
safe templates under `config/example/` and takes everything else from env.
