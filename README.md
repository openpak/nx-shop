# Switch eShop Server

OpenPak's Switch eShop Server.

| | |
| --- | --- |
| Network | Nintendo Switch (firmware 22.5.0 and 23.0.1) |
| Role | Native eShop for real Switch consoles: store catalog, acquire, install chain and store admin API |
| Depends on | [`nx-baas`](https://github.com/openpak/nx-baas) (identity, tokens, internal listener), `nx-common` (vendored in `vendor/`) |
| Used by | [`nx-baas`](https://github.com/openpak/nx-baas) forwards the console store routes here |
| Image | `ghcr.io/openpak/nx-shop` |
| Licence | AGPL-3.0-only |

## What it serves

| Endpoint | What |
| --- | --- |
| `:21000` (TLS, `NX_ADDR`) | Store chain consoles walk: catalog, acquire, rights, CNMT, issue and install |
| `:20070` (HTTP, `NX_API_ADDR`) | `/internal/store/*` and the console routes nx-baas forwards |
| Beach, tigers, tagaya, idbe, bvc, pearljam | Device links, digital bundles and other store services |

## Run

```sh
NX_CORE_URL=http://openpak-nx-baas:20070 go run .
```

## Docs

- [Protocol](docs/protocol.md)
- [Deploy](docs/deploy.md)
- [Store design](docs/native-shop.md)
- [Store admin API](docs/store-admin-api.md)

## Local testing and contributing

Run the clean-checkout check without owner credentials or production access:

```sh
GOWORK=off go vet ./... && GOWORK=off go test -race ./...
```

Tests use synthetic shop catalog/entitlement fixtures and a throwaway signing key; `nx-common` is vendored so the module builds standalone.

- **Quickstart & starter tasks:** [Repository quickstarts](https://docs.openpak.org/contributors/quickstarts/) · [Contributor backlog](https://docs.openpak.org/contributors/backlog/) · [Ports](https://docs.openpak.org/contributors/ports/)
- **Owner & triage:** `switch` team · [Issues](https://github.com/openpak/nx-shop/issues) · [CONTRIBUTING.md](https://github.com/openpak/.github/blob/main/CONTRIBUTING.md) · [SECURITY.md](https://github.com/openpak/.github/blob/main/SECURITY.md)

## Licence

AGPL-3.0-only. See [LICENSE](LICENSE).
