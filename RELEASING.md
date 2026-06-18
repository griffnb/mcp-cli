# Releasing

Releases are automated by [GoReleaser](https://goreleaser.com) via
`.github/workflows/release.yml`, triggered on any `v*` tag.

## Cut a release

```bash
git tag v0.1.0
git push origin v0.1.0
```

The workflow then:

1. builds static binaries for linux/{amd64,arm64}, darwin/{amd64,arm64}, windows/amd64,
2. packages them as `mcp-cli_<version>_<os>_<arch>.{tar.gz,zip}` with a `checksums.txt`,
3. publishes a GitHub Release with those assets.

`install.sh` reads the latest release, so once the release is published users can:

```bash
curl -fsSL https://raw.githubusercontent.com/griffnb/mcp-cli/main/install.sh | bash
```

## Validate locally before tagging

```bash
go test ./...
goreleaser check                       # validate .goreleaser.yaml
goreleaser release --snapshot --clean  # full matrix build into ./dist, no publish
```

## Notes

- The version is stamped from the tag into `main.version` via ldflags.
- Homebrew/Scoop taps are not configured yet; add a `homebrew_casks` block and a
  tap repo when desired.
