# Releasing the SDKs

This repository contains two independently distributed clients. The API is deployed separately.

- TypeScript: npm package `@fazpi-ai/sdk`, source tag `typescript/v0.1.0`.
- Go: module `github.com/fazpi-ai/sdk/go`, tag **`go/v0.1.0`**. The tag prefix is required because the module root is the `go/` subdirectory.
- License: MIT, included in the repository and both client directories.

Before publishing, inspect the full candidate Git tree and run a redacted secret scan, then run `bash scripts/check-release.sh`. Only `.gitignore` and `.github/workflows/ci.yml` are intentionally public hidden paths. Local environment files, credential files, dependency/build directories, archives and internal planning notes must not be committed.

Commit the reviewed source and require green CI before publishing release tags. Publish the exact inspected npm tarball using an authorized npm account with the registry's required 2FA:

```sh
npm publish .release/fazpi-ai-sdk-0.1.0.tgz --access public
```

Verify `npm install @fazpi-ai/sdk@0.1.0` and `go get github.com/fazpi-ai/sdk/go@v0.1.0` from clean projects. Do not move published tags or try to overwrite a published npm version; release a new version for corrections. No GitHub Packages registry is required for the Go module.

The CI workflow checks Node 20, the main Node toolchain, Go and the npm artifact. It does not hold publication credentials or publish automatically.
