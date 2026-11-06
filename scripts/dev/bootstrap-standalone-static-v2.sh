#!/usr/bin/env bash
set -euo pipefail
# Dormant, reviewed-pair-only Linux x64 host bootstrap. The final pair pins
# must be supplied after the CLI and validator join the V2 source closure.
export PATH=/usr/bin:/bin

if (( $# != 0 )); then
  echo 'standalone static host V2: no arguments are accepted' >&2
  exit 2
fi

# These are intentionally invalid. Never substitute a historical V2 pair.
expected_go_sha='__PENDING_REVIEWED_V2_GO_SHA256__'
expected_json_sha='__PENDING_REVIEWED_V2_JSON_SHA256__'
if [[ ! "$expected_go_sha" =~ ^[0-9a-f]{64}$ ||
      ! "$expected_json_sha" =~ ^[0-9a-f]{64}$ ||
      "$expected_go_sha" =~ ^0+$ || "$expected_json_sha" =~ ^0+$ ]]; then
  echo 'standalone static host V2: reviewed pair pins are not installed' >&2
  exit 1
fi

if [[ "$(/usr/bin/uname -s)" != Linux || "$(/usr/bin/uname -m)" != x86_64 ]]; then
  echo 'standalone static host V2: only Linux x64 is supported' >&2
  exit 1
fi
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
repo_root="$(cd "$script_dir/../.." && pwd -P)"
cd "$repo_root"
if [[ ! -d .cache || -L .cache || ! -f go.work || ! -f go.work.sum ]]; then
  echo 'standalone static host V2: repository cache or workspace metadata is invalid' >&2
  exit 1
fi
generated_go='compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go'
inventory='docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json'
if [[ ! -f "$generated_go" || -L "$generated_go" || ! -f "$inventory" || -L "$inventory" ||
      "$(realpath -e -- "$generated_go")" != "$repo_root/$generated_go" ||
      "$(realpath -e -- "$inventory")" != "$repo_root/$inventory" ||
      "$(sha256sum -- "$generated_go")" != "$expected_go_sha  $generated_go" ||
      "$(sha256sum -- "$inventory")" != "$expected_json_sha  $inventory" ]]; then
  echo 'standalone static host V2: reviewed generated pair differs' >&2
  exit 1
fi

task_dir="$(mktemp -d "$repo_root/.cache/rtm-standalone-host-v2.XXXXXXXX")"
mkdir -p "$task_dir/workspace" "$task_dir/gocache" "$task_dir/gotmp" \
  "$task_dir/tmp" "$task_dir/gomodcache" "$task_dir/gopath" \
  "$task_dir/toolchain" "$task_dir/source-view"
live_metadata=(
  go.work go.work.sum go.mod go.sum
  compiler/go.mod compiler/go.sum cli/go.mod cli/go.sum tools/go.mod tools/go.sum
)
hash_live_metadata() {
  local path
  for path in "${live_metadata[@]}"; do
    if [[ -f "$path" && ! -L "$path" ]]; then
      sha256sum -- "$path"
    elif [[ ! -e "$path" && ! -L "$path" ]]; then
      printf 'MISSING  %s\n' "$path"
    else
      printf 'INVALID  %s\n' "$path"
      return 1
    fi
  done
}
hash_live_metadata > "$task_dir/live-metadata-before.sha256"
finish() {
  local status=$?
  trap - EXIT
  set +e
  hash_live_metadata > "$task_dir/live-metadata-after.sha256"
  if ! cmp -s "$task_dir/live-metadata-before.sha256" "$task_dir/live-metadata-after.sha256"; then
    echo "standalone static host V2: live metadata changed; inspect $task_dir" >&2
    status=1
  fi
  if [[ -n "${source_view_before:-}" &&
        "$(sha256sum -- "$source_view" "$source_stub")" != "$source_view_before" ]]; then
    echo "standalone static host V2: inert source view changed; inspect $task_dir" >&2
    status=1
  fi
  if (( status != 0 )); then
    echo "standalone static host V2: failed; retained task cache: $task_dir" >&2
  fi
  exit "$status"
}
trap finish EXIT

{
  printf 'go 1.26.0\n\nuse (\n'
  printf '\t%s\n' "$repo_root" "$repo_root/compiler" "$repo_root/cli" "$repo_root/tools"
  printf ')\n'
} > "$task_dir/workspace/go.work"
cp -- go.work.sum "$task_dir/workspace/go.work.sum"
if [[ ! "$repo_root" =~ ^/[A-Za-z0-9_./-]+$ ||
      ! "$task_dir" =~ ^/[A-Za-z0-9_./-]+$ ]]; then
  echo 'standalone static host V2: paths cannot encode the exact overlay' >&2
  exit 1
fi
source_view="$task_dir/source-view/overlay.json"
source_stub="$task_dir/source-view/inert_generated.go"
printf 'package runtimeobjecttrust\n\n' > "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticManifestBytesV2 []byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticManifestDigestV2 [32]byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticGeneratorSourceDigestV2 [32]byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticProducerSetDigestV2 [32]byte\n' >> "$source_stub"
printf 'var embeddedLinuxX64StandaloneStaticDeclarationsV2 %s\n' \
  '[]embeddedDeclarationRecordV1' >> "$source_stub"
printf '{"Replace":{"%s":"%s"}}\n' \
  "$repo_root/$generated_go" "$source_stub" > "$source_view"
source_view_before="$(sha256sum -- "$source_view" "$source_stub")"

# The wrapper's Python and core utilities are part of its separately audited
# bootstrap boundary. No unverified Go helper is executed by this step.
/usr/bin/python3 - "$repo_root" "$inventory" "$source_stub" <<'PY'
import hashlib, json, os, pathlib, stat, sys
root, manifest, stub = sys.argv[1:]
with open(manifest, 'rb') as stream:
    data = json.load(stream)
if (data.get('schema') != 'tetra.runtime-object-trust-manifest.standalone-static.v2'
        or data.get('target') != 'linux-x64'):
    raise SystemExit('standalone static host V2: invalid source inventory')
records = data.get('inputs')
if not isinstance(records, list) or not 100 <= len(records) <= 8192:
    raise SystemExit('standalone static host V2: source inventory extent differs')
helper_identity = 'repo/scripts/tools/rtm_v1_projection_v3.py'
helpers = [item for item in records if item.get('path') == helper_identity]
if (len(helpers) != 1 or helpers[0].get('class') != 'Repository'
        or helpers[0].get('kind') != 4):
    raise SystemExit('standalone static host V2: projection helper row differs')
helper_record = helpers[0]
helper_path = pathlib.Path(root)
for part in helper_identity[5:].split('/'):
    helper_path = helper_path / part
    if helper_path.is_symlink():
        raise SystemExit('standalone static host V2: projection helper symlink')
helper_before = helper_path.lstat()
if not stat.S_ISREG(helper_before.st_mode):
    raise SystemExit('standalone static host V2: projection helper is not regular')
helper_bytes = helper_path.read_bytes()
helper_after = helper_path.lstat()
if ((helper_before.st_dev, helper_before.st_ino, helper_before.st_size, helper_before.st_mode)
        != (helper_after.st_dev, helper_after.st_ino, helper_after.st_size, helper_after.st_mode)
        or len(helper_bytes) != helper_record.get('bytes')
        or helper_record.get('sha256') != 'sha256:' + hashlib.sha256(helper_bytes).hexdigest()):
    raise SystemExit('standalone static host V2: projection helper bytes differ')
projection = {}
exec(compile(helper_bytes, str(helper_path), 'exec'), projection)
seen, required = set(), {
    'repo/cli/cmd/tetra/tetra_core.go',
    'repo/compiler/cmd/validate-standalone-static-host-v2/main.go',
    ('source-view/repo/compiler/internal/runtimeobjecttrust/'
     'generated_linux_x64_standalone_static_v2.go'),
}
for item in records:
    identity, role = item['path'], item['class']
    if identity in seen or not isinstance(identity, str):
        raise SystemExit('standalone static host V2: duplicate source identity')
    seen.add(identity)
    if role == 'Repository':
        if not identity.startswith('repo/'):
            raise SystemExit('standalone static host V2: bad repository identity')
        parts = identity[5:].split('/')
        if any(part in ('', '.', '..') for part in parts):
            raise SystemExit('standalone static host V2: source path escape')
        path = pathlib.Path(root)
        for part in parts:
            path = path / part
            if path.is_symlink():
                raise SystemExit('standalone static host V2: source symlink')
    elif role == 'SourceView':
        if identity != ('source-view/repo/compiler/internal/runtimeobjecttrust/'
                        'generated_linux_x64_standalone_static_v2.go'):
            raise SystemExit('standalone static host V2: extra source view')
        path = pathlib.Path(stub)
    elif role in ('Module', 'BuildSettings'):
        continue
    else:
        raise SystemExit('standalone static host V2: unknown input class')
    digest = item['sha256']
    if not isinstance(digest, str) or not digest.startswith('sha256:') or len(digest) != 71:
        raise SystemExit('standalone static host V2: malformed source digest')
    if item['kind'] == 5 and item['bytes'] == 0 and digest == 'sha256:' + '0' * 64:
        if path.exists() or path.is_symlink():
            raise SystemExit('standalone static host V2: absent source appeared')
        continue
    before = path.lstat()
    if not stat.S_ISREG(before.st_mode):
        raise SystemExit('standalone static host V2: source is not regular')
    contents = path.read_bytes()
    after = path.lstat()
    if ((before.st_dev, before.st_ino, before.st_size, before.st_mode)
            != (after.st_dev, after.st_ino, after.st_size, after.st_mode)):
        raise SystemExit('standalone static host V2: source changed during read')
    if (len(contents) != item['bytes']
            or projection['source_digest'](item, contents) != digest[7:]):
        raise SystemExit('standalone static host V2: repository source differs')
if not required <= seen:
    raise SystemExit('standalone static host V2: CLI or validator source closure absent')
PY

seed_cache="${TETRA_STANDALONE_STATIC_V2_SEED_CACHE:-${GOMODCACHE:-${GOPATH:-$HOME/go}/pkg/mod}}"
if [[ "$seed_cache" != /* || ! -d "$seed_cache/cache/download" ]]; then
  echo 'standalone static host V2: existing local module cache is required' >&2
  exit 1
fi
toolchain_zip="$seed_cache/cache/download/golang.org/toolchain/@v/v0.0.1-go1.26.5.linux-amd64.zip"
if [[ ! -f "$toolchain_zip" || -L "$toolchain_zip" ||
      "$(sha256sum -- "$toolchain_zip")" != \
      "fa1f92e41b70c6649bd78b1ab98b940f19adf3e71aeb0bcb5a177bcc25699df5  $toolchain_zip" ]]; then
  echo 'standalone static host V2: pinned local Go toolchain ZIP differs' >&2
  exit 1
fi
unzip -q "$toolchain_zip" -d "$task_dir/toolchain"
go_bin="$task_dir/toolchain/golang.org/toolchain@v0.0.1-go1.26.5.linux-amd64/bin/go"
if [[ ! -f "$go_bin" || "$(sha256sum -- "$go_bin")" != \
      "8da5fd321795754b994c64e3eb8a5a14ff47bd285559a7e876f3c79abafc67f9  $go_bin" ]]; then
  echo 'standalone static host V2: extracted Go binary differs' >&2
  exit 1
fi
go_proxy="file://$seed_cache/cache/download"
run_go() {
  env -i PATH=/usr/bin:/bin \
    GOWORK="$task_dir/workspace/go.work" GOCACHE="$task_dir/gocache" \
    GOTMPDIR="$task_dir/gotmp" TMPDIR="$task_dir/tmp" \
    GOMODCACHE="$task_dir/gomodcache" GOPATH="$task_dir/gopath" \
    GOENV=off GOTOOLCHAIN=local GOEXPERIMENT=nodwarf5 GOTELEMETRY=off \
    GOFLAGS=-p=1 GO111MODULE=on GOOS=linux GOARCH=amd64 GOAMD64=v1 \
    CGO_ENABLED=0 GOSUMDB=off GOPROXY="$go_proxy" "$go_bin" "$@"
}
if [[ "$(run_go version)" != 'go version go1.26.5 linux/amd64' ]]; then
  echo 'standalone static host V2: pinned Go version differs' >&2
  exit 1
fi
run_go list -mod=readonly -overlay="$source_view" -m all > "$task_dir/selected-modules.txt"
run_go list -mod=readonly -overlay="$source_view" -deps -json -buildvcs=false \
  ./compiler/cmd/validate-standalone-static-host-v2 ./cli/cmd/tetra \
  > "$task_dir/selected-packages.txt"
go_proxy=off

# A new Go file or embed in a selected package must be rejected before the
# validator binary is compiled, even if every previously listed file matches.
/usr/bin/python3 - "$repo_root" "$task_dir" "$inventory" "$generated_go" \
  "$task_dir/toolchain/golang.org/toolchain@v0.0.1-go1.26.5.linux-amd64" <<'PY'
import json, os, pathlib, sys, zipfile
root, task, inventory, generated, toolchain = sys.argv[1:]
root = pathlib.Path(root)
task = pathlib.Path(task)
inputs = json.load(open(inventory, 'rb'))['inputs']
known = {item['path'] for item in inputs if item['class'] == 'Repository'}
decoder = json.JSONDecoder()
text = (task / 'selected-packages.txt').read_text()
position, packages, seen = 0, 0, set()
file_fields = ('GoFiles', 'CgoFiles', 'SFiles', 'CFiles', 'CXXFiles',
               'MFiles', 'HFiles', 'FFiles', 'SwigFiles', 'SwigCXXFiles',
               'SysoFiles', 'EmbedFiles')
toolchain = pathlib.Path(toolchain)
module_root = task / 'gomodcache/golang.org/x/arch@v0.31.0'
module_zip = task / 'gomodcache/cache/download/golang.org/x/arch/@v/v0.31.0.zip'
with zipfile.ZipFile(module_zip) as archive:
    module_members = {name: archive.read(name) for name in archive.namelist()
                      if not name.endswith('/')}
while text[position:].strip():
    package, end = decoder.raw_decode(
        text, position + len(text[position:]) - len(text[position:].lstrip()))
    position = end
    packages += 1
    path = package.get('ImportPath')
    if (not path or path in seen or package.get('Incomplete') or package.get('Error')
            or package.get('DepsErrors')):
        raise SystemExit('standalone static host V2: incomplete selected package graph')
    seen.add(path)
    directory = pathlib.Path(package['Dir'])
    files = [name for field in file_fields for name in package.get(field, ())]
    if package.get('Standard'):
        if not directory.is_relative_to(toolchain):
            raise SystemExit('standalone static host V2: standard package outside pinned toolchain')
        continue
    if directory.is_relative_to(module_root):
        if module_root.is_symlink():
            raise SystemExit('standalone static host V2: module root is a symlink')
        for name in files:
            source = directory / name
            relative = source.relative_to(module_root).as_posix()
            cursor = module_root
            for part in pathlib.PurePosixPath(relative).parts:
                cursor = cursor / part
                if cursor.is_symlink():
                    raise SystemExit('standalone static host V2: module source is a symlink')
            member = 'golang.org/x/arch@v0.31.0/' + relative
            if member not in module_members or source.read_bytes() != module_members[member]:
                raise SystemExit('standalone static host V2: module source differs from pinned ZIP')
    elif directory.is_relative_to(root):
        for name in files:
            source = directory / name
            if not source.is_relative_to(root):
                raise SystemExit('standalone static host V2: source path escapes repository')
            identity = 'repo/' + source.relative_to(root).as_posix()
            if identity != 'repo/' + generated and identity not in known:
                raise SystemExit('standalone static host V2: unpinned compiled source ' + identity)
    else:
        raise SystemExit('standalone static host V2: selected package has unbound source origin')
if (not {'tetra_language/cli/cmd/tetra',
         'tetra_language/compiler/cmd/validate-standalone-static-host-v2'} <= seen
        or packages > 4096):
    raise SystemExit('standalone static host V2: selected roots are absent')
PY

# The executable validator is compiled only after every module-cache input it
# can consult is matched to the reviewed V2 inventory, with no extra input.
/usr/bin/python3 - "$task_dir" "$inventory" <<'PY'
import hashlib, json, os, pathlib, re, stat, sys, zipfile
task, inventory = sys.argv[1:]
records = json.load(open(inventory, 'rb'))['inputs']
cache = pathlib.Path(task) / 'gomodcache/cache/download'
expected = {}
module_sources = {}
module_metadata, download_metadata = 0, 0
source_prefix = 'module/golang.org/x/arch@v0.31.0/'
source_names = {
    'x86/x86asm/avx.go', 'x86/x86asm/avx_tables.go',
    'x86/x86asm/decode.go', 'x86/x86asm/gnu.go',
    'x86/x86asm/inst.go', 'x86/x86asm/intel.go',
    'x86/x86asm/plan9x.go', 'x86/x86asm/tables.go',
}
def add_expected(relative, item):
    if (not relative or relative.startswith('/') or '\\' in relative or
            any(part in ('', '.', '..') for part in relative.split('/')) or
            relative in expected):
        raise SystemExit('standalone static host V2: invalid module input identity')
    expected[relative] = item
def matches(item, contents):
    digest = item.get('sha256')
    return (isinstance(digest, str) and digest.startswith('sha256:') and
            len(digest) == 71 and len(contents) == item.get('bytes') and
            hashlib.sha256(contents).hexdigest() == digest[7:])
for item in records:
    if item['class'] != 'Module':
        continue
    identity = item['path']
    if identity.startswith('module-cache/'):
        relative = identity[len('module-cache/'):]
        if relative.endswith('.info'):
            kind = 8
        elif relative.endswith('/list'):
            kind = 9
        elif relative == 'golang.org/x/arch/@v/v0.31.0.zip':
            kind = 10
        elif relative == 'golang.org/x/arch/@v/v0.31.0.ziphash':
            kind = 11
        else:
            raise SystemExit('standalone static host V2: unexpected module-cache record')
        if item['kind'] != kind:
            raise SystemExit('standalone static host V2: module-cache kind differs')
        add_expected(relative, item)
        download_metadata += 1
    elif identity.startswith(source_prefix) and item['kind'] == 1:
        relative = identity[len(source_prefix):]
        if relative not in source_names or relative in module_sources:
            raise SystemExit('standalone static host V2: unexpected x/arch source record')
        module_sources[relative] = item
    elif identity.startswith('module/') and identity.endswith('/go.mod') and item['kind'] == 5:
        stem = identity[len('module/'):-len('/go.mod')]
        module, separator, version = stem.rpartition('@')
        if (not separator or '@' in module or
                not re.fullmatch(r'[A-Za-z0-9._/-]+', module) or
                not re.fullmatch(r'v[0-9A-Za-z.+_-]+', version) or
                any(part in ('', '.', '..') for part in module.split('/'))):
            raise SystemExit('standalone static host V2: invalid module go.mod identity')
        escaped = ''.join('!' + char.lower() if 'A' <= char <= 'Z' else char
                          for char in module)
        add_expected(escaped + '/@v/' + version + '.mod', item)
        module_metadata += 1
    else:
        raise SystemExit('standalone static host V2: invalid module input path')
if (module_metadata != 187 or download_metadata != 332 or
        len(expected) != 519 or set(module_sources) != source_names):
    raise SystemExit('standalone static host V2: module record class extent differs')
if cache.is_symlink() or cache.parent.is_symlink():
    raise SystemExit('standalone static host V2: module cache root is a symlink')
lock_name = 'golang.org/x/arch/@v/v0.31.0.lock'
lock_path = cache / lock_name
if lock_path.exists() or lock_path.is_symlink():
    before = lock_path.lstat()
    if not stat.S_ISREG(before.st_mode):
        raise SystemExit('standalone static host V2: module lock is not regular')
    after = lock_path.lstat()
    if ((before.st_dev, before.st_ino, before.st_size, before.st_mode) !=
            (after.st_dev, after.st_ino, after.st_size, after.st_mode)):
        raise SystemExit('standalone static host V2: module lock changed during check')
actual = set()
for directory, names, files in os.walk(cache, followlinks=False):
    if pathlib.Path(directory).is_symlink():
        raise SystemExit('standalone static host V2: module directory symlink')
    for name in names:
        path = pathlib.Path(directory) / name
        if path == lock_path:
            raise SystemExit('standalone static host V2: module lock is not regular')
        if path.is_symlink():
            raise SystemExit('standalone static host V2: module directory symlink')
    for name in files:
        path = pathlib.Path(directory) / name
        if path.is_symlink():
            raise SystemExit('standalone static host V2: module input symlink')
        relative = path.relative_to(cache).as_posix()
        if relative == lock_name:
            before = path.lstat()
            if not stat.S_ISREG(before.st_mode):
                raise SystemExit('standalone static host V2: module lock is not regular')
            after = path.lstat()
            if ((before.st_dev, before.st_ino, before.st_size, before.st_mode) !=
                    (after.st_dev, after.st_ino, after.st_size, after.st_mode)):
                raise SystemExit('standalone static host V2: module lock changed during check')
            continue
        actual.add(relative)
        if relative not in expected:
            raise SystemExit('standalone static host V2: extra module input')
        item = expected[relative]
        before = path.lstat()
        if not stat.S_ISREG(before.st_mode):
            raise SystemExit('standalone static host V2: module input is not regular')
        contents = path.read_bytes()
        after = path.lstat()
        if ((before.st_dev, before.st_ino, before.st_size, before.st_mode)
                != (after.st_dev, after.st_ino, after.st_size, after.st_mode)):
            raise SystemExit('standalone static host V2: module input changed during read')
        if not matches(item, contents):
            raise SystemExit('standalone static host V2: module input digest differs')
if actual != set(expected) or len(actual) != 519:
    raise SystemExit('standalone static host V2: consulted module input set differs')
module_root = pathlib.Path(task) / 'gomodcache/golang.org/x/arch@v0.31.0'
if module_root.is_symlink():
    raise SystemExit('standalone static host V2: x/arch source root is a symlink')
with zipfile.ZipFile(cache / 'golang.org/x/arch/@v/v0.31.0.zip') as archive:
    for relative, item in module_sources.items():
        source = module_root
        for part in relative.split('/'):
            source = source / part
            if source.is_symlink():
                raise SystemExit('standalone static host V2: x/arch source is a symlink')
        before = source.lstat()
        if not stat.S_ISREG(before.st_mode):
            raise SystemExit('standalone static host V2: x/arch source is not regular')
        contents = source.read_bytes()
        after = source.lstat()
        if ((before.st_dev, before.st_ino, before.st_size, before.st_mode) !=
                (after.st_dev, after.st_ino, after.st_size, after.st_mode)):
            raise SystemExit('standalone static host V2: x/arch source changed during read')
        member = 'golang.org/x/arch@v0.31.0/' + relative
        if not matches(item, contents) or archive.read(member) != contents:
            raise SystemExit('standalone static host V2: x/arch source differs from pinned ZIP')
PY

hash_live_metadata > "$task_dir/live-metadata-after-preflight.sha256"
if ! cmp -s "$task_dir/live-metadata-before.sha256" \
     "$task_dir/live-metadata-after-preflight.sha256" ||
   [[ "$(sha256sum -- "$source_view" "$source_stub")" != "$source_view_before" ]]; then
  echo 'standalone static host V2: preflight changed metadata or source view' >&2
  exit 1
fi

run_go run -mod=readonly -buildvcs=false -overlay="$source_view" \
  ./compiler/cmd/validate-standalone-static-host-v2 \
  --root="$repo_root" --task="$task_dir" --go="$go_bin" \
  --overlay="$source_view" --want-go="$expected_go_sha" \
  --want-inventory="$expected_json_sha"
echo "standalone static host V2: retained receipt and task cache: $task_dir"
