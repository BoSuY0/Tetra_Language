#!/usr/bin/env python3
"""Render the closed Native Toolchain V14 static expectation objects.

This renderer never captures sources and never emits a promotable source lock.
The large Rust tree input must be a previously independently derived manifest;
its 323,914 entry identities are retained and rebound as a static expectation.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import struct
import sys
from pathlib import Path
from urllib.parse import urlsplit


DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V14"
PATCH_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V3"
SCHEMA = "https://tetra-lang.org/schemas/release/"
OUT = Path("docs/release/v1_0")
REGISTRY_PATH = OUT / "native-command-source-registry.v1.json"
PLAN_PATH = OUT / "native-bootstrap-acquisition-plan.v1.json"
RECIPE_PATH = OUT / "native-bootstrap-recipe.v3.json"
PATCH_SET_PATH = OUT / "native-bootstrap-patch-set.v1.json"
MATRIX_PATH = OUT / "native-bootstrap-phase-p-matrix.v3.json"
CORPUS_PATH = OUT / "rust-repair-corpus.v1.json"
PATCH_PATHS = (
    Path("tools/native-bootstrap/patches/rust/0001-hermetic-vendor-only.patch"),
    Path("tools/native-bootstrap/patches/rust/0002-reproducible-bootstrap-paths.patch"),
    Path("tools/native-bootstrap/patches/rust/0003-causal-stage0-only.patch"),
)


def canonical(value: object) -> bytes:
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode()


def digest(value: bytes) -> str:
    return hashlib.sha256(value).hexdigest()


def identity(domain: str, value: dict, key: str) -> str:
    body = dict(value)
    body.pop(key, None)
    encoded = canonical(body)
    return digest(domain.encode() + b"\0" + struct.pack(">Q", len(encoded)) + encoded)


def bind(domain: str, value: dict, key: str) -> dict:
    value[key] = identity(domain, value, key)
    return value


def ordered(domain: str, rows: list) -> str:
    encoded = canonical(rows)
    return digest(domain.encode() + b"\0" + struct.pack(">Q", len(encoded)) + encoded)


def limits(kind: str = "STATIC_ARCHITECTURE_V1", output: int = 268435456) -> dict:
    return bind("tetra.release.limit-profile.v1", {
        "schema": SCHEMA + "limit-profile.v1.schema.json", "profile_kind": kind,
        "cpu_max": 1, "wall_seconds": 7200, "rss_bytes": 2147483648,
        "fd_max": 64, "pids_max": 16, "output_bytes": output,
        "log_bytes": 65536, "instruction_cap": 0, "jobs": 1, "swap_bytes": 0,
    }, "limits_id")


def nonclaims(*claims: str) -> dict:
    values = sorted(set(claims))
    value = {
        "schema": SCHEMA + "nonclaim-set.v1.schema.json",
        "claim_count": len(values), "claims": values,
        "ordered_claims_sha256": ordered("tetra.release.nonclaim-set.v1.ordered-rows", values),
    }
    return bind("tetra.release.nonclaim-set.v1", value, "nonclaim_set_id")


STATIC_NONCLAIMS = (
    "NO_SOURCE_CAPTURE", "NO_COMPILER_BUILD", "NO_BYTE_EQUALITY",
    "NO_HOST_QUALIFICATION", "NO_PRODUCT_QUALIFICATION",
    "NO_EXTERNAL_PUBLICATION", "NO_G0_BINDING",
)


def auth(ordinal: int, object_id: str, kind: str, origin: str, path: str,
         byte_count: int, sha256: str, role: str = "SOURCE_RELEASE_AUTHORITY",
         signer: str = "", profile: str = "WEBPKI_SHA256_V1") -> dict:
    return bind("tetra.release.authentication-object.v1", {
        "ordinal": ordinal, "object_id": object_id, "kind": kind,
        "origin": origin, "path": path, "bytes": byte_count, "sha256": sha256,
        "authority_role": role, "signer_fingerprint": signer,
        "verification_profile": profile,
    }, "row_id")


def redirect(ordinal: int, status: int, source: str, destination: str, path: str) -> dict:
    return bind("tetra.release.source-redirect-row.v1", {
        "ordinal": ordinal, "status": status, "source_host": source,
        "destination_host": destination, "destination_path": path,
    }, "row_id")


def source_row(ordinal: int, source_id: str, project: str, version: str,
               filename: str, origin: str, path: str, byte_count: int, sha256: str,
               mode: str, authentication: list[dict], *, kind: str = "ARCHIVE",
               redirects: list[dict] | None = None, terminal_host: str | None = None,
               terminal_path: str | None = None, index_origin: str = "",
               index_path: str = "", selected_size: int | None = None,
               selected_sha: str | None = None, vcs_repository: str = "",
               vcs_ref: str = "", tag_object: str = "", commit: str = "",
               tree: str = "", consumers: tuple[str, ...] = ("V1-000B", "V1-000"),
               descendants: tuple[str, ...] = ()) -> dict:
    redirects = redirects or []
    value = {
        "ordinal": ordinal, "source_id": source_id, "kind": kind,
        "project": project, "version": version, "filename": filename,
        "initial_origin": origin, "initial_path": path,
        "redirect_count": len(redirects), "redirects": redirects,
        "terminal_host": terminal_host or urlsplit(origin).hostname,
        "terminal_path": terminal_path or path,
        "expected_size": byte_count, "sha256": sha256,
        "authentication_mode": mode,
        "authentication_object_count": len(authentication),
        "authentication_objects": authentication,
        "index_origin": index_origin, "index_path": index_path,
        "selected_row_size": selected_size, "selected_row_sha256": selected_sha,
        "vcs_repository": vcs_repository, "vcs_ref": vcs_ref,
        "tag_object": tag_object, "peeled_commit": commit, "tree": tree,
        "verification_level": "AUDIT_BYTES_VERIFIED",
        "direct_consumer_count": len(consumers), "direct_consumers": list(consumers),
        "invalidation_descendant_count": len(descendants),
        "invalidation_descendants": list(descendants),
    }
    return bind("tetra.release.native-bootstrap-source-row.v2", value, "row_id")


def web_source(object_id: str, origin: str, path: str, byte_count: int, sha256: str) -> dict:
    return auth(0, object_id, "SOURCE_ARCHIVE", origin, path, byte_count, sha256)


GNU_KEY = ("AUTH-GNU-KEYRING", "KEYRING", "https://ftp.gnu.org", "/gnu/gnu-keyring.gpg",
           3675217, "5de4e5fc372d8c32fd6cf154f4250c4d882d1cd4f765fe4f1bc2602bc8bf1510")
RUST_KEY = ("AUTH-RUST-RELEASE-KEY", "KEY", "https://static.rust-lang.org", "/rust-key.gpg.ascii",
            5326, "e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b")
SIGSTORE_ROOT = (
    "AUTH-SIGSTORE-TRUST-ROOT-6494E21E", "SIGSTORE_TRUST_ROOT",
    "https://tuf-repo-cdn.sigstore.dev",
    "/targets/6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66.trusted_root.json",
    6787, "6494e21ea73fa7ee769f85f57d5a3e6a08725eae1e38c755fc3517c9e6bc0b66",
)


def detached(source_id: str, origin: str, path: str, byte_count: int, sha256: str,
             sig_id: str, sig_origin: str, sig_path: str, sig_bytes: int, sig_sha: str,
             key: tuple, fingerprint: str, mode: str = "OPENPGP_DETACHED_V1") -> list[dict]:
    common = ("SOURCE_RELEASE_AUTHORITY", fingerprint, "OPENPGP_V1")
    return [
        auth(0, source_id, "SOURCE_ARCHIVE", origin, path, byte_count, sha256, *common),
        auth(1, sig_id, "SIGNATURE", sig_origin, sig_path, sig_bytes, sig_sha, *common),
        auth(2, key[0], key[1], key[2], key[3], key[4], key[5], *common),
    ]


def build_debian_rows(rows: list[dict]) -> None:
    base = "/archive/debian/20260715T000000Z/dists/bookworm"
    inrelease = (151075, "77737fa4b34f2693e982cc9ee35736816c35a7778fc2d326cc1bbf5b301fe1aa")
    key = (55918, "506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017")
    signer = "4CB50190207B4758A3F73A796ED0E7B82643E131+4D64FEC119C2029067D6E791F8D2585B8783D481"
    entries = (
        ("SL-DEBIAN-BOOKWORM-PACKAGES-ALL", "debian-packages-all", "Packages-all", base + "/main/binary-all/Packages", 4231936, "743228b0bd99db92c91c5c133952cea0ff0c93a2b5b47a058973f3cab40d6481"),
        ("SL-DEBIAN-BOOKWORM-PACKAGES-AMD64", "debian-packages-amd64", "Packages-amd64", base + "/main/binary-amd64/Packages", 8790396, "9e0b5aabb2465b3d2e7a7fe27f9913846277833f7a2826e7767acccff5b588c5"),
        ("SL-DEBIAN-BOOKWORM-SOURCES", "debian-sources", "Sources", base + "/main/source/Sources", 9491888, "92d11a035571df011f06f28c61cb9825130ef1d92abb2f2e0525e8674dc44af8"),
    )
    for source_id, project, filename, path, size, sha in entries:
        objects = [
            auth(0, "AUTH-DEBIAN-BOOKWORM-INRELEASE", "SIGNED_INDEX", "https://snapshot.debian.org", base + "/InRelease", inrelease[0], inrelease[1], "DEBIAN_ARCHIVE_THRESHOLD", signer, "OPENPGP_THRESHOLD_2_V1"),
            auth(1, source_id, "SOURCE_INDEX", "https://snapshot.debian.org", path, size, sha, "DEBIAN_SIGNED_INDEX", "", "OPENPGP_THRESHOLD_2_V1"),
            auth(2, "AUTH-DEBIAN-ARCHIVE-KEYRING", "KEYRING", "https://ftp-master.debian.org", "/keys/archive-key-12.gpg", key[0], key[1], "DEBIAN_ARCHIVE_THRESHOLD", signer, "OPENPGP_THRESHOLD_2_V1"),
        ]
        rows.append(source_row(len(rows), source_id, project, "12.15-20260715T000000Z", filename,
                               "https://snapshot.debian.org", path, size, sha,
                               "OPENPGP_THRESHOLD_2_SIGNED_INDEX_V1", objects, kind="SIGNED_INDEX",
                               index_origin="https://snapshot.debian.org", index_path=base + "/InRelease",
                               selected_size=size, selected_sha=sha))


def build_literal_rows(terminal_template: dict) -> list[dict]:
    rows: list[dict] = []
    build_debian_rows(rows)

    live_commit = "9a268c4c39cae952b268bc86da342be2175f03d4"
    live_sha = "382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214"
    live_path = "/fosslinux/live-bootstrap/archive/" + live_commit + ".tar.gz"
    live_redirect = redirect(0, 302, "github.com", "codeload.github.com", "/fosslinux/live-bootstrap/tar.gz/" + live_commit)
    rows.append(source_row(len(rows), "SL-LIVE-BOOTSTRAP-9A268C4C", "live-bootstrap", live_commit,
        "live-bootstrap-" + live_commit + ".tar.gz", "https://github.com", live_path, 627054, live_sha,
        "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS", [web_source("SL-LIVE-BOOTSTRAP-9A268C4C", "https://github.com", live_path, 627054, live_sha)],
        redirects=[live_redirect], terminal_host="codeload.github.com", terminal_path="/fosslinux/live-bootstrap/tar.gz/" + live_commit,
        vcs_repository="https://github.com/fosslinux/live-bootstrap.git", vcs_ref=live_commit))

    glibc_sha = "59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870"
    rows.append(source_row(len(rows), "SL-GLIBC-GIT-1C9988E", "glibc", "2.43", "glibc-2.43-tetra.tar",
        "https://sourceware.org", "/git/glibc.git", 284293120, glibc_sha,
        "GIT_SMART_HTTP_COMMIT_TREE_V1", [web_source("SL-GLIBC-GIT-1C9988E", "https://sourceware.org", "/git/glibc.git", 284293120, glibc_sha)],
        kind="GIT_ARCHIVE", vcs_repository="https://sourceware.org/git/glibc.git", vcs_ref="refs/tags/glibc-2.43",
        tag_object="5d3654a1b7dccb7959df975ab26868612dbcd24e", commit="1c9988e52540c844928c6d93ff45305adc2c24a0", tree="0fa358553eb3ed41bbebeea5ea153b53b63b75d3"))

    final = [
        ("SL-GCC-16_1", "gcc", "16.1.0", "gcc-16.1.0.tar.xz", "https://ftp.gnu.org", "/gnu/gcc/gcc-16.1.0/gcc-16.1.0.tar.xz", 102456900, "50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79"),
        ("SL-BINUTILS-2_46_1", "binutils", "2.46.1", "binutils-2.46.1.tar.xz", "https://ftp.gnu.org", "/gnu/binutils/binutils-2.46.1.tar.xz", 28636456, "e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4"),
        ("SL-GMP-6_3", "gmp", "6.3.0", "gmp-6.3.0.tar.xz", "https://ftp.gnu.org", "/gnu/gmp/gmp-6.3.0.tar.xz", 2094196, "a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898"),
        ("SL-MPFR-4_2_2", "mpfr", "4.2.2", "mpfr-4.2.2.tar.xz", "https://ftp.gnu.org", "/gnu/mpfr/mpfr-4.2.2.tar.xz", 1505596, "b67ba0383ef7e8a8563734e2e889ef5ec3c3b898a01d00fa0a6869ad81c6ce01"),
        ("SL-MPC-1_3_1", "mpc", "1.3.1", "mpc-1.3.1.tar.gz", "https://ftp.gnu.org", "/gnu/mpc/mpc-1.3.1.tar.gz", 773573, "ab642492f5cf882b74aa0cb730cd410a81edcdbec895183ce930e706c1c759b8"),
        ("SL-ISL-0_27", "isl", "0.27", "isl-0.27.tar.xz", "https://libisl.sourceforge.io", "/isl-0.27.tar.xz", 2056436, "6d8babb59e7b672e8cb7870e874f3f7b813b6e00e6af3f8b04f7579965643d5c"),
        ("SL-LINUX-6_18_38", "linux", "6.18.38", "linux-6.18.38.tar.xz", "https://cdn.kernel.org", "/pub/linux/kernel/v6.x/linux-6.18.38.tar.xz", 154507736, "ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045"),
        ("SL-CMAKE-4_3_4", "cmake", "4.3.4", "cmake-4.3.4.tar.gz", "https://github.com", "/Kitware/CMake/releases/download/v4.3.4/cmake-4.3.4.tar.gz", 12976016, "fdeff897b9eb49d764539f2b1edc6eb7e1440df325678a97c1978499e931adda"),
        ("SL-NINJA-1_13_2", "ninja", "1.13.2", "ninja-1.13.2.tar.gz", "https://github.com", "/ninja-build/ninja/archive/refs/tags/v1.13.2.tar.gz", 292385, "974d6b2f4eeefa25625d34da3cb36bdcebe7fbce40f4c16ac0835fd1c0cbae17"),
        ("SL-PYTHON-3_14_6", "python", "3.14.6", "Python-3.14.6.tar.xz", "https://www.python.org", "/ftp/python/3.14.6/Python-3.14.6.tar.xz", 23921184, "143b1dddefaec3bd2e21e3b839b34a2b7fb9842272883c576420d605e9f30c63"),
        ("SL-MESON-1_11_2", "meson", "1.11.2", "meson-1.11.2.tar.gz", "https://github.com", "/mesonbuild/meson/releases/download/1.11.2/meson-1.11.2.tar.gz", 2463316, "698feae069cef3ecd4d7aaf281d7df359bdfcf555a9a1564383d3b913fa8a736"),
        ("SL-GLIB-2_88_2", "glib", "2.88.2", "glib-2.88.2.tar.xz", "https://download.gnome.org", "/sources/glib/2.88/glib-2.88.2.tar.xz", 5782636, "cf3f215a640c8a4257f14317586b8f1fdd25a10a93cb4bdda147c0f9ad88e74f"),
        ("SL-LIBFFI-3_7_1", "libffi", "3.7.1", "libffi-3.7.1.tar.gz", "https://github.com", "/libffi/libffi/releases/download/v3.7.1/libffi-3.7.1.tar.gz", 1515185, "d5e9a6638ddbd2513ddb54518eb67e4bbe6fa707bcc01c10f6212f0a088d819d"),
        ("SL-PCRE2-10_47", "pcre2", "10.47", "pcre2-10.47.tar.bz2", "https://github.com", "/PCRE2Project/pcre2/releases/download/pcre2-10.47/pcre2-10.47.tar.bz2", 2145789, "47fe8c99461250d42f89e6e8fdaeba9da057855d06eb7fc08d9ca03fd08d7bc7"),
        ("SL-ZLIB-1_3_1", "zlib", "1.3.1", "zlib-1.3.1.tar.gz", "https://zlib.net", "/fossils/zlib-1.3.1.tar.gz", 1512791, "9a93b2b7dfdac77ceba5a558a580e74667dd6fede4585b91eefb60f03b72df23"),
        ("SL-QEMU-11_0_2", "qemu", "11.0.2", "qemu-11.0.2.tar.xz", "https://download.qemu.org", "/qemu-11.0.2.tar.xz", 141403712, "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5"),
    ]
    sigs = {
        "SL-GCC-16_1": (543, "33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246", "D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62"),
        "SL-BINUTILS-2_46_1": (395, "43d12006876d390ea1644cfecfad56fc71871b884dcc4826a0af1a101f677d30", "5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2"),
        "SL-GMP-6_3": (374, "94def8c1a731854de684689126046ec93589147abd4cd0025f12d741d323aa82", "343C2FF0FBEE5EC2EDBEF399F3599FF828C67298"),
        "SL-MPFR-4_2_2": (119, "c63aa4c8a9e678b235e6bdeba3d79f0c0d35c355129ef478a5050655e636bfaa", "A534BE3F83E241D918280AEB5831D11A0D4DB02A"),
        "SL-MPC-1_3_1": (119, "1e34f97870c82ba4ba3e96e3f134906e3d1a43b88ed52061bf1b44f3b6ed1991", "AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3"),
    }
    release_redirects = {
        "SL-CMAKE-4_3_4": "/github-production-release-asset/537699/24e5649f-3e31-4ebf-acd5-0fc89cedfe78",
        "SL-MESON-1_11_2": "/github-production-release-asset/19784232/d340b87f-f1d7-4b71-a583-97d14241a1dd",
        "SL-LIBFFI-3_7_1": "/github-production-release-asset/321154/ba67c7b1-b3a0-43a0-95e6-5df5e8a8a4cf",
        "SL-PCRE2-10_47": "/github-production-release-asset/398251321/87c8a789-7142-45f7-bc0d-54789f44820f",
    }
    for entry in final:
        source_id, project, version, filename, origin, path, size, sha = entry
        mode = "WEBPKI_PLUS_COUNCIL_SHA256"
        objects = [web_source(source_id, origin, path, size, sha)]
        redirects_value: list[dict] = []
        terminal_host = None
        terminal_path = None
        if source_id in sigs:
            sig_size, sig_sha, fingerprint = sigs[source_id]
            objects = detached(source_id, origin, path, size, sha, "SIG-" + source_id[3:], origin, path + ".sig", sig_size, sig_sha, GNU_KEY, fingerprint)
            mode = "OPENPGP_DETACHED_V1"
        elif source_id == "SL-LINUX-6_18_38":
            key = ("AUTH-LINUX-WKD-KEY", "KEY", "https://kernel.org", "/.well-known/openpgpkey/hu/e3n9xnm94c5apezqnj1pmrfuaoyfm8cf", 3576, "61b758f0d4a386fc83565b92cfd6c05879573df0e96d44b71a5a3e19e1a8581a")
            objects = detached(source_id, origin, path, size, sha, "SIG-LINUX-6_18_38", origin, "/pub/linux/kernel/v6.x/linux-6.18.38.tar.sign", 991, "8a6f5151734c4a4838890c1bb806f66e920343fec0290e54f1ecb781ca04a007", key, "647F28654894E3BD457199BE38DBBDC86092693E")
            mode = "OPENPGP_DETACHED_XZ_TAR_KERNEL_V1"
        elif source_id == "SL-QEMU-11_0_2":
            key = ("AUTH-QEMU-KEY", "KEY", "https://keys.openpgp.org", "/vks/v1/by-fingerprint/CEACC9E15534EBABB82D3FA03353C9CEF108B584", 2317, "0ce28d0b02f2e36286be047e1c76558421c8b6324f729462a753cf6cb20fe368")
            objects = detached(source_id, origin, path, size, sha, "SIG-QEMU-11_0_2", origin, path + ".sig", 310, "90930d077385f63676da944f9e849767eca75a25657425d7bdae968af7aaf811", key, "CEACC9E15534EBABB82D3FA03353C9CEF108B584")
            mode = "OPENPGP_DETACHED_EXACT_POST_EXPIRY_V1"
        elif source_id == "SL-PYTHON-3_14_6":
            signer = "SIGSTORE_BUNDLE|fulcio_san=hugo@python.org|oidc_issuer=https://github.com/login/oauth|serial=2E479E1D52DE6F378A5FED3770CE63F240E18928|validity_start=2026-06-10T13:11:12Z|validity_end=2026-06-10T13:21:12Z|rekor_log_id=wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0=|rekor_log_index=1779450776|integrated_time=1781097073|rekor_kind=hashedrekord/0.0.1"
            objects = [
                auth(0, source_id, "SOURCE_ARCHIVE", origin, path, size, sha, "PYTHON_RELEASE_AUTHORITY", signer, "SIGSTORE_BUNDLE_V1"),
                auth(1, "SIG-PYTHON-3_14_6", "SIGSTORE_BUNDLE", origin, path + ".sigstore", 5539, "237b33fd3dcdb3acbd060d21d63fcfd4c06e17e0b35878888b3d37e683a1c36e", "PYTHON_RELEASE_AUTHORITY", signer, "SIGSTORE_BUNDLE_V1"),
                auth(2, SIGSTORE_ROOT[0], SIGSTORE_ROOT[1], SIGSTORE_ROOT[2], SIGSTORE_ROOT[3], SIGSTORE_ROOT[4], SIGSTORE_ROOT[5], "PINNED_SIGSTORE_TRUST_ROOT", "SIGSTORE_TUF_TARGET_SHA256:" + SIGSTORE_ROOT[5], "SIGSTORE_TRUST_ROOT_V1"),
            ]
            mode = "SIGSTORE_BUNDLE_REKOR_FULCIO_CT_V1"
        elif source_id in release_redirects:
            terminal_host = "release-assets.githubusercontent.com"
            terminal_path = release_redirects[source_id]
            redirects_value = [redirect(0, 302, "github.com", terminal_host, terminal_path)]
        elif source_id == "SL-NINJA-1_13_2":
            terminal_host = "codeload.github.com"
            terminal_path = "/ninja-build/ninja/tar.gz/refs/tags/v1.13.2"
            redirects_value = [redirect(0, 302, "github.com", terminal_host, terminal_path)]
        rows.append(source_row(len(rows), source_id, project, version, filename, origin, path, size, sha, mode, objects,
                               redirects=redirects_value, terminal_host=terminal_host, terminal_path=terminal_path))

    mrustc_commit = "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca"
    mrustc_path = "/thepowersgang/mrustc/archive/" + mrustc_commit + ".tar.gz"
    mrustc_sha = "88801c05b82ffbfebb77fc431db0675237238e1e4d0161c520f1efa2f6305c75"
    rows.append(source_row(len(rows), "SL-MRUSTC-0_12_0", "mrustc", "0.12.0", "mrustc-0.12.0.tar.gz",
        "https://github.com", mrustc_path, 1439259, mrustc_sha, "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS",
        [web_source("SL-MRUSTC-0_12_0", "https://github.com", mrustc_path, 1439259, mrustc_sha)],
        redirects=[redirect(0, 302, "github.com", "codeload.github.com", "/thepowersgang/mrustc/tar.gz/" + mrustc_commit)],
        terminal_host="codeload.github.com", terminal_path="/thepowersgang/mrustc/tar.gz/" + mrustc_commit,
        vcs_repository="https://github.com/thepowersgang/mrustc.git", vcs_ref=mrustc_commit))

    rust = [
        ("1.90.0", 272348992, "6bfeaddd90ffda2f063492b092bfed925c4b8c701579baf4b1316e021470daac", 948974, "489c19f20d331765ab2835661eb546de90f6446a107a8db83045e7371e45cae2", "d6462be2325588bca99d549c3a0a32ec8ec8c37e6fce799d7c38963afcd9b734"),
        ("1.91.1", 270957016, "66401bb815e236cc6b2aacbbe23b61b286c1fe27a67902e7c0222cfe77b3dbab", 1033721, "483bb8b271168ee654e3be4f111beefa23b9d0c8b7f4a563a8278978dbe982e5", "64f5ed95d835d931e03e26eb8845cfc62fcb5d0e30c4c10c9a906b76124e0948"),
        ("1.92.0", 271887480, "ebee170bfe4c4dfc59521a101de651e5534f4dae889756a5c97ca9ea40d0c307", 1037027, "b2a49624353173ecdacf59c158c00929300606e1963f6e4609fb483a508402d0", "70dee7300df3ea156c4352dfcf946fbd638b7c674f983132e88364a1f64c795d"),
        ("1.93.1", 270888296, "848c9171212c998c069e6979a205a1a44fa3235a463696d62e24701c83596ce0", 843718, "4812a3c610bacc74eed12c89c312e540722dccccd867bd55096402da13b3a516", "098a19e7253ae98dc893228960228cae111de33118f6e6d2eb25726b49c5ebb4"),
        ("1.94.1", 274077388, "174fce10ce012317ca995810296d8af199318838180b03d68a853e0f02d4b571", 845032, "cc2f04dfc883549d683c8cc2a9393f523a3dfbd931f5d5eaef00303cca64a60d", "936b893ba3ebb57c160a13102836f6a81b3b7364cc14f552dca512f71afb3ebc"),
        ("1.95.0", 238952004, "62b67230754da642a264ca0cb9fc08820c54e2ed7b3baba0289876d4cdb48c08", 848342, "821ff14e4c4a1cbe1e8915f35aff0a3fbbdf8d293ad48ab8f31e3b0440c581f9", "3a675df488a0be0e110c99b8c944c2ff4b6a416f34a4862e600a8144e7152dc3"),
        ("1.96.0", 241429160, "b99ce16cdf0ecfc761b585ac84d131b46733465a02f8ecd0ff2de9713c62ee09", 857570, "9af50610e1d82699f78a40b985c9277ae1a2c5a0bec86ae430cfe58832038285", "f1a44cb1c41bf4bf4fc47a531d2cf49f09726bc440e4b0454d1d20fc14a54d1a"),
    ]
    rust_fingerprint = "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE"
    for version, size, sha, manifest_size, manifest_sha, sig_sha in rust:
        sid = "SL-RUST-" + version.replace(".", "_")
        source_path = "/dist/rustc-" + version + "-src.tar.xz"
        manifest_path = "/dist/channel-rust-" + version + ".toml"
        objects = [
            auth(0, "AUTH-RUST-" + version.replace(".", "") + "-MANIFEST", "MANIFEST", "https://static.rust-lang.org", manifest_path, manifest_size, manifest_sha, "RUST_RELEASE_AUTHORITY", rust_fingerprint, "OPENPGP_V1"),
            auth(1, "AUTH-RUST-" + version.replace(".", "") + "-SIGNATURE", "SIGNATURE", "https://static.rust-lang.org", manifest_path + ".asc", 801, sig_sha, "RUST_RELEASE_AUTHORITY", rust_fingerprint, "OPENPGP_V1"),
            auth(2, RUST_KEY[0], RUST_KEY[1], RUST_KEY[2], RUST_KEY[3], RUST_KEY[4], RUST_KEY[5], "RUST_RELEASE_AUTHORITY", rust_fingerprint, "OPENPGP_V1"),
            auth(3, sid, "SOURCE_ARCHIVE", "https://static.rust-lang.org", source_path, size, sha, "RUST_RELEASE_AUTHORITY", rust_fingerprint, "OPENPGP_V1"),
        ]
        rows.append(source_row(len(rows), sid, "rust", version, "rustc-" + version + "-src.tar.xz",
            "https://static.rust-lang.org", source_path, size, sha,
            "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1", objects,
            index_origin="https://static.rust-lang.org", index_path=manifest_path,
            selected_size=size, selected_sha=sha))

    terminal = json.loads(json.dumps(terminal_template))
    terminal["ordinal"] = len(rows)
    terminal["verification_level"] = "AUDIT_BYTES_VERIFIED"
    terminal["row_id"] = identity("tetra.release.native-bootstrap-source-row.v2", terminal, "row_id")
    rows.append(terminal)

    go = [
        ("SL-GO-1_4-MAINTAINED", "1.4-maintained-20260507", "go-6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f.tar.gz", "https://github.com", "/golang/go/archive/6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f.tar.gz", 10985248, "be795fb45ef9158b1e38a669103ba9bb3b520f1b975337c2c3e32ca6a4235f83"),
        ("SL-GO-1_17_13", "1.17.13", "go1.17.13.src.tar.gz", "https://go.dev", "/dl/go1.17.13.src.tar.gz", 22206518, "a1a48b23afb206f95e7bbaa9b898d965f90826f6f1d1fc0c1d784ada0cd300fd"),
        ("SL-GO-1_20_14", "1.20.14", "go1.20.14.src.tar.gz", "https://go.dev", "/dl/go1.20.14.src.tar.gz", 26202564, "1aef321a0e3e38b7e91d2d7eb64040666cabdcc77d383de3c9522d0d69b67f4e"),
        ("SL-GO-1_22_12", "1.22.12", "go1.22.12.src.tar.gz", "https://go.dev", "/dl/go1.22.12.src.tar.gz", 27566409, "012a7e1f37f362c0918c1dfa3334458ac2da1628c4b9cf4d9ca02db986e17d71"),
        ("SL-GO-1_24_6", "1.24.6", "go1.24.6.src.tar.gz", "https://go.dev", "/dl/go1.24.6.src.tar.gz", 30794139, "e1cb5582aab588668bc04c07de18688070f6b8c9b2aaf361f821e19bd47cfdbd"),
        ("SL-GO-1_26_5", "1.26.5", "go1.26.5.src.tar.gz", "https://go.dev", "/dl/go1.26.5.src.tar.gz", 34140216, "495be4bc87176ac567392e5b4116abd98466d33d7b49d41e764ccc6976b2dc42"),
    ]
    for index, (sid, version, filename, origin, path, size, sha) in enumerate(go):
        redirects_value = []
        terminal_host = None
        terminal_path = None
        vcs_repo = ""
        vcs_ref = ""
        mode = "WEBPKI_PLUS_COUNCIL_SHA256"
        if index == 0:
            terminal_host = "codeload.github.com"
            terminal_path = "/golang/go/tar.gz/6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f"
            redirects_value = [redirect(0, 302, "github.com", terminal_host, terminal_path)]
            vcs_repo = "https://go.googlesource.com/go"
            vcs_ref = "6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f"
            mode = "WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT"
        rows.append(source_row(len(rows), sid, "go", version, filename, origin, path, size, sha, mode,
            [web_source(sid, origin, path, size, sha)], redirects=redirects_value,
            terminal_host=terminal_host, terminal_path=terminal_path,
            vcs_repository=vcs_repo, vcs_ref=vcs_ref))

    build_surface_rows(rows)
    if len(rows) != 47:
        raise ValueError("literal closure must contain exactly 47 rows")
    return rows


def build_surface_rows(rows: list[dict]) -> None:
    surface = [
        ("SL-MESA-26_1_4", "mesa", "26.1.4", "mesa-26.1.4.tar.xz", "https://archive.mesa3d.org", "/mesa-26.1.4.tar.xz", 77677128, "072705caa9adf4740f1489194b13e278ad959166863b5271fe423a86353c9ab6"),
        ("SL-LIBDRM-2_4_134", "libdrm", "2.4.134", "libdrm-2.4.134.tar.xz", "https://dri.freedesktop.org", "/libdrm/libdrm-2.4.134.tar.xz", 437244, "ac5e74d157830eb8bee44c6a6bf3ad49774ef0dd2a72bdad74a8f20308b52a95"),
        ("SL-WAYLAND-1_25", "wayland", "1.25.0", "wayland-1.25.0.tar.xz", "https://gitlab.freedesktop.org", "/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz", 609628, "c065f040afdff3177680600f249727e41a1afc22fccf27222f15f5306faa1f03"),
        ("SL-WAYLAND-PROTOCOLS-1_49", "wayland-protocols", "1.49", "wayland-protocols-1.49.tar.xz", "https://gitlab.freedesktop.org", "/wayland/wayland-protocols/-/releases/1.49/downloads/wayland-protocols-1.49.tar.xz", 150612, "ec4c8f74942d6dff7ace8b4ce4764f0ef9ff618a935d974ea77edee2ad240b14"),
        ("SL-VULKAN-LOADER-1_4_350_1", "vulkan-loader", "1.4.350.1", "vulkan-sdk-1.4.350.1.tar.gz", "https://github.com", "/KhronosGroup/Vulkan-Loader/archive/refs/tags/vulkan-sdk-1.4.350.1.tar.gz", 1800017, "602984a71000981e25e4feb419e6cdd70b18ffe2b8004f60f591706027bca468"),
        ("SL-VULKAN-HEADERS-1_4_350_1", "vulkan-headers", "1.4.350.1", "vulkan-sdk-1.4.350.1.tar.gz", "https://github.com", "/KhronosGroup/Vulkan-Headers/archive/refs/tags/vulkan-sdk-1.4.350.1.tar.gz", 3271464, "6d1bb65e49520344cc0a48af3dc02e993781efff14c7ebdcb8ae9fa23ddf7e83"),
        ("SL-LLVM-22_1_8", "llvm", "22.1.8", "llvm-project-22.1.8.src.tar.xz", "https://github.com", "/llvm/llvm-project/releases/download/llvmorg-22.1.8/llvm-project-22.1.8.src.tar.xz", 167061596, "922f1817a0df7b1489272d18134ee0087a8b068828f87ac63b9861b1a9965888"),
        ("SL-MAKO-1_3_12", "Mako", "1.3.12", "mako-1.3.12.tar.gz", "https://files.pythonhosted.org", "/packages/00/62/791b31e69ae182791ec67f04850f2f062716bbd205483d63a215f3e062d3/mako-1.3.12.tar.gz", 400219, "9f778e93289bd410bb35daadeb4fc66d95a746f0b75777b942088b7fd7af550a"),
        ("SL-MARKUPSAFE-3_0_3", "MarkupSafe", "3.0.3", "markupsafe-3.0.3.tar.gz", "https://files.pythonhosted.org", "/packages/7e/99/7690b6d4034fffd95959cbe0c02de8deb3098cc577c67bb6a24fe5d7caa7/markupsafe-3.0.3.tar.gz", 80313, "722695808f4b6457b320fdc131280796bdceb04ab50fe1795cd540799ebe1698"),
        ("SL-PYYAML-6_0_3", "PyYAML", "6.0.3", "pyyaml-6.0.3.tar.gz", "https://files.pythonhosted.org", "/packages/05/8e/961c0007c59b8dd7729d542c61a4d537767a59645b82a0b521206e1e25c2/pyyaml-6.0.3.tar.gz", 130960, "d76623373421df22fb4cf8817020cbb7ef15c725b9d5e45f17e189bfc384190f"),
        ("SL-PACKAGING-26_2", "packaging", "26.2", "packaging-26.2.tar.gz", "https://files.pythonhosted.org", "/packages/d7/f1/e7a6dd94a8d4a5626c03e4e99c87f241ba9e350cd9e6d75123f992427270/packaging-26.2.tar.gz", 228134, "ff452ff5a3e828ce110190feff1178bb1f2ea2281fa2075aadb987c2fb221661"),
    ]
    detached_data = {
        "SL-MESA-26_1_4": (310, "cd5c898539279a5377a91f8b485208b117d46efe79e987cc220391fe82a8c617", "57551DE15B968F6341C248F68D8E31AFC32428A6", ("AUTH-MESA-KEY", "KEY", "https://keys.openpgp.org", "/vks/v1/by-fingerprint/57551DE15B968F6341C248F68D8E31AFC32428A6", 1057, "dc7248ab0846553112af0b21221bab3ac88b5baf1287f7ede8c36aac5e1fabb0")),
        "SL-LIBDRM-2_4_134": (566, "735f7ec2ac0a38cc6d4fb7c6c74a9c399e2216a8ae6475c7176af06c62ce9a79", "34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48", ("AUTH-FREEDESKTOP-KEY", "KEY", "https://keys.openpgp.org", "/vks/v1/by-fingerprint/34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48", 20862, "c4b5a174b7630982839d63ab10ae64fa10acc3956fdb4dcbcc0fa704c7e9e9dd")),
        "SL-WAYLAND-1_25": (566, "2a951bebd73ebe55e202cfaecd64c07b2665dc25a00cba7629fda3d7e91c0e6f", "34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48", ("AUTH-FREEDESKTOP-KEY", "KEY", "https://keys.openpgp.org", "/vks/v1/by-fingerprint/34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48", 20862, "c4b5a174b7630982839d63ab10ae64fa10acc3956fdb4dcbcc0fa704c7e9e9dd")),
        "SL-WAYLAND-PROTOCOLS-1_49": (566, "b7ac08d3dc5ac88f7a29d4031b725f48dccd29d35f790a5f1de9b905d849bf3f", "34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48", ("AUTH-FREEDESKTOP-KEY", "KEY", "https://keys.openpgp.org", "/vks/v1/by-fingerprint/34FF9526CFEF0E97A340E2E40FDE7BE0E88F5E48", 20862, "c4b5a174b7630982839d63ab10ae64fa10acc3956fdb4dcbcc0fa704c7e9e9dd")),
    }
    pypi = {
        "SL-MAKO-1_3_12": ("https://pypi.org", "/pypi/Mako/1.3.12/json", 564, "99e34eaafbae2ec4eeb6b1460ba7678c6e3a3d20f41272e5082bd55262baedaa"),
        "SL-MARKUPSAFE-3_0_3": ("https://pypi.org", "/pypi/MarkupSafe/3.0.3/json", 578, "c0f8bca50593fca9755db0794e2e582baccee8b4772b3c5bc23274f0387f8419"),
        "SL-PYYAML-6_0_3": ("https://pypi.org", "/pypi/PyYAML/6.0.3/json", 567, "2974da2e33e2c97a43b605bbb75256348264ca49756872841131aface8e32dc0"),
        "SL-PACKAGING-26_2": ("https://pypi.org", "/pypi/packaging/26.2/json", 573, "1eba3d3d4bc252bb13246f1e208f588d004ea48f365f38bdecf144d5a21069fc"),
    }
    for entry in surface:
        sid, project, version, filename, origin, path, size, sha = entry
        mode = "WEBPKI_PLUS_COUNCIL_SHA256"
        objects = [web_source(sid, origin, path, size, sha)]
        redirects_value = []
        terminal_host = None
        terminal_path = None
        index_origin = ""
        index_path = ""
        selected_size = None
        selected_sha = None
        vcs_repo = ""
        vcs_ref = ""
        tag_object = commit = tree = ""
        if sid in detached_data:
            sig_size, sig_sha, fingerprint, key = detached_data[sid]
            objects = detached(sid, origin, path, size, sha, "SIG-" + sid[3:], origin, path + ".sig", sig_size, sig_sha, key, fingerprint)
            mode = "OPENPGP_DETACHED_V1"
        elif sid.startswith("SL-VULKAN"):
            repo = "Vulkan-Loader" if "LOADER" in sid else "Vulkan-Headers"
            terminal_host = "codeload.github.com"
            terminal_path = "/KhronosGroup/{}/tar.gz/refs/tags/vulkan-sdk-1.4.350.1".format(repo)
            redirects_value = [redirect(0, 302, "github.com", terminal_host, terminal_path)]
            vcs_repo = "https://github.com/KhronosGroup/{}.git".format(repo)
            vcs_ref = "refs/tags/vulkan-sdk-1.4.350.1"
            if repo == "Vulkan-Loader":
                tag_object = commit = "a9e72c66d5cb79911eb9a9063bf4016dd0a3a123"
                tree = "61eb65af794dc839eb61dde009755179f58c2c90"
            else:
                tag_object = commit = "8864cdc896bbc2a9b6eb36b3218fc9ef57908d77"
                tree = "25b446994cd7956846e2d07e9958724d78c7ae3d"
            mode = "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS"
        elif sid == "SL-LLVM-22_1_8":
            terminal_host = "release-assets.githubusercontent.com"
            terminal_path = "/github-production-release-asset/75821432/b02c4600-de28-4c0d-b8b9-1f470bd76abe"
            redirects_value = [redirect(0, 302, "github.com", terminal_host, terminal_path)]
            objects.append(auth(1, "AUTH-LLVM-22_1_8-RELEASE-ASSET", "GITHUB_RELEASE_ASSET_ROW_V1", "https://api.github.com", "/repos/llvm/llvm-project/releases/340179026", 623, "0977a8b84dfce5099a3c77246cdec030dc2f94062233329fcf5bb8d1bd1fa833", "GITHUB_RELEASE_AUTHORITY", "", "GITHUB_RELEASE_ASSET_V1"))
            index_origin, index_path = "https://api.github.com", "/repos/llvm/llvm-project/releases/340179026"
            selected_size, selected_sha = 623, "0977a8b84dfce5099a3c77246cdec030dc2f94062233329fcf5bb8d1bd1fa833"
            vcs_repo, vcs_ref = "https://github.com/llvm/llvm-project.git", "refs/tags/llvmorg-22.1.8"
            tag_object, commit, tree = "e013073558445169e8732e25fa86e9913bfdd24e", "ca7933e47d3a3451d81e72ac174dcb5aa28b59d1", "1e4fdb95266974a0cbca9ec4c6f740488322f238"
            mode = "WEBPKI_PLUS_COUNCIL_SHA256_AND_ANNOTATED_TAG_RELEASE_ASSET_TREE"
        elif sid in pypi:
            index_origin, index_path, selected_size, selected_sha = pypi[sid]
            objects.append(auth(1, "AUTH-" + sid[3:] + "-SELECTED-ROW", "PYPI_SELECTED_ROW_V1", index_origin, index_path, selected_size, selected_sha, "PYPI_RELEASE_INDEX", "", "PYPI_SELECTED_ROW_V1"))
            mode = "WEBPKI_PLUS_COUNCIL_SHA256"
            if sid in ("SL-MARKUPSAFE-3_0_3", "SL-PACKAGING-26_2"):
                if sid == "SL-MARKUPSAFE-3_0_3":
                    provenance_path, provenance_size, provenance_sha = "/integrity/MarkupSafe/3.0.3/markupsafe-3.0.3.tar.gz/provenance", 9208, "826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9"
                    publisher = "PEP740_GITHUB|repository=pallets/markupsafe|workflow=publish.yaml|environment=publish|ref=refs/tags/3.0.3"
                else:
                    provenance_path, provenance_size, provenance_sha = "/integrity/packaging/26.2/packaging-26.2.tar.gz/provenance", 9601, "27fb8591c0c3459e6852a1fbc3314f92e652a6dfaf0b68751cfef0b4bbe19e38"
                    publisher = "PEP740_GITHUB|repository=pypa/packaging|workflow=publish.yml|environment=pypi|ref=refs/heads/main"
                # PEP 740 is signer-bearing: rebind source and selected-row identities with the publisher.
                objects = [
                    auth(0, sid, "SOURCE_ARCHIVE", origin, path, size, sha, "PYPI_RELEASE_AUTHORITY", publisher, "PEP_740_V1"),
                    auth(1, "AUTH-" + sid[3:] + "-SELECTED-ROW", "PYPI_SELECTED_ROW_V1", index_origin, index_path, selected_size, selected_sha, "PYPI_RELEASE_INDEX", publisher, "PYPI_SELECTED_ROW_V1"),
                    auth(2, "AUTH-" + sid[3:] + "-PROVENANCE", "PEP_740_PROVENANCE", "https://pypi.org", provenance_path, provenance_size, provenance_sha, "PYPI_PROVENANCE_AUTHORITY", publisher, "PEP_740_V1"),
                    auth(3, SIGSTORE_ROOT[0], SIGSTORE_ROOT[1], SIGSTORE_ROOT[2], SIGSTORE_ROOT[3], SIGSTORE_ROOT[4], SIGSTORE_ROOT[5], "PINNED_SIGSTORE_TRUST_ROOT", "SIGSTORE_TUF_TARGET_SHA256:" + SIGSTORE_ROOT[5], "SIGSTORE_TRUST_ROOT_V1"),
                ]
                mode = "PEP_740_DSSE_REKOR_FULCIO_CT_V1"
        rows.append(source_row(len(rows), sid, project, version, filename, origin, path, size, sha, mode, objects,
            redirects=redirects_value, terminal_host=terminal_host, terminal_path=terminal_path,
            index_origin=index_origin, index_path=index_path, selected_size=selected_size, selected_sha=selected_sha,
            vcs_repository=vcs_repo, vcs_ref=vcs_ref, tag_object=tag_object, commit=commit, tree=tree))


def derivation_rule(ordinal: int, kind: str, roots: list[str], parameters: list[str], maximum: int) -> dict:
    value = {
        "ordinal": ordinal, "kind": kind, "root_source_id_count": len(roots),
        "root_source_ids": roots, "parameter_count": len(parameters), "parameters": parameters,
        "maximum_output_rows": maximum, "direct_consumer_count": 2,
        "direct_consumers": ["V1-000A", "V1-000B"], "invalidation_descendant_count": 2,
        "invalidation_descendants": ["V1-000H", "V1-000"],
    }
    return bind("tetra.release.source-derivation-rule.v1", value, "row_id")


def build_plan(terminal_template: dict) -> dict:
    rows = build_literal_rows(terminal_template)
    roots = [rows[0]["source_id"], rows[1]["source_id"], rows[2]["source_id"]]
    root_packages = "bash,bc,binutils,bison,build-essential,bzip2,coreutils,diffutils,file,findutils,flex,g++,gawk,gcc,grep,gzip,libssl-dev,make,patch,perl,pkgconf,python3,qemu-system-x86,sed,tar,xz-utils"
    rules = [
        derivation_rule(0, "DEBIAN_SIGNED_DEPENDENCY_CLOSURE_V1", roots, [
            "binary_all_source_id=" + roots[0], "binary_amd64_source_id=" + roots[1],
            "sources_source_id=" + roots[2], "snapshot_origin=https://snapshot.debian.org",
            "snapshot_prefix=/archive/debian/20260715T000000Z", "root_packages=" + root_packages,
        ], 65535),
        derivation_rule(1, "LIVE_BOOTSTRAP_REACHABLE_SOURCE_CLOSURE_V1", [rows[3]["source_id"]], [
            "repository_source_id=" + rows[3]["source_id"], "manifest_path=steps/manifest",
            "steps_root=steps", "cut_step=gcc-10.5.0",
            "mirror_origin=https://live-bootstrap.stikonas.eu", "mirror_policy=EXACT_HTTPS_CONTENT_MIRROR_V1",
        ], 283),
        derivation_rule(2, "NORMALIZED_GIT_ARCHIVE_V1", [rows[4]["source_id"]], [
            "repository_source_id=" + rows[4]["source_id"], "tag_ref=refs/tags/glibc-2.43",
            "tag_object=5d3654a1b7dccb7959df975ab26868612dbcd24e",
            "tag_target=f762ccf84f122d1354f103a151cba8bde797d521",
            "commit=1c9988e52540c844928c6d93ff45305adc2c24a0", "commit_time_unix=1783990773",
            "tree=0fa358553eb3ed41bbebeea5ea153b53b63b75d3", "prefix=glibc-2.43-tetra/",
            "output_source_id=SL-GLIBC-2_43", "output_sha256=667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525",
            "project=glibc", "version=2.43",
        ], 1),
    ]
    value = {
        "schema": SCHEMA + "native-bootstrap-acquisition-plan.v1.schema.json",
        "decision_id": DECISION, "generation": 1,
        "literal_row_count": len(rows), "literal_rows": rows,
        "ordered_literal_rows_sha256": ordered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-literal-rows", rows),
        "derivation_rule_count": 3, "derivation_rules": rules,
        "ordered_derivation_rules_sha256": ordered("tetra.release.native-bootstrap-acquisition-plan.v1.ordered-derivation-rules", rules),
        "limits": limits(), "nonclaims": nonclaims(*STATIC_NONCLAIMS),
    }
    return bind("tetra.release.native-bootstrap-acquisition-plan.v1", value, "plan_id")


def build_patch_set(root: Path) -> dict:
    contracts = (
        "reject every dist, Cargo, Git, LLVM, and network acquisition and accept only the sealed vendored closure",
        "remap every source and build path, sort object and archive generation, and remove wall clock, hostname, random, locale, and host-path influence",
        "remove binary-stage0 acquisition and accept only sealed compiler and Cargo fds from the immediately preceding source-built stage",
    )
    positive = (
        ["PATCH1_APPLIES_RUST_1_97_1", "PATCH1_REJECTS_NETWORK_AND_NONVENDOR"],
        ["PATCH2_APPLIES_AFTER_PATCH1", "PATCH2_BINDS_REPRODUCIBLE_ENVIRONMENT"],
        ["PATCH3_APPLIES_AFTER_PATCH2", "PATCH3_REQUIRES_PREDECESSOR_FDS"],
    )
    negative = (
        ["PATCH1_REJECTS_DOWNLOAD_VARIABLE", "PATCH1_REJECTS_MISSING_VENDOR_FD"],
        ["PATCH2_REJECTS_HOST_PATH_OR_TIME_DRIFT", "PATCH2_REJECTS_PARALLEL_BUILD"],
        ["PATCH3_REJECTS_BINARY_STAGE0_PATH", "PATCH3_REJECTS_MISSING_OR_NONREGULAR_FD"],
    )
    rows = []
    for ordinal, relative in enumerate(PATCH_PATHS):
        raw = (root / relative).read_bytes()
        if not raw:
            raise ValueError("empty Rust bootstrap patch")
        value = {
            "ordinal": ordinal, "path": relative.as_posix(), "target_stage": "RUST_BOOTSTRAP",
            "bytes": len(raw), "sha256": digest(raw), "semantic_contract": contracts[ordinal],
            "positive_test_count": len(positive[ordinal]), "positive_tests": sorted(positive[ordinal]),
            "negative_test_count": len(negative[ordinal]), "negative_tests": sorted(negative[ordinal]),
        }
        rows.append(bind("tetra.release.native-patch-row.v1", value, "row_id"))
    value = {
        "schema": SCHEMA + "native-patch-set.v1.schema.json", "decision_id": PATCH_DECISION,
        "patch_count": 3, "patches": rows,
        "ordered_rows_sha256": ordered("tetra.release.native-patch-set.v1.ordered-rows", rows),
        "limits": limits(), "nonclaims": nonclaims(*STATIC_NONCLAIMS),
    }
    return bind("tetra.release.native-patch-set.v1", value, "patch_set_id")


def build_matrix() -> dict:
    cells = (
        ("P3-A-I-1", "A", "HOST_I", "QEMU", "RUN_1"),
        ("P3-A-I-2", "A", "HOST_I", "QEMU", "RUN_2"),
        ("P3-B-I-1", "B", "HOST_I", "QEMU", "RUN_1"),
        ("P3-B-I-2", "B", "HOST_I", "QEMU", "RUN_2"),
        ("P3-A-A-1", "A", "HOST_A", "BOCHS", "RUN_1"),
        ("P3-A-A-2", "A", "HOST_A", "BOCHS", "RUN_2"),
        ("P3-B-A-1", "B", "HOST_A", "BOCHS", "RUN_1"),
        ("P3-B-A-2", "B", "HOST_A", "BOCHS", "RUN_2"),
    )
    rows = []
    for ordinal, (alias, lineage, host, backend, run) in enumerate(cells):
        alias_bytes = alias.encode()
        cell_id = digest(b"tetra.release.phase-p-cell-id.v1\0" + struct.pack(">Q", len(alias_bytes)) + alias_bytes)
        value = {
            "ordinal": ordinal, "cell_id": cell_id, "lineage": lineage, "host": host,
            "ancestry_backend": backend, "backing_run": run,
            "backing_root": "reports/v1_0/provenance/native-toolchain-v14/phase-p/" + alias + "/backing-root",
            "host_profile": "V1_000H_ACCEPTED_" + host, "generation": 1,
        }
        rows.append(bind("tetra.release.phase-p-matrix-row.v3", value, "row_id"))
    value = {
        "schema": SCHEMA + "phase-p-matrix.v3.schema.json", "decision_id": DECISION,
        "row_count": 8, "rows": rows,
        "ordered_rows_sha256": ordered("tetra.release.phase-p-matrix.v3.ordered-rows", rows),
        "limits": limits(), "nonclaims": nonclaims(*STATIC_NONCLAIMS),
    }
    return bind("tetra.release.phase-p-matrix.v3", value, "matrix_id")


def environment() -> list[dict]:
    values = (("HOME", "/nonexistent"), ("LANG", "C"), ("LC_ALL", "C"), ("PATH", "/nonexistent"), ("TZ", "UTC"))
    return [bind("tetra.release.environment-row.v1", {"ordinal": i, "name": name, "value": value}, "row_id")
            for i, (name, value) in enumerate(values)]


def build_corpus(tree: dict, plan: dict, registry: dict) -> dict:
    if tree.get("entry_count") != 323914 or len(tree.get("rows", [])) != 323914:
        raise ValueError("Rust tree expectation must contain exactly 323,914 rows")
    expected = {row["path"]: row for row in tree["rows"]}
    paths = (
        "src/llvm-project/llvm/lib/CodeGen/SelectionDAG/DAGCombiner.cpp",
        "src/llvm-project/llvm/test/CodeGen/X86/select-of-load-poison.ll",
        "tests/ui/codegen/dont-miscompile-enums.rs",
        "tests/codegen-llvm/function-arguments.rs",
        "compiler/rustc_abi/src/lib.rs",
    )
    binding_sizes = (1216248, 747, 932, 10532, 87560)
    binding_digests = (
        "80a06b5396702d0c2f1ac111e1ba4ee2bf431684b19babc36f9c7aa6be6be4d5",
        "53b16339c1bb1a773939d9e3f32f1854a57ff5e8d71e537b557a358ea190aa2e",
        "2f3cb30ec6a69180a58749e8175a90e25925553d95c4e5b08ec07b4710589bf5",
        "56371dfb9c720318ef901ac7a7cc165f5e68bd1592c2fb36845f943fe14a7a52",
        "65132e18fd411d4b5aaa0e7db1711549f74612d2ef6006a4662981f1f219dbc0",
    )
    terminal = next(row for row in plan["literal_rows"] if row["source_id"] == "SL-RUST-1_97_1")
    static_tree = dict(tree)
    static_tree["source_row"] = terminal
    signature = terminal["authentication_objects"][1]
    archive = {
        "kind": "EXPECTED_SOURCE_ARCHIVE", "path": "rustc-1.97.1-src.tar.xz",
        "bytes": terminal["expected_size"], "sha256": terminal["sha256"],
        "producer": "native-toolchain-v14-static", "producer_sha256": digest(b"native-toolchain-v14-static"),
        "input_set_id": plan["plan_id"], "rust_signature": signature,
    }
    static_tree["archive_binding"] = bind("tetra.release.artifact-binding.v1", archive, "binding_id")
    static_tree["nonclaims"] = nonclaims("NO_SOURCE_CAPTURE", "NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_G0_BINDING", "STATIC_EXPECTATION_NOT_SOURCE_CAPTURE")
    static_tree["source_tree_id"] = identity("tetra.release.rust-extracted-tree.v1", static_tree, "source_tree_id")
    bindings = []
    for index, path in enumerate(paths):
        row = expected.get(path)
        if row is not None and (row["bytes"] != binding_sizes[index] or row["sha256"] != binding_digests[index]):
            raise ValueError("Rust repair binding differs from the terminal tree: " + path)
        value = {"path": path, "kind": "REGULAR_FILE", "mode": 420,
                 "bytes": binding_sizes[index], "sha256": binding_digests[index]}
        bindings.append(bind("tetra.release.source-file-binding.v1", value, "binding_id"))
    command_id = next(row["row_id"] for row in registry["rows"] if row["executable_id"] == "run-rust-compiler-repair-corpus")
    test_specs = (
        ("SOURCE_STRUCTURE", 0, ["tetra-repair-check", "--parse-dag-combiner", paths[0]], ["DAGCombiner poison-select repair is present", "LLVM terminal tree is dcc3606807c989700e0ac1cac18c31741bcd40d9"]),
        ("LLVM_RUN_PIPELINE", 1, ["llc", paths[1], "-mtriple=x86_64-unknown-linux-gnu", "-o", "-", "|", "FileCheck", paths[1]], ["embedded LLVM RUN pipeline passes with cell-built llc and FileCheck"]),
        ("STAGE2_STAGE3_EXECUTION", 2, ["rustc", paths[2], "-Copt-level=3", "-Ccodegen-units=1", "-Cdebuginfo=0", "-Cpanic=abort", "-Ctarget-cpu=x86-64-v2", "--edition=2024"], ["stage2 and stage3 both print exactly None followed by LF", "stdout SHA-256 is af5d8a21858f42808c9bcc17012b77bcc2fd6ab3b071dbd4a05f13f410470541"]),
        ("RUST_IR_SCALAR_RANGE", 3, ["tetra-repair-check", "--first-scalar-range", paths[3]], ["first scalar range is exactly [0,3)"]),
        ("RUST_ABI_BOOL_RANGE", 4, ["tetra-repair-check", "--bool-like-range", paths[4]], ["only the exact one-byte 0 through 1 bool-like range is excluded"]),
    )
    tests = []
    for ordinal, (kind, binding_index, argv, assertions) in enumerate(test_specs):
        stdout = ["None\n"] if ordinal == 2 else []
        value = {
            "ordinal": ordinal, "kind": kind, "source_binding": bindings[binding_index]["binding_id"],
            "producer": "run-rust-compiler-repair-corpus", "command_row_id": command_id,
            "argv": argv, "environment": environment(), "expected_exit": 0,
            "expected_stdout": stdout, "expected_stderr": [],
            "semantic_assertion_count": len(assertions), "semantic_assertions": assertions,
            "consumer_count": 2, "consumers": ["V1-000B", "V1-000"],
        }
        tests.append(bind("tetra.release.rust-repair-test-row.v1", value, "row_id"))
    value = {
        "schema": SCHEMA + "rust-repair-corpus.v1.schema.json", "source_tree": static_tree,
        "repair_commit_set": "8bab26f4f68e0e26f0bb7960be334d5b520ea452:9b8be8a0dc11bdbcad507329f1b3f24613824e17:eabe5e433d90c301e0c7bbfa701582e498a9ea0b:e641feae5ee2a3c393d78546fc056c60c9e623fa:979b2d35681d832e25e09ae839be320755d9cf42",
        "llvm_gitlink": "08c84e69a84d95936296dfcab0e38b34100725d5:1b143aeddeef5a56c2415bd63c50064e3fd0d3fc:dcc3606807c989700e0ac1cac18c31741bcd40d9:ba012c943433d0b2d6c430dc6f348ea98cbfb1b5",
        "file_binding_count": 5, "file_bindings": bindings,
        "test_row_count": 5, "test_rows": tests,
        "expected_output_set": "56_ATOMIC_CHECKS_8_CELLS_40_EXECUTION_RECEIPTS",
        "limits": limits("RUST_REPAIR_CORPUS_STATIC_V1", 268435456),
        "nonclaims": nonclaims(*STATIC_NONCLAIMS, "STATIC_EXPECTATION_NOT_SOURCE_CAPTURE"),
    }
    return bind("tetra.release.rust-repair-corpus.v1", value, "corpus_id")


def lane(ordinal: int, kind: str, members: list[str], contract: str, consumers: list[str]) -> dict:
    value = {"ordinal": ordinal, "lane_kind": kind, "source_member_count": len(members),
             "source_members": members, "output_contract": contract,
             "direct_consumer_count": len(consumers), "direct_consumers": consumers}
    return bind("tetra.release.native-recipe-lane-row.v2", value, "row_id")


def build_recipe(registry: dict, plan: dict, patch_set: dict) -> dict:
    lanes = [
        lane(0, "GO_RELEASE_TOOLS", ["SL-GO-1_26_5"], "source-built Go 1.26.5 release tools", ["V1-000"]),
        lane(1, "TETRA_NATIVE", ["SL-GCC-16_1", "SL-BINUTILS-2_46_1", "SL-GLIBC-2_43"], "repository-native emitter linker and ELF writer", ["V1-000"]),
        lane(2, "LINUX_TRACE_KERNEL_NATIVE", ["SL-LINUX-6_18_38", "SL-QEMU-11_0_2"], "V1-041T trace-kernel materialization", ["V1-041T"]),
        lane(3, "SURFACE_HOST_NATIVE", ["SL-MESA-26_1_4", "SL-LIBDRM-2_4_134", "SL-WAYLAND-1_25", "SL-WAYLAND-PROTOCOLS-1_49", "SL-VULKAN-LOADER-1_4_350_1", "SL-VULKAN-HEADERS-1_4_350_1", "SL-LLVM-22_1_8", "SL-MAKO-1_3_12", "SL-MARKUPSAFE-3_0_3", "SL-PYYAML-6_0_3", "SL-PACKAGING-26_2"], "frozen private glibc Wayland Vulkan Mesa ANV host lane", ["V1-050"]),
        lane(4, "ACTOR_BROKER_NATIVE", ["SL-RUST-1_97_1"], "no_std static PIE panic=abort allocator-free TLS-free broker lane", ["V1-069C", "V1-074"]),
    ]
    value = {
        "schema": SCHEMA + "native-bootstrap-recipe.v3.schema.json", "decision_id": DECISION,
        "generation": 1, "command_registry": registry, "acquisition_plan": plan,
        "patch_set": patch_set,
        "deterministic_environment": "LC_ALL=C LANG=C TZ=UTC HOME=/nonexistent PATH= jobs=1 SOURCE_DATE_EPOCH=1783990773",
        "phase_c": ["SEED_A_DEBIAN_SIGNED_CLOSURE", "SEED_B_LIVE_BOOTSTRAP_TO_GCC_10_5_0", "CONVERGE_GCC_16_1_BINUTILS_2_46_1_GLIBC_2_43"],
        "phase_p": ["P3-A-I-1", "P3-A-I-2", "P3-B-I-1", "P3-B-I-2", "P3-A-A-1", "P3-A-A-2", "P3-B-A-1", "P3-B-A-2"],
        "rust_chain": "mrustc-0.12.0 -> 1.90.0 -> 1.91.1 -> 1.92.0 -> 1.93.1 -> 1.94.1 -> 1.95.0 -> 1.96.0 -> 1.97.1",
        "go_chain": ["1.4-maintained-20260507", "1.17.13", "1.20.14", "1.22.12", "1.24.6", "1.26.5"],
        "command_row_count": 0, "command_rows": [], "test_row_count": 0, "test_rows": [],
        "lane_row_count": len(lanes), "lane_rows": lanes,
        "limits": limits(), "nonclaims": nonclaims(*STATIC_NONCLAIMS),
    }
    return bind("tetra.release.native-bootstrap-recipe.v3", value, "recipe_id")


def read_tree(root: Path, explicit: Path | None) -> dict:
    if explicit is not None:
        value = json.loads(explicit.read_bytes())
    elif (root / CORPUS_PATH).exists():
        value = json.loads((root / CORPUS_PATH).read_bytes())["source_tree"]
    else:
        raise ValueError("--rust-tree-manifest is required for the first render")
    return value


def render(root: Path, tree_path: Path | None) -> dict[Path, bytes]:
    registry = json.loads((root / REGISTRY_PATH).read_bytes())
    tree = read_tree(root, tree_path)
    terminal_template = tree["source_row"]
    plan = build_plan(terminal_template)
    patch_set = build_patch_set(root)
    matrix = build_matrix()
    corpus = build_corpus(tree, plan, registry)
    recipe = build_recipe(registry, plan, patch_set)
    return {
        PLAN_PATH: canonical(plan), PATCH_SET_PATH: canonical(patch_set),
        MATRIX_PATH: canonical(matrix), CORPUS_PATH: canonical(corpus),
        RECIPE_PATH: canonical(recipe),
    }


def write_outputs(root: Path, outputs: dict[Path, bytes], check: bool) -> None:
    stale = []
    for relative, raw in outputs.items():
        target = root / relative
        if check:
            if not target.exists() or target.read_bytes() != raw:
                stale.append(relative.as_posix())
        else:
            target.parent.mkdir(parents=True, exist_ok=True)
            temporary = target.with_name(target.name + ".tmp")
            temporary.write_bytes(raw)
            os.replace(temporary, target)
    if stale:
        raise SystemExit("stale Native V14 static outputs: " + ", ".join(stale))


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path.cwd())
    parser.add_argument("--rust-tree-manifest", type=Path)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    root = args.root.resolve()
    outputs = render(root, args.rust_tree_manifest)
    write_outputs(root, outputs, args.check)
    for relative, raw in outputs.items():
        print(relative.as_posix(), len(raw), digest(raw))
    return 0


if __name__ == "__main__":
    sys.exit(main())
