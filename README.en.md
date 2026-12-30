# Xinpianchang Stock CLI (`xpc-stock`)

[简体中文](README.md) | English

Official command-line client and AI Agent Skill (`skills/xpc-stock`) for [Xinpianchang Stock](https://stock.xinpianchang.com).

## Features

- **Search & Licensing**: Search licensed footage, AE templates, music, photos, illustrations, and SFX; inspect item specs and per-account SKU license pricing.
- **Local Preview & Demo Downloads**: Save watermarked previews and demos directly to disk without exposing signed source URLs in stdout JSON.
- **Cart, Favorites & Free VIP Claims**: Manage cart and favorites, and claim zero-cost VIP-eligible items with mandatory `--dry-run` + `--yes` confirmation and idempotency keys. Checkout and payment remain strictly web-only.
- **Purchased Originals & Certificates**: List purchased/claimed assets and download original files and license certificates.
- **Security**: Browser device-code authorization (`/cli-authorize`), scoped tokens (`X-Stock-CLI-Token`), OS credential storage (Keychain / Credential Manager / Secret Service), real-name gate, and per-account rate/daily quotas.

## Installation

### From GitHub Releases

Download `xpc-stock-cli-v<version>.zip` from [GitHub Releases](https://github.com/xinpianchang/stock-cli/releases) and run:

- **macOS / Linux**: `sh ./xpc-stock-cli-v<version>/install.sh`
- **Windows (PowerShell)**: `powershell -ExecutionPolicy Bypass -File .\xpc-stock-cli-v<version>\install.ps1`

### Via `go install` (Go 1.25+)

```sh
go install github.com/xinpianchang/stock-cli/cmd/xpc-stock@latest
```

## License

[MIT License](LICENSE)
