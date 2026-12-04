#!/usr/bin/env bash
# Builds and checks local artifacts only. Never commits, tags, pushes or publishes.
set -euo pipefail
cd "$(dirname "$0")/.."
pnpm install --frozen-lockfile --ignore-scripts
pnpm test:contract
pnpm --filter @fazpi-ai/sdk test
GOWORK=off go -C go test -race ./...
GOWORK=off go -C go vet ./...
node --input-type=module <<'JS'
import {readFileSync} from 'node:fs';
const p=JSON.parse(readFileSync('typescript/package.json'));
if(p.name!=='@fazpi-ai/sdk'||p.version!=='0.3.0'||p.private||p.publishConfig?.access!=='public'||p.license!=='MIT')throw new Error('Unexpected release metadata');
if(!readFileSync('go/go.mod','utf8').startsWith('module github.com/fazpi-ai/sdk/go\n'))throw new Error('Unexpected Go module path');
for(const path of ['LICENSE','go/LICENSE','typescript/LICENSE'])if(!readFileSync(path,'utf8').startsWith('MIT License'))throw new Error('Missing license');
JS
mkdir -p .release
(cd typescript && npm pack --pack-destination ../.release --json) > .release/npm-pack.json
node --input-type=module <<'JS'
import {readFileSync} from 'node:fs';
const [p]=JSON.parse(readFileSync('.release/npm-pack.json','utf8'));
if(p.name!=='@fazpi-ai/sdk'||p.version!=='0.3.0')throw new Error('Wrong package identity');
for(const f of p.files)if(!['README.md','LICENSE','package.json'].includes(f.path)&&!/^dist\/[a-z-]+\.(?:js|d\.ts)$/.test(f.path))throw new Error(`Unexpected packed file: ${f.path}`);
if(!p.files.some(f=>f.path==='LICENSE')||!p.files.some(f=>f.path==='dist/index.js'))throw new Error('Incomplete package');
console.log(`Checked local artifact: ${p.filename} (${p.entryCount} files)`);
JS
# Install the actual tarball in a clean project, outside the monorepo.
verify_dir=$(mktemp -d)
trap 'rm -rf "$verify_dir"' EXIT
printf '{"private":true,"type":"module"}\n' > "$verify_dir/package.json"
npm install --prefix "$verify_dir" --ignore-scripts --no-audit --no-fund "$PWD/.release/fazpi-ai-sdk-0.3.0.tgz" >/dev/null
(cd "$verify_dir" && node --input-type=module -e 'import {Fazpi} from "@fazpi-ai/sdk"; if(typeof Fazpi!=="function") throw new Error("Missing export"); console.log("Clean package-name import passed");')
echo 'Release preparation checks passed. Nothing published or pushed.'
