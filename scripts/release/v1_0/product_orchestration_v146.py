#!/usr/bin/env python3
"""Render V146 with the Native V38 second exact Wayland redirect authority."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V146 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V145_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v145.py"
V145_POINTER = "docs/contracts/release/v1-authority-manifest.v145.json"
V145_POINTER_SHA256 = "b1b44f373ad7a042a79f00391e00985442c459672fb4049b81af3fd85778c792"
V145_SOURCE_COMMIT = "ed209edb5bb14f57a6c0698663bd806be4554e7c"
V138_FAILURE_AUTHORITY_SHA256 = "c896906e02f26d44957eb76b0e2db7943a0228f15047fbad06e0fe9ee11f6a15"
V138_FAILURE_SOURCE_COMMIT = "af1985b54de06a777b7c7361119ea0208b104267"
V139_FAILURE_AUTHORITY_SHA256 = "ff5d1fbcb6c003ef073101369259090bc908cb9755cab3daf3cfbbcef9ffc324"
V139_FAILURE_SOURCE_COMMIT = "4ce7693b791abcac2a291bc5e2f8904a5f9543cb"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_wayland_second_exact_redirect_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v38.md"
NATIVE_AUTHORITY_SHA256 = "8aa8829df9b967a16b8dd758a56588a27dd34a85b3ed89bcb953f33f37c05474"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
V118_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v16/failed-attempts/HOST_I-ATTEMPT-453023ed_failure.json"
V119_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v16/failed-attempts/HOST_I-V119-ed42baee-failure.json"
V120_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V120-4d43d1de-failure.json"
V121_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V121-54976a0f-failure.json"
V122_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v20/failed-attempts/HOST_I-V122-1779bb04-failure.json"
V123_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v21/failed-attempts/HOST_I-V123-3cc995ff-failure.json"
V124_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v22/failed-attempts/HOST_I-V124-d238272b-failure.json"
V125_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v23/failed-attempts/HOST_I-V125-89af4015-failure.json"
V126_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v24/failed-attempts/HOST_I-V126-0c2680c0-failure.json"
V127_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v25/failed-attempts/HOST_I-V127-43ba99b4-failure.json"
V128_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v26/failed-attempts/HOST_I-V128-353db23f-failure.json"
V129_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v27/failed-attempts/HOST_I-V129-5cbf8cee-failure.json"
V130_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v28/failed-attempts/HOST_I-V130-33620805-failure.json"
V131_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v29/failed-attempts/HOST_I-V131-4ad8699e-failure.json"
V132_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v30/failed-attempts/HOST_I-V132-7bc06bf1-failure.json"
V133_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v31/failed-attempts/HOST_I-V133-7bfa0c8c-failure.json"
V134_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V134-0402ad3f-failure.json"
V135_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V135-0402ad3f-failure.json"
V137_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V137-69c6ed4c-failure.json"
V138_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V138-69c6ed4c-failure.json"
V139_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v33/failed-attempts/HOST_I-V139-c935dc61-failure.json"
V140_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v33/failed-attempts/HOST_I-V140-799d828f-failure.json"
V145_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v37/failed-attempts/HOST_I-V145-ed7ba2d1-failure.json"
REDIRECT_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v18/diagnostics/debian-snapshot-redirects.v1.json"
GLIBC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v21/diagnostics/glibc-smart-http-mirror-v124.v1.json"
GNU_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v23/diagnostics/gnu-keyring-mutation-v126.v1.json"
GCC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v24/diagnostics/gcc-sha1-signature-v127.v1.json"
AUTHORITY_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v25/diagnostics/gnu-keyring-target-selection-v128.v1.json"
BINUTILS_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v26/diagnostics/binutils-primary-subkey-v129.v1.json"
CERTIFY_ONLY_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v27/diagnostics/binutils-certify-only-primary-v130.v1.json"
EXPIRED_PRIMARY_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v28/diagnostics/gnu-expired-primary-v131.v1.json"
HTTP_TERMINAL_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v29/diagnostics/http-terminal-identity-v132.v1.json"
HTTP_USER_AGENT_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v30/diagnostics/http-user-agent-v133.v1.json"
MRUSTC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v31/diagnostics/mrustc-vcs-identity-v134.v1.json"
NETWORK_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v32/diagnostics/network-read-timeout-v135.v1.json"
OPENPGP_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v32/diagnostics/"
    "openpgp-signed-payload-size-v136.v1.json"
)
TCP_CONNECT_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v32/diagnostics/"
    "tcp-connect-timeout-v138.v1.json"
)
GNU_MIRROR_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v32/diagnostics/"
    "gnu-mirror-recovery-v139.v1.json"
)
RUST_MANIFEST_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v33/diagnostics/"
    "rust-signed-channel-manifest-size-v140.v1.json"
)
SECONDARY_GNU_MIRROR_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v33/diagnostics/"
    "gnu-secondary-mirror-recovery-v141.v1.json"
)
WEBPKI_DUAL_UPSTREAM_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v34/diagnostics/"
    "webpki-dual-upstream-commit-profile-v142.v1.json"
)
WAYLAND_REDIRECT_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v37/diagnostics/"
    "wayland-second-exact-redirect-v146.v1.json"
)
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v38/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v38/source-amd"
PREDECESSOR_INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v37/source-intel"
PREDECESSOR_AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v37/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v24.json"
RECIPE_SHA256 = "892e410ae7981357801d771351f85a135915de3d6401e2dfcd47a82192fb73a8"
RECIPE_ID = "54597967857b7c36f517bdd03d5d84466c4e3807ad3840edef9f8a2047bfa608"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v23.json"
REGISTRY_SHA256 = "627847ed171603f50ecab4a1f10e2ac2b9ed8b4dd5fc18716c516601ded1225c"
REGISTRY_ID = "43b1282129d3ba157dd4fe076e658275327d550403a2969a62b03795dc7f4bcb"
DESTINATION_SET_SHA256 = "da1a88fb866013e00a3999550ff4cdb9549ab36b7b15de0ff60f7d8544a14e36"
SOURCE_CAPTURE_USER_AGENT = "Tetra-Native-Source-Capture/1.0"
GNU_KEYRING_BYTES = 3687794
GNU_KEYRING_SHA256 = "b136fbe57ade4ee5270ca66c402cae7b50349fd07646b5b3de7962d58d4df608"
GCC_SOURCE_ID = "SL-GCC-16_1"
GCC_AUTHENTICATION_MODE = "OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1"
GCC_ARCHIVE_BYTES = 102456900
GCC_ARCHIVE_SHA256 = "50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79"
GCC_SIGNATURE_BYTES = 543
GCC_SIGNATURE_SHA256 = "33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246"
GCC_SIGNER_FINGERPRINT = "D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62"
BINUTILS_SOURCE_ID = "SL-BINUTILS-2_46_1"
BINUTILS_AUTHENTICATION_MODE = "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1"
BINUTILS_ARCHIVE_BYTES = 28636456
BINUTILS_ARCHIVE_SHA256 = "e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4"
BINUTILS_SIGNATURE_BYTES = 395
BINUTILS_SIGNATURE_SHA256 = "43d12006876d390ea1644cfecfad56fc71871b884dcc4826a0af1a101f677d30"
BINUTILS_PRIMARY_FINGERPRINT = "5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2"
BINUTILS_SIGNING_SUBKEY_FINGERPRINT = "25A6BB88DD9B764C6B5541C2738409F520DF9190"
BINUTILS_ISSUER_KEY_ID = "738409F520DF9190"
BINUTILS_SIGNATURE_CREATION_TIME = 1780958567
GNU_EXPIRED_PRIMARY_AUTHENTICATION_MODE = "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1"
GMP_SOURCE_ID = "SL-GMP-6_3"
GMP_ARCHIVE_BYTES = 2094196
GMP_ARCHIVE_SHA256 = "a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898"
GMP_SIGNATURE_BYTES = 374
GMP_SIGNATURE_SHA256 = "94def8c1a731854de684689126046ec93589147abd4cd0025f12d741d323aa82"
GMP_PRIMARY_FINGERPRINT = "343C2FF0FBEE5EC2EDBEF399F3599FF828C67298"
GMP_ISSUER_KEY_ID = "F3599FF828C67298"
GMP_SIGNATURE_CREATION_TIME = 1690719513
MPC_SOURCE_ID = "SL-MPC-1_3_1"
MPC_ARCHIVE_BYTES = 773573
MPC_ARCHIVE_SHA256 = "ab642492f5cf882b74aa0cb730cd410a81edcdbec895183ce930e706c1c759b8"
MPC_SIGNATURE_BYTES = 119
MPC_SIGNATURE_SHA256 = "1e34f97870c82ba4ba3e96e3f134906e3d1a43b88ed52061bf1b44f3b6ed1991"
MPC_PRIMARY_FINGERPRINT = "AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3"
MPC_ISSUER_KEY_ID = "F7D5C9BF765C61E3"
MPC_SIGNATURE_CREATION_TIME = 1671098382
CONSUMED_ATTEMPT_IDS = [
    "HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e",
    "HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809",
    "HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f",
    "HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb",
    "HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9",
    "HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33",
    "HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f",
    "HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1",
    "HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24",
    "HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d",
    "HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301",
    "HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b",
    "HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb",
    "HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d",
    "HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61",
    "HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916",
    "HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029",
    "HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83",
    "HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f",
    "HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95",
    "HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3",
    "HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac",
    "HOST_I-V140-ATTEMPT-94b29684-c112-4ce3-8cd8-99b4d4b4bafd",
    "HOST_I-V141-ATTEMPT-594f16d2-3772-4b5e-8b9e-d1983367f161",
    "HOST_I-V142-ATTEMPT-2bfb5f92-a695-4df7-b65b-3f9804cb1ace",
    "HOST_I-V143-ATTEMPT-9b19acc2-51b5-4d5f-a42a-797ad5a45d5f",
    "HOST_I-V144-ATTEMPT-fa62bb1a-b56e-4da7-bff5-85f35792b7d4",
    "HOST_I-V145-ATTEMPT-069bd9b9-7aac-4042-8955-f4a81ff612df",
]
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
TASK_ID = "V1-000A"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v146"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v146"


def _load_v145_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v145_for_v146", V145_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V145 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V145 = _load_v145_module()
_BASE = _V145._BASE
_PHASE_PROJECTION = _V145._PHASE_PROJECTION
_DESCENDANTS = _V145._DESCENDANTS
V145_OUTPUT_ORDER = _V145.OUTPUT_ORDER
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v146.json",
    "docs/contracts/release/v1-roadmap-task-io.v146.json",
    "docs/contracts/release/v1-external-capabilities.v142.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v142.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v146.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v146.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v147.json",
    "docs/contracts/release/v1-roadmap-coverage.v146.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v142.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v146.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v142.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v141.json",
    "docs/plans/2026-08-28-tetra-v1-product-orchestration-v146-"
    "native-source-capture-wayland-second-exact-redirect-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v146.json",
    "docs/contracts/release/v1-authority-manifest.v146.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V145_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v145_native_source_capture_wayland_exact_redirect_"
    "authority_successor_test.py"
)
V146_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v146_native_source_capture_wayland_second_exact_redirect_"
    "authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted((
    V145_POINTER,
    "scripts/release/v1_0/product_orchestration_v145.py",
    "scripts/release/v1_0/validate-v1-roadmap-v145.py",
    V145_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v146.py",
    "scripts/release/v1_0/validate-v1-roadmap-v146.py",
    V146_TEST_PATH,
    SUCCESSOR_PATH,
    "docs/architecture/native_source_capture_http_user_agent_authority_successor_v1.md",
    "docs/architecture/native_source_capture_http_terminal_identity_diagnostic_authority_successor_v1.md",
    "docs/architecture/native_source_capture_primary_authority_subkey_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_openpgp_authority_scope_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_gcc_legacy_signature_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_gnu_keyring_identity_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_smart_http_response_drain_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_complete_glibc_mirror_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_glibc_mirror_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_live_bootstrap_identity_repair_authority_successor_v1.md",
    "docs/architecture/native_toolchain_capsule_v2.md",
    "docs/architecture/native_toolchain_capsule_v17.md",
    "docs/architecture/native_toolchain_capsule_v18.md",
    "docs/architecture/native_toolchain_capsule_v19.md",
    "docs/architecture/native_toolchain_capsule_v20.md",
    "docs/architecture/native_toolchain_capsule_v21.md",
    "docs/architecture/native_toolchain_capsule_v22.md",
    "docs/architecture/native_toolchain_capsule_v23.md",
    "docs/architecture/native_toolchain_capsule_v24.md",
    "docs/architecture/native_toolchain_capsule_v25.md",
    "docs/architecture/native_toolchain_capsule_v26.md",
    "docs/architecture/native_toolchain_capsule_v27.md",
    "docs/architecture/native_toolchain_capsule_v28.md",
    "docs/architecture/native_toolchain_capsule_v29.md",
    "docs/architecture/native_toolchain_capsule_v30.md",
    "docs/architecture/native_toolchain_capsule_v31.md",
    NATIVE_AUTHORITY_PATH,
    "docs/architecture/native_toolchain_capsule_v9.md",
    "docs/architecture/native_toolchain_capsule_v13.md",
    "docs/architecture/native_toolchain_capsule_v16.md",
    "docs/contracts/release/external-capability-receipt.v1.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v5.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v6.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v7.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v8.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v9.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v10.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v11.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v12.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v13.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v14.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v15.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v16.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v17.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v18.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v19.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v20.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v21.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v22.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v23.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v24.schema.json",
    "docs/contracts/release/native-command-source-registry.v4.schema.json",
    "docs/contracts/release/native-command-source-registry.v5.schema.json",
    "docs/contracts/release/native-command-source-registry.v6.schema.json",
    "docs/contracts/release/native-command-source-registry.v7.schema.json",
    "docs/contracts/release/native-command-source-registry.v8.schema.json",
    "docs/contracts/release/native-command-source-registry.v9.schema.json",
    "docs/contracts/release/native-command-source-registry.v10.schema.json",
    "docs/contracts/release/native-command-source-registry.v11.schema.json",
    "docs/contracts/release/native-command-source-registry.v12.schema.json",
    "docs/contracts/release/native-command-source-registry.v13.schema.json",
    "docs/contracts/release/native-command-source-registry.v14.schema.json",
    "docs/contracts/release/native-command-source-registry.v15.schema.json",
    "docs/contracts/release/native-command-source-registry.v16.schema.json",
    "docs/contracts/release/native-command-source-registry.v17.schema.json",
    "docs/contracts/release/native-command-source-registry.v18.schema.json",
    "docs/contracts/release/native-command-source-registry.v19.schema.json",
    "docs/contracts/release/native-command-source-registry.v20.schema.json",
    "docs/contracts/release/native-command-source-registry.v21.schema.json",
    "docs/contracts/release/native-command-source-registry.v22.schema.json",
    "docs/contracts/release/native-command-source-registry.v23.schema.json",
    "docs/release/v1_0/native-bootstrap-recipe.v5.json",
    "docs/release/v1_0/native-bootstrap-recipe.v6.json",
    "docs/release/v1_0/native-bootstrap-recipe.v7.json",
    "docs/release/v1_0/native-bootstrap-recipe.v8.json",
    "docs/release/v1_0/native-bootstrap-recipe.v9.json",
    "docs/release/v1_0/native-bootstrap-recipe.v10.json",
    "docs/release/v1_0/native-bootstrap-recipe.v11.json",
    "docs/release/v1_0/native-bootstrap-recipe.v12.json",
    "docs/release/v1_0/native-bootstrap-recipe.v13.json",
    "docs/release/v1_0/native-bootstrap-recipe.v14.json",
    "docs/release/v1_0/native-bootstrap-recipe.v15.json",
    "docs/release/v1_0/native-bootstrap-recipe.v16.json",
    "docs/release/v1_0/native-bootstrap-recipe.v17.json",
    "docs/release/v1_0/native-bootstrap-recipe.v18.json",
    "docs/release/v1_0/native-bootstrap-recipe.v19.json",
    "docs/release/v1_0/native-bootstrap-recipe.v20.json",
    "docs/release/v1_0/native-bootstrap-recipe.v21.json",
    "docs/release/v1_0/native-bootstrap-recipe.v22.json",
    "docs/release/v1_0/native-bootstrap-recipe.v23.json",
    "docs/release/v1_0/native-command-source-registry.v4.json",
    "docs/release/v1_0/native-command-source-registry.v5.json",
    "docs/release/v1_0/native-command-source-registry.v6.json",
    "docs/release/v1_0/native-command-source-registry.v7.json",
    "docs/release/v1_0/native-command-source-registry.v8.json",
    "docs/release/v1_0/native-command-source-registry.v9.json",
    "docs/release/v1_0/native-command-source-registry.v10.json",
    "docs/release/v1_0/native-command-source-registry.v11.json",
    "docs/release/v1_0/native-command-source-registry.v12.json",
    "docs/release/v1_0/native-command-source-registry.v13.json",
    "docs/release/v1_0/native-command-source-registry.v14.json",
    "docs/release/v1_0/native-command-source-registry.v15.json",
    "docs/release/v1_0/native-command-source-registry.v16.json",
    "docs/release/v1_0/native-command-source-registry.v17.json",
    "docs/release/v1_0/native-command-source-registry.v18.json",
    "docs/release/v1_0/native-command-source-registry.v19.json",
    "docs/release/v1_0/native-command-source-registry.v20.json",
    "docs/release/v1_0/native-command-source-registry.v21.json",
    "docs/release/v1_0/native-command-source-registry.v22.json",
    RECIPE_PATH,
    REGISTRY_PATH,
    "scripts/release/v1_0/native_toolchain_v18_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v20_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v21_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v22_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v23_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v24_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v25_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v26_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v27_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v28_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v29_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v30_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v31_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v32_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v33_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v34_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v35_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v36_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v37_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v38_source_capture.py",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/scriptstest/release_v10/native_toolchain_v18_source_capture_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v19_source_stage_role_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v20_live_bootstrap_identity_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v21_glibc_mirror_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v22_glibc_complete_mirror_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v23_response_drain_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v24_gnu_keyring_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v25_gcc_legacy_signature_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v26_openpgp_authority_scope_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v27_primary_authority_subkey_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v28_certify_only_primary_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v29_gnu_expired_primary_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v30_http_terminal_diagnostic_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v31_http_user_agent_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v32_mrustc_vcs_identity_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v33_gnu_mirror_recovery_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v34_secondary_gnu_mirror_recovery_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v35_go_download_redirect_authority_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v36_unlisted_redirect_diagnostic_authority_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v37_wayland_exact_redirect_authority_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v38_wayland_second_exact_redirect_authority_successor_test.py",
    "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    "tools/cmd/capture-native-bootstrap-sources/main.go",
    "tools/cmd/capture-native-bootstrap-sources/main_test.go",
    "tools/cmd/capture-native-bootstrap-sources/derivation_test.go",
    "tools/cmd/capture-native-bootstrap-sources/gitcapture.go",
    "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go",
    "tools/cmd/verify-native-bootstrap-capture/main.go",
    "tools/cmd/verify-native-bootstrap-capture/main_test.go",
    RUNNER_PATH,
    RUNNER_TEST_PATH,
    V118_FAILURE_PATH,
    V119_FAILURE_PATH,
    V120_FAILURE_PATH,
    V121_FAILURE_PATH,
    V122_FAILURE_PATH,
    V123_FAILURE_PATH,
    V124_FAILURE_PATH,
    V125_FAILURE_PATH,
    V126_FAILURE_PATH,
    V127_FAILURE_PATH,
    V128_FAILURE_PATH,
    V129_FAILURE_PATH,
    V130_FAILURE_PATH,
    V131_FAILURE_PATH,
    V132_FAILURE_PATH,
    V133_FAILURE_PATH,
    V134_FAILURE_PATH,
    V135_FAILURE_PATH,
    V137_FAILURE_PATH,
    V138_FAILURE_PATH,
    V139_FAILURE_PATH,
    V140_FAILURE_PATH,
    V145_FAILURE_PATH,
    REDIRECT_DIAGNOSTIC_PATH,
    GLIBC_DIAGNOSTIC_PATH,
    GNU_DIAGNOSTIC_PATH,
    GCC_DIAGNOSTIC_PATH,
    AUTHORITY_DIAGNOSTIC_PATH,
    BINUTILS_DIAGNOSTIC_PATH,
    CERTIFY_ONLY_DIAGNOSTIC_PATH,
    EXPIRED_PRIMARY_DIAGNOSTIC_PATH,
    HTTP_TERMINAL_DIAGNOSTIC_PATH,
    HTTP_USER_AGENT_DIAGNOSTIC_PATH,
    MRUSTC_DIAGNOSTIC_PATH,
    NETWORK_DIAGNOSTIC_PATH,
    OPENPGP_DIAGNOSTIC_PATH,
    TCP_CONNECT_DIAGNOSTIC_PATH,
    GNU_MIRROR_DIAGNOSTIC_PATH,
    RUST_MANIFEST_DIAGNOSTIC_PATH,
    SECONDARY_GNU_MIRROR_DIAGNOSTIC_PATH,
    WEBPKI_DUAL_UPSTREAM_DIAGNOSTIC_PATH,
    WAYLAND_REDIRECT_DIAGNOSTIC_PATH,
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
)))
SOURCE_PATHS = tuple(sorted(set((*SOURCE_PATHS, *_V145.SOURCE_PATHS))))
_PATH_REPLACEMENTS = dict(zip(V145_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

OLD_TDD_0 = [
    "go", "test", "-buildvcs=false", "./tools/cmd/capture-native-bootstrap-sources",
    "./tools/cmd/verify-native-bootstrap-capture", "./tools/cmd/run-native-bootstrap-source-capture",
    "./tools/internal/nativebootstrapverify", "-count=1",
]
TDD_0 = [
    "go", "test", "-buildvcs=false", "./tools/cmd/capture-native-bootstrap-sources",
    "./tools/cmd/verify-native-bootstrap-capture", "./tools/cmd/run-native-bootstrap-source-capture",
    "./tools/internal/nativebootstrapcontract", "./tools/internal/nativebootstrapverify", "-count=1",
]
OLD_TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_I", "--capability-receipt",
    "${TETRA_INTEL_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", PREDECESSOR_INTEL_OUTPUT,
]
TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_I", "--capability-receipt",
    "${TETRA_INTEL_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", INTEL_OUTPUT,
]
OLD_TDD_2 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_A", "--capability-receipt",
    "${TETRA_AMD_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", PREDECESSOR_AMD_OUTPUT,
]
TDD_2 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_A", "--capability-receipt",
    "${TETRA_AMD_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", AMD_OUTPUT,
]
OLD_TDD_3 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "verify-pair", "--intel-root", PREDECESSOR_INTEL_OUTPUT,
    "--amd-root", PREDECESSOR_AMD_OUTPUT,
]
TDD_3 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "verify-pair", "--intel-root", INTEL_OUTPUT,
    "--amd-root", AMD_OUTPUT,
]
OLD_FOCUSED = [
    "go test -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources ./tools/cmd/verify-native-bootstrap-capture ./tools/cmd/run-native-bootstrap-source-capture ./tools/internal/nativebootstrapverify -count=1",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_I --capability-receipt <intel-receipt> --keyring <debian-keyring> --output-root {PREDECESSOR_INTEL_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_A --capability-receipt <amd-receipt> --keyring <debian-keyring> --output-root {PREDECESSOR_AMD_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture verify-pair --intel-root {PREDECESSOR_INTEL_OUTPUT} --amd-root {PREDECESSOR_AMD_OUTPUT}",
]
FOCUSED = [
    "go test -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources ./tools/cmd/verify-native-bootstrap-capture ./tools/cmd/run-native-bootstrap-source-capture ./tools/internal/nativebootstrapcontract ./tools/internal/nativebootstrapverify -count=1",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_I --capability-receipt <intel-receipt> --keyring <debian-keyring> --output-root {INTEL_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_A --capability-receipt <amd-receipt> --keyring <debian-keyring> --output-root {AMD_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture verify-pair --intel-root {INTEL_OUTPUT} --amd-root {AMD_OUTPUT}",
]

REPAIR_ROWS_SHA256 = "e4bcd2f9617a0a235a7eea5c640dd33f07a40111a394a6861be1227228170144"
SOURCE_PATH_SET_SHA256 = "fbb4c1360477c702d1f051856e45727ae454cc64ea55a82649e9dc73ef3f250e"
JOURNAL = ".product-orchestration-v146-transaction.json"
_V145_PREDECESSOR_GENERATION_CACHE: dict[str, Any] | None = None
_V145_PREDECESSOR_GENERATION_ROOT: Path | None = None
_V146_GENERATION_CACHE: dict[str, Any] | None = None
_V146_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V145._json_bytes(value, canonical=canonical)


def _matches_output(path: Path, expected: bytes) -> bool:
    return path.is_file() and path.read_bytes() == expected


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode()).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = (
        (TASK_ID, "acquisition_identity", "V37_RECIPE_V23_WAYLAND_ONE_REDIRECT", "V38_TWO_EXACT_WAYLAND_REDIRECTS"),
        (TASK_ID, "capture_acceptance", "SECOND_WAYLAND_REDIRECT_FAIL_CLOSED", "EXACT_SECOND_STATUS_HOST_PATH_TUPLE_ONLY"),
        (TASK_ID, "capture_diagnostic", "SANITIZED_SOURCE_AND_DESTINATION_TUPLE", "UNCHANGED"),
        (TASK_ID, "failed_attempt_receipt", "TWENTY_SEVEN_CONSUMED", "TWENTY_EIGHT_CONSUMED_AND_FORBIDDEN"),
        (TASK_ID, "latest_capture_failure_class", "SOURCE_SIGNATURE_INVALID", "UNCHANGED"),
        (TASK_ID, "latest_failure_analysis", "WAYLAND_SECOND_EXACT_REDIRECT_TUPLE_OBSERVED", "EXACT_RECIPE_SUCCESSOR"),
        (TASK_ID, "latest_failure_source_identity", "SL_WAYLAND_1_25_OBSERVED", "UNCHANGED"),
        (TASK_ID, "redirect_tuple", "V145_EXACT_SECOND_302_OBJECT_STORAGE_PATH_OBSERVED", "V38_EXACT_SECOND_TUPLE_BOUND"),
        (TASK_ID, "output_roots", "NATIVE_TOOLCHAIN_V37", "NATIVE_TOOLCHAIN_V38"),
        (TASK_ID, "pair_verifier_authority", "V37_ACTIVE_V36_HISTORICAL", "V38_ACTIVE_V37_HISTORICAL"),
        (TASK_ID, "recipe_registry_destination", "V37_RECIPE_V23_REGISTRY_V22", "V38_RECIPE_V24_REGISTRY_V23"),
        (TASK_ID, "recovery_authority", "V145_RECEIPT_CONSUMED", "V146_SECOND_EXACT_REDIRECT_REPAIR_NO_CURRENT_TASK_CAPTURE"),
        (TASK_ID, "transport_policy", "DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "UNCHANGED"),
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    return hashlib.sha256("".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v146-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode()); digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V146 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if not path or "\\" in path or pure.is_absolute() or ".." in pure.parts or str(pure) != path or not (root / path).is_file():
            raise ValidationFailure(f"V146 source path is invalid: {path}")


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-wayland-second-exact-redirect-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-WAYLAND-SECOND-EXACT-REDIRECT-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR", "owner=V1-100",
        f"predecessor_manifest={V145_POINTER}", f"predecessor_sha256={V145_POINTER_SHA256}",
        f"predecessor_source_commit={V145_SOURCE_COMMIT}", f"root_phase={SOURCE_PHASE_ID}",
        f"next_ready_phase={NEXT_READY_PHASE}", "readiness=WAITING_EXTERNAL_CAPABILITY",
        f"capability={CAPABILITY_ID}", "site_count=2", "site_profiles=HOST_I,HOST_A",
        "capture_argv_profile=FD_3_4_5_TO_6_7_8", "verify_argv_profile=FD_3_THROUGH_11",
        "network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "fixture_receipts=FORBIDDEN",
        "input_descriptor_access=SEALED_READ_ONLY_REOPEN", "output_descriptor_access=NEW_WRITE_ONLY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt=ed7ba2d165e2a603ced675f3cc1a33fc41e0fc262dbcf97ecafe67021e755898",
        "latest_failed_attempt_capture_class=SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis=WAYLAND_SECOND_EXACT_REDIRECT_TUPLE_OBSERVED",
        "latest_failed_attempt_source_id=SL-WAYLAND-1_25_OBSERVED",
        "latest_failed_attempt_network=SECOND_EXACT_WAYLAND_302_REDIRECT_OBSERVED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_response_set=EMPTY", "latest_failed_attempt_cas=EMPTY",
        f"latest_failed_attempt_evidence={V145_FAILURE_PATH}",
        "latest_failed_attempt_evidence_sha256=72f1872f5c7d6a572de00ea3f128a7be9c9e553d9065e4a09aaeba90fe58f910",
        "latest_failed_attempt_run_log_sha256=9dfd8d0061d6af4d02b162cd732b5cbac2e110b77f96c9bd305a0fa305abf28b",
        "latest_failed_attempt_source_archive_identity=NOT_DOWNLOADED",
        "latest_failed_attempt_source_ordinal=38_OBSERVED",
        "latest_failed_attempt_redirect_status=302",
        "latest_failed_attempt_redirect_source=gitlab.freedesktop.org/-/project/121/uploads/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz",
        "latest_failed_attempt_redirect_destination=fsn1.your-objectstorage.com/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz",
        "latest_failed_attempt_exit_evidence=FAILURE_RECEIPT_AND_STATUS_AND_TIMESTAMP_FILES",
        f"native_authority={NATIVE_AUTHORITY_PATH}", f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        "native_authority_change=V38_BIND_SECOND_EXACT_WAYLAND_ARCHIVE_REDIRECT",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V146_AUTHORITY_AND_FRESH_EXTERNAL_RECEIPT_REQUIRED",
        "distinct_lease_attempt_independence_domains=REQUIRED",
        f"recipe={RECIPE_PATH}", f"recipe_sha256={RECIPE_SHA256}", f"recipe_id={RECIPE_ID}",
        f"command_registry={REGISTRY_PATH}", f"command_registry_sha256={REGISTRY_SHA256}",
        f"command_registry_id={REGISTRY_ID}", f"destination_set_sha256={DESTINATION_SET_SHA256}",
        f"repair_diagnostic={WAYLAND_REDIRECT_DIAGNOSTIC_PATH}",
        "repair_diagnostic_sha256=160c9e66858e0df5f42272f75414567495a4609d9a936cc9e4a087d7365ffbcf",
        "repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY",
        "acquisition_identity_change=ONE_ADDITIONAL_EXACT_SL_WAYLAND_1_25_REDIRECT_TUPLE",
        "capture_acceptance_change=EXACT_SECOND_STATUS_SOURCE_HOST_DESTINATION_HOST_PATH_ONLY",
        "capture_diagnostic_change=NONE_KEEP_SANITIZED_UNLISTED_REDIRECT_CONTEXT",
        "capture_producer_change=ACTIVE_V38_AUTHORITY_ONLY",
        "capture_producer_sha256=b755b9a41136a5fbb8a8e58cebd3cec704d1326ea6942968d9dec3412ee0d6d6",
        "transport_policy_change=NONE",
        "mrustc_peeled_commit=2d14b09a7e75166bec4413f48f61e3b3cd4de8ca",
        "mrustc_tree=7a2135bf0768053832312e17c2568005f61d9dec",
        "pair_verifier_active_authority=V38", "pair_verifier_v28_v37=HISTORICAL_REPLAY",
        "terminal_acceptance_policy=EXACT_WAYLAND_OBJECT_STORAGE_HOST_PATH",
        f"http_user_agent={SOURCE_CAPTURE_USER_AGENT}", "http_user_agent_scope=EVERY_HTTPS_GET",
        "accept_encoding=identity", "source_locator_change=WAYLAND_TERMINAL_HOST_PATH_ONLY",
        "redirect_change=ONE_ADDITIONAL_EXACT_WAYLAND_302_TUPLE",
        "all_other_redirects=UNCHANGED_FAIL_CLOSED",
        "generic_post_expiry=FORBIDDEN", "gmp_post_expiry=EXACT_FROZEN_TUPLE_ONLY",
        "mpc_post_expiry=EXACT_FROZEN_TUPLE_ONLY", "binutils_post_expiry=EXACT_FROZEN_TUPLE_ONLY",
        "generic_openpgp_sha1=FORBIDDEN", "exact_gcc_sha1_tuple=REQUIRED",
        "smart_http_close_policy=BOUNDED_DRAIN_THROUGH_HASHING_OBSERVER_THEN_CLOSE_V1",
        f"intel_output={INTEL_OUTPUT}", f"amd_output={AMD_OUTPUT}",
        "ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem",
        "ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
        "debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017",
        "external_publication=NOT_AUTHORIZED", f"source_path_count={len(SOURCE_PATHS)}",
        f"source_path_set_sha256={SOURCE_PATH_SET_SHA256}", f"repair_row_count={len(REPAIR_ROWS)}",
        f"repair_row_set_sha256={REPAIR_ROWS_SHA256}", "",
    ))

def _repair_rows_projection() -> str:
    return "".join("|".join(row) + "\n" for row in REPAIR_ROWS)


def _decision_text() -> str:
    return (
        "# Native source capture Wayland second exact redirect authority successor\n\n"
        "V146 preserves immutable V145 and all twenty-eight consumed HOST_I attempts.\n"
        "The single V145 Intel capture followed the first exact redirect for\n"
        "`SL-WAYLAND-1_25`, emitted the exact sanitized second status-302 source and\n"
        "destination, and failed closed. The response set and CAS stayed empty. The\n"
        "capability receipt is permanently consumed. V146 advances Native V37 to V38,\n"
        "recipe V23 to V24, and registry V22 to V23. Only the Wayland archive row gains\n"
        "the exact observed second redirect and terminal host/path. All bytes, digests,\n"
        "and authentication identities stay fixed.\n"
        "No second capture is authorized in this task. A future Intel capture needs a\n"
        "separate Product V146 authority and one fresh independently verified receipt.\n"
        "AMD still waits for Intel success.\n"
        "No external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_WAYLAND_SECOND_EXACT_REDIRECT_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_WAYLAND_SECOND_EXACT_REDIRECT_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_WAYLAND_SECOND_EXACT_REDIRECT_ROWS_V1 -->\n```text\n"
        + _repair_rows_projection()
        + "```\n<!-- END TETRA_V1_WAYLAND_SECOND_EXACT_REDIRECT_ROWS_V1 -->\n"
    )

def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256 or _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V146 frozen source or repair digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V146 decision bytes differ from renderer")


def validate_v145_snapshot(root: Path) -> None:
    global _V145_PREDECESSOR_GENERATION_CACHE, _V145_PREDECESSOR_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V145_POINTER).read_bytes()).hexdigest() != V145_POINTER_SHA256:
        raise ValidationFailure("immutable Product V145 predecessor drift")
    if _V145_PREDECESSOR_GENERATION_CACHE is None or _V145_PREDECESSOR_GENERATION_ROOT != root:
        generation = _V145.load_generation(root)
        _V145_PREDECESSOR_GENERATION_CACHE, _V145_PREDECESSOR_GENERATION_ROOT = generation, root


def load_v145_generation(root: Path) -> dict[str, Any]:
    validate_v145_snapshot(root)
    if _V145_PREDECESSOR_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V145 predecessor is absent")
    return copy.deepcopy(_V145_PREDECESSOR_GENERATION_CACHE)


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value): value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)): value[index] = _replace(value[index])
        return value
    if not isinstance(value, str): return value
    for old, new in _PATH_REPLACEMENTS.items(): value = value.replace(old, new)
    for old, new in (
        ("product-orchestration-v145", "product-orchestration-v146"),
        ("tetra.v1.roadmap.task-graph.v145", "tetra.v1.roadmap.task-graph.v146"),
        ("tetra.v1.roadmap.task-io.v145", "tetra.v1.roadmap.task-io.v146"),
        ("tetra.v1.external-capabilities.v141", "tetra.v1.external-capabilities.v142"),
        ("tetra.v1.roadmap.evidence-contracts.v141", "tetra.v1.roadmap.evidence-contracts.v142"),
        ("tetra.v1.roadmap.proof-registry.v145", "tetra.v1.roadmap.proof-registry.v146"),
        ("tetra.v1.roadmap.proof-case-manifest.v145", "tetra.v1.roadmap.proof-case-manifest.v146"),
        ("tetra.v1.roadmap.proof-cases.v145", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v146", "tetra.v1.roadmap.invalidation-dag.v146"),
        ("tetra.v1.roadmap.coverage.v145", "tetra.v1.roadmap.coverage.v146"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v141",
            "tetra.v1.roadmap.local-output-contract-catalog.v142",
        ),
        ("tetra.v1.roadmap-authority-registry.v145", "tetra.v1.roadmap-authority-registry.v146"),
        ("tetra.v1.roadmap.output-content-registry.v141", "tetra.v1.roadmap.output-content-registry.v142"),
        ("tetra.v1.roadmap.generation-closure.v140", "tetra.v1.roadmap.generation-closure.v141"),
        ("tetra.v1.authority-manifest.v145", "tetra.v1.authority-manifest.v146"),
    ): value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v146"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V38",
        "integration_state": "ACTIVE_SECOND_EXACT_WAYLAND_REDIRECT_AUTHORITY_RECOVERY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v146", "task_io": "tetra.v1.roadmap.task-io.v146",
        "capabilities": "tetra.v1.external-capabilities.v142",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v142",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v146", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v146",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v142",
    }
    for key, schema in schemas.items(): generation[key].update({"schema": schema, "generation": "product-orchestration-v146"})


def _repair_task_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    repairs = {
        "V1-000A.tdd.0": (OLD_TDD_0, TDD_0, []),
        "V1-000A.tdd.1": (OLD_TDD_1, TDD_1, ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"]),
        "V1-000A.tdd.2": (OLD_TDD_2, TDD_2, ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"]),
        "V1-000A.tdd.3": (OLD_TDD_3, TDD_3, []),
    }
    for command_id, (old, new, environment) in repairs.items():
        command = next(row for row in task["commands"] if row["id"] == command_id)
        if command["argv"] != old: raise ValidationFailure(f"V146 predecessor {command_id} drift")
        command["argv"], command["environment_refs"] = copy.deepcopy(new), environment
    task["evidence_requirements"] = [
        "The future HOST_I V38-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The future HOST_A V38-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The two capability receipts have distinct lease, attempt and independence-domain identities and bind recipe V24, command registry V23, the exact V38 destination set, no-proxy network policy and credential/repository absence proofs.",
        "All twenty-eight preserved HOST_I failures include the V145 second exact Wayland redirect diagnostic; every receipt is permanently consumed and no same-generation retry occurred.",
        "The V145 failure preserves SOURCE_SIGNATURE_INVALID, SL-WAYLAND-1_25, redirect ordinal 1, status 302, the exact sanitized source and object-storage destination, and the empty response set and CAS.",
        "The deterministic read-free diagnosis selects only the exact captured second Wayland redirect tuple. It is not promotion or qualification evidence.",
        "Recipe V24 changes only the SL-WAYLAND-1_25 redirect count, second exact redirect tuple and terminal host/path. Source bytes, digests and authentication identities stay unchanged.",
        "An unlisted redirect diagnostic still binds source ID, object ID, redirect ordinal, expected count, status, sanitized source, and sanitized destination without query or user information.",
        "The V140 Rust signed-channel manifest byte repair remains active and unchanged.",
        "Every producer HTTPS GET sends the exact User-Agent Tetra-Native-Source-Capture/1.0 and Accept-Encoding identity.",
        "The terminal identity acceptance policy remains fail-closed and unchanged.",
        "Generic post-expiry signatures remain forbidden; the exact GMP, MPC and Binutils exceptions remain unchanged.",
        "Generic OpenPGP SHA-1 remains forbidden; the exact GCC exception remains unchanged.",
        "Command registry V23 moves only the capture and pair-verifier recipe roles to V24.",
        "The independent pair verifier selects V38 and accepts V37 only as a historical replay authority.",
        "The launcher passes sealed recipe, CA and keyring inputs through read-only descriptors and creates every producer and verifier output through a new write-only descriptor.",
        "The independent fd3-through-fd11 verifier publishes the exact final source lock only after both candidate locks and CAS roots agree.",
        "The one V145 Intel capture is consumed, so no second capture is authorized. A future Product V146 Intel capture needs separate authority and a fresh independently verified receipt. AMD must not start until Intel succeeds. No consumed receipt, retry, fixture, proxy, credential, repository mount, ambient trust root or second DNS resolution is promotion evidence.",
    ]
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != OLD_FOCUSED or "manifest-bound launcher" not in detail["implement"][2]:
        raise ValidationFailure("V146 predecessor V1-000A authored route drift")
    detail["focused"] = copy.deepcopy(FOCUSED)
    for path in (
        RUNNER_PATH, RUNNER_TEST_PATH, V119_FAILURE_PATH, V120_FAILURE_PATH,
        V121_FAILURE_PATH, V122_FAILURE_PATH, V123_FAILURE_PATH, V124_FAILURE_PATH,
        V125_FAILURE_PATH, V126_FAILURE_PATH, V127_FAILURE_PATH, V128_FAILURE_PATH,
        V129_FAILURE_PATH, V130_FAILURE_PATH, V131_FAILURE_PATH, V132_FAILURE_PATH,
        V133_FAILURE_PATH, V134_FAILURE_PATH, V135_FAILURE_PATH, V137_FAILURE_PATH,
        V138_FAILURE_PATH, V139_FAILURE_PATH, V140_FAILURE_PATH, V145_FAILURE_PATH,
        REDIRECT_DIAGNOSTIC_PATH,
        GLIBC_DIAGNOSTIC_PATH, GNU_DIAGNOSTIC_PATH, GCC_DIAGNOSTIC_PATH,
        AUTHORITY_DIAGNOSTIC_PATH, BINUTILS_DIAGNOSTIC_PATH,
        CERTIFY_ONLY_DIAGNOSTIC_PATH, EXPIRED_PRIMARY_DIAGNOSTIC_PATH,
        HTTP_TERMINAL_DIAGNOSTIC_PATH, HTTP_USER_AGENT_DIAGNOSTIC_PATH,
        MRUSTC_DIAGNOSTIC_PATH, NETWORK_DIAGNOSTIC_PATH,
        OPENPGP_DIAGNOSTIC_PATH, TCP_CONNECT_DIAGNOSTIC_PATH,
        GNU_MIRROR_DIAGNOSTIC_PATH, RUST_MANIFEST_DIAGNOSTIC_PATH,
        SECONDARY_GNU_MIRROR_DIAGNOSTIC_PATH, WEBPKI_DUAL_UPSTREAM_DIAGNOSTIC_PATH,
        WAYLAND_REDIRECT_DIAGNOSTIC_PATH,
        NATIVE_AUTHORITY_PATH, RECIPE_PATH, REGISTRY_PATH,
        "scripts/release/v1_0/native_toolchain_v25_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v26_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v27_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v28_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v29_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v30_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v31_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v32_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v33_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v34_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v35_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v36_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v37_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v38_source_capture.py",
        "tools/scriptstest/release_v10/native_toolchain_v25_gcc_legacy_signature_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v26_openpgp_authority_scope_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v27_primary_authority_subkey_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v28_certify_only_primary_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v29_gnu_expired_primary_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v30_http_terminal_diagnostic_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v31_http_user_agent_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v32_mrustc_vcs_identity_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v33_gnu_mirror_recovery_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v34_secondary_gnu_mirror_recovery_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v35_go_download_redirect_authority_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v36_unlisted_redirect_diagnostic_authority_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v37_wayland_exact_redirect_authority_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v38_wayland_second_exact_redirect_authority_successor_test.py",
        "tools/cmd/capture-native-bootstrap-sources/main.go",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    ):
        marker = "G:" + path
        if marker not in detail["files"]: detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume only WK-EXE-06's authenticated BootstrapTrustBundleV2 and the exact Native V38 recipe V24, command registry V23 and destination set. "
        "Treat all twenty-eight consumed HOST_I attempts as immutable repair input. The V145 attempt failed closed on SL-WAYLAND-1_25 after it emitted the exact sanitized second redirect status, source, and object-storage destination. "
        "Accept only that exact second Wayland redirect tuple. Preserve every other acquisition row, all authentication and derivation identities, the V140 Rust manifest-byte repair and executable identities. "
        "The current task permits no second capture. A future task must create separate authority and one fresh CAP-NATIVE-SOURCE-CAPTURE-V1 receipt. Do not start AMD before Intel succeeds. "
        "Send User-Agent: Tetra-Native-Source-Capture/1.0 and Accept-Encoding: identity on every producer HTTPS GET. "
        "Keep terminal acceptance fail-closed. The manifest-bound launcher verifies the receipts and frozen CA/keyring bytes, reopens sealed recipe/CA/keyring fds 3/4/5 read-only, passes the empty CAS directory on fd 6, and creates the receipt/response outputs on write-only fds 7/8. "
        "After both site trees exist, invoke the V38 independent verifier with exact input fds 3 through 7 and output fds 8 through 11. Publish the final source lock only after candidate-lock and CAS equality succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. Do not broaden the observed second Wayland redirect tuple. Do not accept a different redirect status, host, path, query, count, expected size, hash, authentication identity, derivation, signature policy or executable topology. "
        "Do not include a terminal query, user information or credential in a failure diagnostic. Do not use a fixture receipt, proxy, credential helper, repository mount, ambient trust store, mutable ref, second DNS lookup, inferred URL, retry, package script, shell extractor or compiler-produced source byte. "
        "Do not start AMD before Intel succeeds. Do not accept producer PASS text or publish externally."
    )
    detail["done"] = (
        "Both future real independent site trees bind exact V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32/V33/V34/V35/V36/V37/V38 fd-only capture objects, recipe V24, command registry V23, the two exact Wayland redirects, exact sanitized unlisted-redirect diagnostics, exact HTTP user agent, exact preserved OpenPGP exceptions, capability receipts, read-only sealed inputs, new write-only outputs and immutable CAS roots. "
        "The independent pair verifier publishes one source lock only after full semantic agreement. Every negative remains fail-closed."
    )


def _repair_capability(generation: dict[str, Any]) -> None:
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if "no proxy" not in capability["dispatch_requirement"] or capability["kind"] != "two-site-fd-only-literal-source-capture":
        raise ValidationFailure("V146 predecessor source-capture capability drift")
    capability.update({
        "kind": "two-site-fd-only-literal-source-capture",
        "dispatch_requirement": (
            "for a future separately authorized capture, exactly two real current non-fixture site receipts for HOST_I and HOST_A; distinct lease, attempt and independence-domain identities; direct anonymous HTTPS with no proxy, credential, repository mount, ambient trust store or retry; exact V38 recipe V24, command registry V23 and destination set; only SL-WAYLAND-1_25 differs from V37 and it binds the exact observed second status-302 redirect to the exact object-storage host/path; unlisted redirects fail closed and emit source, object, ordinal, expected count, status, sanitized source and sanitized destination without query or user information; the V140 Rust manifest-byte repair and V142 WebPKI profile repair stay active; exact User-Agent Tetra-Native-Source-Capture/1.0 and Accept-Encoding identity on every HTTPS GET; frozen CA and Debian keyring bindings; one DNS resolution and only recipe-listed redirects, hosts, paths, queries, sizes, hashes and authentication objects"
        ),
        "freshness": "one unexpired single-attempt receipt and one capture generation per site; the V145 second exact Wayland redirect failure consumed its receipt; the current task's one-attempt allowance is exhausted; any future Product V146 Intel capture requires separate authority and one fresh independently verified receipt; no retry or receipt replay; AMD waits for Intel success",
        "profile_input": "TD-010F-A8-PRODUCT-CAPSULE-V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32/V33/V34/V35/V36/V37/V38 fd-only Native V38 recipe V24, command-registry V23, destination set and output roots; two exact Wayland redirect authorities and sanitized unlisted-redirect diagnostic; retained Rust manifest-byte, WebPKI profile, Go redirect and HTTP user-agent repairs",
        "receipt_binding": [
            "site_id", "independence_domain", "destination_set_sha256", "recipe_id",
            "command_registry_id", "network_policy", "credential_absence_proof",
            "repository_absence_proof", "single_dns_resolution",
        ],
        "invalidation": [
            "lease-expiry-or-replay", "site-or-independence-domain-alias", "recipe-registry-or-destination-drift",
            "dns-or-redirect-retry", "credential-repository-proxy-or-trust-policy-drift", "fixture-receipt",
            "descriptor-access-drift", "consumed-receipt-reuse", "terminal-diagnostic-query-disclosure",
            "http-user-agent-drift",
            "mrustc-vcs-identity-drift", "pair-verifier-authority-drift",
            "transient-network-read-failure-consumed-receipt",
            "openpgp-payload-size-failure-consumed-receipt",
            "openpgp-payload-size-diagnostic-context-drift",
            "tcp-connect-timeout-consumed-receipt",
            "gnu-mirror-locator-drift",
            "secondary-gnu-mirror-locator-drift",
            "signed-channel-manifest-byte-authority-drift",
            "webpki-dual-upstream-commit-profile-drift",
            "unlisted-redirect-diagnostic-context-drift",
            "wayland-second-exact-redirect-authority-drift",
            "go-download-redirect-authority-drift",
        ],
    })

def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    return {
        "schema": SCOPED_SCHEMA, "product_task_count": 1, "bootstrap_task_count": 0,
        "unified_task_count": 1, "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v146", "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS: invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_WAYLAND_SECOND_EXACT_REDIRECT_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID, "source_phase_ids": list(SOURCE_PHASE_IDS), "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_WAYLAND_SECOND_EXACT_REDIRECT_TUPLE_REQUIRES_RECIPE_SUCCESSOR",
        "observed_failure_codes": ["SEALED_INPUT_ACCESS_INVALID", "SOURCE_SIGNATURE_INVALID", "SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": "ed7ba2d165e2a603ced675f3cc1a33fc41e0fc262dbcf97ecafe67021e755898",
        "latest_failed_attempt_capture_class": "SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis": "WAYLAND_SECOND_EXACT_REDIRECT_TUPLE_OBSERVED",
        "latest_failed_attempt_network_started": True, "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "SECOND_EXACT_WAYLAND_302_REDIRECT_OBSERVED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "SL_WAYLAND_1_25_OBSERVED",
        "latest_failed_attempt_source_archive_state": "NOT_DOWNLOADED",
        "latest_failed_attempt_signed_payload_counts_state": "NOT_APPLICABLE_KEEP_V140_RUST_MANIFEST_BYTE_REPAIR",
        "failed_attempt_receipt_state": "ALL_TWENTY_EIGHT_CONSUMED", "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": ["docs/release/v1_0/native-bootstrap-source-lock.v2.json", INTEL_OUTPUT, AMD_OUTPUT],
        "decision_successor_path": SUCCESSOR_PATH, "predecessor_source_commit": V145_SOURCE_COMMIT,
        "predecessor_authority_sha256": V145_POINTER_SHA256, "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(), "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "ADVANCE_TO_V38_RECIPE_V24_REGISTRY_V23_DESTINATION_SET_AND_OUTPUT_ROOTS",
        "producer_change": "KEEP_SANITIZED_UNLISTED_REDIRECT_CONTEXT",
        "recipe_change": "V24_ONE_ADDITIONAL_EXACT_WAYLAND_REDIRECT_TUPLE",
        "producer_acceptance_change": "ACCEPT_ONLY_EXACT_SECOND_WAYLAND_STATUS_HOST_PATH_TUPLE",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V38_ACTIVE_WITH_V37_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class", "wayland_second_exact_redirect_tuple",
            "raw_log_sha256_binding", "direct_exit_status_and_timestamp_binding",
            "observed_source_identity",
            "preserved_v140_rust_manifest_byte_repair",
            "failed_attempt_evidence", "consumed_receipt_recovery",
            "preserved_secondary_gnu_mirror_locator_successor",
            "second_exact_wayland_redirect_recipe_authority",
            "no_current_task_capture", "v1_000a_evidence_requirements",
            "transition_waiting_external_capability",
        ],
        "repair_row_count": len(REPAIR_ROWS), "repair_row_set_sha256": REPAIR_ROWS_SHA256,
        "waiting_external_capability_ids": [CAPABILITY_ID], "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True, "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False, "invalidated_phase_ids": invalidated, "invalidated_phase_count": len(invalidated),
    }

def _validate_source_semantics(root: Path) -> None:
    expected = {
        NATIVE_AUTHORITY_PATH: NATIVE_AUTHORITY_SHA256,
        RECIPE_PATH: RECIPE_SHA256,
        REGISTRY_PATH: REGISTRY_SHA256,
        V131_FAILURE_PATH: "3c05d0fd9f79f6b4d3c413da850f57c3e6bc9a930bb60b13ff010de993f71c18",
        V132_FAILURE_PATH: "bdaae8b79e5058c58df1bd2e59387a2d8a2e1934299261629d12237339cc840f",
        V133_FAILURE_PATH: "82d0a4c01ab22048b65b45296e7d471b3776e6e647d50c083c894772fa23705f",
        V134_FAILURE_PATH: "fc1f135008b9976243f596c624a0fd7ecee6d90a5edd04a55b53a1eaac7f78db",
        V135_FAILURE_PATH: "3a207fac59eb058da6e8e703930cd3cc2d9224ddf34341c8230a9fd7f3e5a0e2",
        V138_FAILURE_PATH: "677c766c1daa26246d7856b467fa51a315f603697a3091fdf391f489b6769010",
        V139_FAILURE_PATH: "7368705bbdace6b3c1f01e5c45f500b88f6b0a99c9583527d713f64831799864",
        V140_FAILURE_PATH: "9d66ae2dca6677f3ba8dff8ea9dba86ed9651c044e8a55615a3ddf93abf1903f",
        V145_FAILURE_PATH: "72f1872f5c7d6a572de00ea3f128a7be9c9e553d9065e4a09aaeba90fe58f910",
        HTTP_TERMINAL_DIAGNOSTIC_PATH: "42308bd4e018757006a796ad9278e942ecf54fbbce638d63ecf6b99b0d207cc0",
        HTTP_USER_AGENT_DIAGNOSTIC_PATH: "bc1a8faa3b9797531838efbc2becee03de1cfa3db3229838f424a84ae634b555",
        MRUSTC_DIAGNOSTIC_PATH: "71ad9eb8a296f519088e50df7881a67c4a53c24ad9d9987fcbdbc844b2d5fdf7",
        NETWORK_DIAGNOSTIC_PATH: "2ce20b247bf8ed8e70d4e66620a5d63c6a18324ebf2710ed6b54a5257b4f229b",
        OPENPGP_DIAGNOSTIC_PATH: "16e5702718d36c5ed0db5ef95a353b182e9b243d7a686f38a3883dd421b656ee",
        TCP_CONNECT_DIAGNOSTIC_PATH: "c01b932f709af512e50077ebe18e7f324ce5cb5a9e365655a68c03153acfabc7",
        GNU_MIRROR_DIAGNOSTIC_PATH: "778fabe84e92dde13187ab4bbb2dd8eb7dd887ba6702c2c1bca19dff5fe1f471",
        RUST_MANIFEST_DIAGNOSTIC_PATH: "d74065b712c780a8f9b44e8a4ad5fe94e556893e523345be8c12a1ae77ea86f7",
        SECONDARY_GNU_MIRROR_DIAGNOSTIC_PATH: "738a91751171ce0d5308bc958389806b146e05cf42d5a51d2cdb40b4af10f102",
        WEBPKI_DUAL_UPSTREAM_DIAGNOSTIC_PATH: "98fc5b199bc172233299e29deebcd8bc15e36b7a91611ef07669c19cac95bf1e",
        WAYLAND_REDIRECT_DIAGNOSTIC_PATH: "160c9e66858e0df5f42272f75414567495a4609d9a936cc9e4a087d7365ffbcf",
        "tools/cmd/capture-native-bootstrap-sources/main.go":
            "b755b9a41136a5fbb8a8e58cebd3cec704d1326ea6942968d9dec3412ee0d6d6",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go":
            "416c44aa59bffc5b12ffeb4f9ff146706f6db842587b0d9a9c0f09a5b0cf6daf",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem": "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V146 frozen capture source drift: {path}")
    runner = (root / RUNNER_PATH).read_text()
    for fragment in (
        "DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "native-bootstrap-recipe.v24.json",
        RECIPE_SHA256, REGISTRY_ID, DESTINATION_SET_SHA256, INTEL_OUTPUT, AMD_OUTPUT,
        "--recipe-fd=3", "--response-set-fd=8", "--intel-receipt-fd=3", "--receipt-fd=11",
        "SOURCE_CAPTURE_SITES_NOT_INDEPENDENT", "syscall.O_RDONLY|syscall.O_CLOEXEC", "newWriteOnlyOutput",
    ):
        if fragment not in runner:
            raise ValidationFailure(f"V146 launcher semantics drift: {fragment}")
    producer = (root / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
    producer_test = (root / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
    for fragment in (
        "contract.ValidateExecutableRecipeV24", "contract.ValidateExecutableRecipeV23", "allowLegacyGCCSHA1Signature",
        "allowExactBinutilsPostExpirySubkey", "allowExactGNULegacyPostExpiryPrimary",
        GNU_EXPIRED_PRIMARY_AUTHENTICATION_MODE, "httpTerminalIdentityMismatchError",
        "httpUnlistedRedirectError", "sanitizedHTTPURLIdentity",
        'sourceCaptureUserAgent = "Tetra-Native-Source-Capture/1.0"',
        'request.Header.Set("User-Agent", sourceCaptureUserAgent)',
        'fmt.Errorf("source_id=%s: %w", source.sourceID, err)',
        '"OpenPGP signed payload size mismatch: consumed=%d expected=%d"',
        "openPGPSignedPayloadBytes(source, dataObject)",
        'case "WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT":',
        "requireDualUpstreamCommit = true",
        "validHTTPSOrigin(source.origin)",
        'errors.New("WebPKI dual-upstream commit identity invalid")',
    ):
        if fragment not in producer:
            raise ValidationFailure(f"V146 producer semantic drift: {fragment}")
    if producer.count("applySourceCaptureHTTPHeaders(request)") != 3:
        raise ValidationFailure("V146 exact user-agent scope drift")
    for fragment in (
        "TestParseActiveCurrentNativeV38Recipe",
        "TestParseHistoricalNativeV37Recipe",
        "TestParseHistoricalNativeV35Recipe",
        "TestApplySourceCaptureHTTPHeadersUsesExactUserAgent",
        "TestHTTPTerminalIdentityMismatchErrorBindsContextWithoutQuery",
        "TestHTTPUnlistedRedirectErrorBindsSanitizedLocation",
        "TestGNULegacyPostExpiryPrimaryPolicyIsExact",
        "TestBinutilsPostExpirySubkeyPolicyIsExact",
        "TestLegacyGCCSHA1PolicyIsExact",
        "TestOpenPGPSizeFailureReportsSourceAndCounts",
        "TestSignedChannelManifestUsesManifestByteAuthority",
        "TestWebPKIDualUpstreamCommitAcceptsExactCommitBindingAndRejectsDrift",
        "TestV35GoDownloadRedirectPolicyIsTupleExact",
    ):
        if fragment not in producer_test:
            raise ValidationFailure(f"V146 producer regression test drift: {fragment}")
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    verifier_test = (root / "tools/internal/nativebootstrapverify/verify_test.go").read_text()
    for fragment in (
        'activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V38"',
        "contract.ValidateExecutableRecipeV24", "native-bootstrap-recipe.v23.schema.json",
    ):
        if fragment not in verifier:
            raise ValidationFailure(f"V146 pair verifier semantic drift: {fragment}")
    for fragment in (
        "TestValidateRecipeAcceptsActiveV38Topology",
        "TestValidateRecipeAcceptsHistoricalV28ThroughV37Topologies",
    ):
        if fragment not in verifier_test:
            raise ValidationFailure(f"V146 pair verifier regression test drift: {fragment}")
    failure = json.loads((root / V133_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[15]
        or failure.get("capture_attempt_id") != "7bfa0c8c97562086d62876442d0d439bd2e7ae76c2f70be90b3f5e2c10e62c6c"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("failure_message") != "WebPKI VCS identity missing: peeled_commit"
        or failure.get("source_id") != "SL-MRUSTC-0_12_0"
        or failure.get("missing_vcs_fields") != ["peeled_commit", "tree"]
        or failure.get("network_capture_started") is not True
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 V133 failed attempt evidence drift")
    diagnostic = json.loads((root / MRUSTC_DIAGNOSTIC_PATH).read_bytes())
    git_preimage = diagnostic.get("root_cause", {}).get("git_object_preimage", {})
    predecessor_row = diagnostic.get("root_cause", {}).get("predecessor_row", {})
    if (
        diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or predecessor_row.get("source_id") != "SL-MRUSTC-0_12_0"
        or predecessor_row.get("peeled_commit") != ""
        or predecessor_row.get("tree") != ""
        or git_preimage.get("commit_rehash") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca"
        or git_preimage.get("tree_rehash") != "7a2135bf0768053832312e17c2568005f61d9dec"
        or diagnostic.get("selected_successor", {}).get("acquisition_change") != "BIND_MRUSTC_PEELED_COMMIT_AND_TREE_ONLY"
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("qualification_evidence") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 MRustC VCS diagnostic drift")
    failure = json.loads((root / V134_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[16]
        or failure.get("capture_attempt_id") != "0402ad3fdc6d89a25031b2673882769263dcdc83baaee3b5d7f39538c4d52940"
        or failure.get("capture_receipt_id") != "80119b449dcb17b37ced087f4653a9ac2ce67bee84b8b739eeb686681ed793c9"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind") != "TCP_READ_CONNECTION_TIMEOUT"
        or failure.get("failure_message") != "read tcp <local-endpoint>->209.51.188.20:443: read: connection timed out"
        or failure.get("source_id") is not None
        or failure.get("source_identity_observed") is not False
        or failure.get("source_object_identity_emitted") is not False
        or failure.get("raw_local_endpoint") != "SANITIZED_NOT_STORED"
        or failure.get("run_log_sha256") != "7d81224031c7975062d42d134bb362e635518c81b5819fd8debd0cdba62dd976"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 V134 failed attempt evidence drift")
    network_diagnostic = json.loads((root / NETWORK_DIAGNOSTIC_PATH).read_bytes())
    observed = network_diagnostic.get("observed_failure", {})
    transport = network_diagnostic.get("transport_analysis", {})
    identity = network_diagnostic.get("identity_analysis", {})
    selected = network_diagnostic.get("selected_successor", {})
    if (
        network_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("actual_capture_failure_class") != "SOURCE_SIGNATURE_INVALID"
        or observed.get("analyzed_failure_kind") != "TCP_READ_CONNECTION_TIMEOUT"
        or observed.get("failed_attempt_sha256") != "fc1f135008b9976243f596c624a0fd7ecee6d90a5edd04a55b53a1eaac7f78db"
        or transport.get("connection_established") is not True
        or transport.get("connection_established_is_inference") is not True
        or transport.get("local_endpoint") != "SANITIZED_NOT_STORED"
        or transport.get("source_host_identity_claimed") is not False
        or identity.get("acquisition_identity_failure_observed") is not False
        or identity.get("source_id") is not None
        or selected.get("native_authority_change") != "NONE_KEEP_V32"
        or selected.get("transport_policy_change") != "NONE"
        or selected.get("receipt_policy") != "FRESH_EXTERNAL_RECEIPT_REQUIRED"
        or network_diagnostic.get("network_read_performed") is not False
        or network_diagnostic.get("qualification_evidence") is not False
        or network_diagnostic.get("promotion_evidence") is not False
        or network_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 transient-network diagnostic drift")
    failure = json.loads((root / V135_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[17]
        or failure.get("capture_attempt_id")
        != "0402ad3fdc6d89a25031b2673882769263dcdc83baaee3b5d7f39538c4d52940"
        or failure.get("capture_receipt_id")
        != "b7ee10d28ff1ee54752231d00699b48e3b89ad31d6061761de6e7cdf125071b2"
        or failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "OPENPGP_SIGNED_PAYLOAD_SIZE_MISMATCH"
        or failure.get("failure_message") != "OpenPGP signed payload size mismatch"
        or failure.get("source_id") is not None
        or failure.get("source_identity_observed") is not False
        or failure.get("source_object_identity_emitted") is not False
        or failure.get("run_log_sha256")
        != "1c931050210600cbea0d9f3043562419a4b14fc1039d6a0338e4e51658bb7988"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 V135 failed attempt evidence drift")
    openpgp_diagnostic = json.loads((root / OPENPGP_DIAGNOSTIC_PATH).read_bytes())
    observed = openpgp_diagnostic.get("observed_failure", {})
    analysis = openpgp_diagnostic.get("analysis", {})
    change = openpgp_diagnostic.get("producer_change", {})
    selected = openpgp_diagnostic.get("selected_successor", {})
    if (
        openpgp_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("actual_capture_failure_class")
        != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or observed.get("analyzed_failure_kind")
        != "OPENPGP_SIGNED_PAYLOAD_SIZE_MISMATCH"
        or observed.get("source_id") is not None
        or analysis.get("observed_failure_is_sufficient_for_safe_size_repair")
        is not False
        or analysis.get("selected_diagnostic_change")
        != "EMIT_SOURCE_ID_AND_CONSUMED_EXPECTED_SIGNED_PAYLOAD_BYTES"
        or change.get("acceptance_semantics") != "UNCHANGED_FAIL_CLOSED"
        or change.get("after_source_sha256")
        != "1e43a72c0adf2e28b7074e546e76315ce19db6ddffa4e8537a8fe36ccb534a02"
        or change.get("regression_test")
        != "TestOpenPGPSizeFailureReportsSourceAndCounts"
        or selected.get("native_authority_change") != "NONE_KEEP_V32"
        or selected.get("recipe_change") != "NONE_KEEP_V18"
        or selected.get("command_registry_change") != "NONE_KEEP_V17"
        or selected.get("receipt_policy") != "FRESH_EXTERNAL_RECEIPT_REQUIRED"
        or openpgp_diagnostic.get("network_read_performed") is not False
        or openpgp_diagnostic.get("qualification_evidence") is not False
        or openpgp_diagnostic.get("promotion_evidence") is not False
        or openpgp_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 OpenPGP payload-size diagnostic drift")
    failure = json.loads((root / V138_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[20]
        or failure.get("authority_generation") != "product-orchestration-v138"
        or failure.get("authority_manifest_sha256") != V138_FAILURE_AUTHORITY_SHA256
        or failure.get("source_commit") != V138_FAILURE_SOURCE_COMMIT
        or failure.get("capability_receipt_id")
        != "20ec278af8cafaafbd8edd990f0a5bec98cc02b1a3981f6b8296ca89e7934e87"
        or failure.get("capability_receipt_sha256")
        != "cc9007f26140ebb35f0f8699a99e0093d2015f91754987aea4a122abdbd5847d"
        or failure.get("issuance_evidence_id")
        != "0103b3043a3fa45c4ea20221a5768873785ec98f76969cde5861f3fa042ba972"
        or failure.get("issuance_evidence_sha256")
        != "647a05928b9f868b572f2062d1de52894d2456f293809ceb736dd3675d38bafc"
        or failure.get("capture_attempt_id")
        != "69c6ed4c8f84ee8c723baac1ec78c31f00f5e8285b5c3b3d468bd993a33c2b41"
        or failure.get("capture_receipt_id")
        != "d04aac8fe0eb9af4837387abf3775612c6b47625ee7443ba5325ad3f0936cafd"
        or failure.get("capture_receipt_sha256")
        != "76c23ebf54b251ae08aa02607dbc90a5b0e0478be53ae68754beefa40573e380"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind") != "TCP_CONNECT_IO_TIMEOUT"
        or failure.get("failure_message")
        != 'Get "https://ftp.gnu.org/gnu/gcc/gcc-16.1.0/gcc-16.1.0.tar.xz": '
        "dial tcp 209.51.188.20:443: i/o timeout"
        or failure.get("source_id") is not None
        or failure.get("inferred_recipe_source_id") != "SL-GCC-16_1"
        or failure.get("source_identity_inferred_from_exact_recipe_url") is not True
        or failure.get("source_identity_observed") is not False
        or failure.get("source_object_identity_emitted") is not False
        or failure.get("dns_resolution_completed") is not True
        or failure.get("dns_resolution_completed_is_inference") is not True
        or failure.get("transport_connection_established") is not False
        or failure.get("http_request_completed") is not False
        or failure.get("observed_remote_endpoint") != "209.51.188.20:443"
        or failure.get("exit_status_evidence")
        != "DIRECT_TOOL_EXIT_AND_STATUS_FILE_AND_FAILURE_RECEIPT"
        or failure.get("run_log_sha256")
        != "e1e6fca4f3f4af75c402ec4cf3fc07a1647717c44452f732e29795960dc1e7c0"
        or failure.get("run_log_bytes") != 289
        or failure.get("run_status_file_sha256")
        != "4355a46b19d348dc2f57c046f8ef63d4538ebb936000f3c9ee954a27460dd865"
        or failure.get("run_status_file_bytes") != 2
        or failure.get("diagnostic_bytes") != 182
        or failure.get("diagnostic_sha256")
        != "27d5636afdc0cb8a978100772034fd01796a9784b7567a2761e3ba2241caef57"
        or failure.get("observed_start_utc") != "2026-08-27T21:58:50.402526731Z"
        or failure.get("observed_end_utc") != "2026-08-27T21:59:39.563419450Z"
        or failure.get("producer_sha256")
        != "0bc638f0030c699da7cde6b585d8249e7fd0bd38aad9b2cbaa92bfb487bf0851"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 V138 failed attempt evidence drift")
    tcp_diagnostic = json.loads((root / TCP_CONNECT_DIAGNOSTIC_PATH).read_bytes())
    observed = tcp_diagnostic.get("observed_failure", {})
    identity = tcp_diagnostic.get("identity_analysis", {})
    transport = tcp_diagnostic.get("transport_analysis", {})
    selected = tcp_diagnostic.get("selected_successor", {})
    if (
        tcp_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("actual_capture_failure_class") != "SOURCE_SIGNATURE_INVALID"
        or observed.get("analyzed_failure_kind") != "TCP_CONNECT_IO_TIMEOUT"
        or observed.get("failed_attempt_sha256")
        != "61773fc873140acd6957ed58e7107d1ff4a2b0d76ba6fd2c0b86ebd089651df6"
        or identity.get("acquisition_identity_failure_observed") is not False
        or identity.get("inferred_recipe_source_id") != "SL-GCC-16_1"
        or identity.get("source_identity_inference_only") is not True
        or identity.get("source_id_emitted") is not None
        or transport.get("connection_established") is not False
        or transport.get("connection_established_is_inference") is not True
        or transport.get("dns_resolution_completed") is not True
        or transport.get("dns_resolution_completed_is_inference") is not True
        or transport.get("http_request_completed") is not False
        or transport.get("remote_endpoint") != "209.51.188.20:443"
        or transport.get("source_identity_inferred_from_exact_recipe_url") is not True
        or selected.get("native_authority_change") != "NONE_KEEP_V32"
        or selected.get("transport_policy_change") != "NONE"
        or selected.get("openpgp_payload_size_diagnostic_change")
        != "NONE_KEEP_V136_SOURCE_AND_SIZE_CONTEXT"
        or selected.get("receipt_policy") != "FRESH_EXTERNAL_RECEIPT_REQUIRED"
        or tcp_diagnostic.get("network_read_performed") is not False
        or tcp_diagnostic.get("qualification_evidence") is not False
        or tcp_diagnostic.get("promotion_evidence") is not False
        or tcp_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 TCP connect-timeout diagnostic drift")
    mirror_diagnostic = json.loads((root / GNU_MIRROR_DIAGNOSTIC_PATH).read_bytes())
    mirror_selected = mirror_diagnostic.get("selected_successor", {})
    mirror_observations = mirror_diagnostic.get("observations", {})
    if (
        mirror_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or mirror_diagnostic.get("network_read_performed") is not True
        or mirror_diagnostic.get("qualification_evidence") is not False
        or mirror_diagnostic.get("promotion_evidence") is not False
        or mirror_diagnostic.get("external_upload_performed") is not False
        or mirror_observations.get("ftp_gnu_org", {}).get("pinned_https_probe", {}).get("result")
        != "TCP_CONNECT_TIMEOUT"
        or mirror_observations.get("sunsite_icm_edu_pl", {}).get("exact_gcc_head_status") != 200
        or mirror_selected.get("authority") != "NATIVE_V33_RECIPE_V19"
        or set(mirror_selected.get("gnu_literal_source_ids", []))
        != {"SL-GCC-16_1", "SL-BINUTILS-2_46_1", "SL-GMP-6_3", "SL-MPFR-4_2_2", "SL-MPC-1_3_1"}
        or mirror_selected.get("retry_policy") != "EXACTLY_ONE_V139_ATTEMPT"
    ):
        raise ValidationFailure("V146 GNU mirror diagnostic drift")
    failure = json.loads((root / V139_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[21]
        or failure.get("authority_generation") != "product-orchestration-v139"
        or failure.get("authority_manifest_sha256") != V139_FAILURE_AUTHORITY_SHA256
        or failure.get("source_commit") != V139_FAILURE_SOURCE_COMMIT
        or failure.get("capability_receipt_id")
        != "ee6837d74adb65154c28fbd544f61e719b2df9a1c7b69cf125eae9efdd2d01d8"
        or failure.get("capability_receipt_sha256")
        != "961365d8022fee20c715fbc26ee9c50d66e2f915c221342802389c645e77391c"
        or failure.get("capture_attempt_id")
        != "c935dc6135329342804439f1c56007039c762e51166823422acf16b4465c7566"
        or failure.get("capture_receipt_id")
        != "92d37003009b639144a3a0b3bde03ceb279737b95162fad05ae59b0dfb018525"
        or failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "OPENPGP_SIGNED_CHANNEL_MANIFEST_SIZE_BINDING_MISMATCH"
        or failure.get("source_id") != "SL-RUST-1_90_0"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 V139 failed attempt evidence drift")
    rust_diagnostic = json.loads((root / RUST_MANIFEST_DIAGNOSTIC_PATH).read_bytes())
    observed = rust_diagnostic.get("observed_failure", {})
    root_cause = rust_diagnostic.get("root_cause", {})
    repair = rust_diagnostic.get("selected_repair", {})
    if (
        rust_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("capture_attempt_id")
        != "c935dc6135329342804439f1c56007039c762e51166823422acf16b4465c7566"
        or observed.get("source_id") != "SL-RUST-1_90_0"
        or observed.get("consumed_bytes") != 948974
        or observed.get("expected_bytes_used") != 272348992
        or root_cause.get("authentication_data_object_bytes") != 948974
        or root_cause.get("defect")
        != "EXPECTED_SIGNED_BYTES_BOUND_TO_SOURCE_ARCHIVE_INSTEAD_OF_SELECTED_MANIFEST_DATA_OBJECT"
        or repair.get("scope") != "PRODUCER_SIZE_BINDING_ONLY"
        or repair.get("acceptance_semantics") != "UNCHANGED_FAIL_CLOSED"
        or repair.get("receipt_policy") != "NO_SECOND_V139_ATTEMPT"
        or rust_diagnostic.get("network_read_performed") is not False
        or rust_diagnostic.get("qualification_evidence") is not False
        or rust_diagnostic.get("promotion_evidence") is not False
        or rust_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 Rust signed-manifest diagnostic drift")
    failure = json.loads((root / V140_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[22]
        or failure.get("authority_generation") != "product-orchestration-v140"
        or failure.get("authority_manifest_sha256")
        != _V145._V144._V143._V142._V141.V140_POINTER_SHA256
        or failure.get("source_commit")
        != _V145._V144._V143._V142._V141.V140_SOURCE_COMMIT
        or failure.get("capability_receipt_id")
        != "da8721b6a0699048e493e2185bb333e8422065b80de4a910ec7dc84c1050b8c2"
        or failure.get("capability_receipt_sha256")
        != "178857a3181a92a61430273097be0930b65345a817614274c3903aa56c2b3606"
        or failure.get("capture_attempt_id")
        != "799d828fb9e7e237f211a8b198ebbd6e8a684b79ff52d6b526cb733ee48fc921"
        or failure.get("capture_receipt_id")
        != "5ddb096b34b3358f42a7a3ec0c3d54a821e2a8bf6dc8312ade9bed8fee36fa3f"
        or failure.get("capture_receipt_sha256")
        != "013edcf46192cd3edc06126819d006888056ed73d04c29f9cee0255bb3add0c0"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind") != "TCP_CONNECT_IO_TIMEOUT"
        or failure.get("failure_message")
        != 'Get "https://sunsite.icm.edu.pl/pub/gnu/gcc/gcc-16.1.0/gcc-16.1.0.tar.xz": '
        "dial tcp 193.219.28.2:443: i/o timeout"
        or failure.get("source_id") is not None
        or failure.get("inferred_recipe_source_id") != "SL-GCC-16_1"
        or failure.get("source_identity_inferred_from_exact_recipe_url") is not True
        or failure.get("source_identity_observed") is not False
        or failure.get("source_object_identity_emitted") is not False
        or failure.get("transport_connection_established") is not False
        or failure.get("http_request_completed") is not False
        or failure.get("observed_remote_endpoint") != "193.219.28.2:443"
        or failure.get("exit_status_evidence")
        != "DIRECT_TOOL_EXIT_AND_STATUS_FILE_AND_TIMESTAMP_FILES"
        or failure.get("run_log_sha256")
        != "3cd7728a6022cb6efa44c251b83aae0b43395815d1f842a3cb2ffe73ed527792"
        or failure.get("run_evidence_manifest_sha256")
        != "7271c722bbd72ead43690cf22cc808176be9d8438cb6f1695dce52bf481da593"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 V140 failed attempt evidence drift")
    secondary_diagnostic = json.loads(
        (root / SECONDARY_GNU_MIRROR_DIAGNOSTIC_PATH).read_bytes()
    )
    observed = secondary_diagnostic.get("observed_failure", {})
    root_cause = secondary_diagnostic.get("root_cause", {})
    selected = secondary_diagnostic.get("selected_successor", {})
    web_research = secondary_diagnostic.get("web_research", {})
    if (
        secondary_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("capture_attempt_id")
        != "799d828fb9e7e237f211a8b198ebbd6e8a684b79ff52d6b526cb733ee48fc921"
        or observed.get("actual_capture_failure_class") != "SOURCE_SIGNATURE_INVALID"
        or observed.get("analyzed_failure_kind") != "TCP_CONNECT_IO_TIMEOUT"
        or observed.get("failed_attempt_sha256")
        != "9d66ae2dca6677f3ba8dff8ea9dba86ed9651c044e8a55615a3ddf93abf1903f"
        or observed.get("receipt_consumed") is not True
        or observed.get("retry_performed") is not False
        or root_cause.get("exact_drop_actor") != "UNKNOWN"
        or root_cause.get("local_network_probe_performed_after_capture") is not False
        or selected.get("native_authority") != "NATIVE_V34_RECIPE_V20"
        or selected.get("mirror_base") != "https://mirror.kumi.systems/gnu/"
        or selected.get("scope")
        != "FIVE_GNU_LITERAL_AND_AUTHENTICATION_OBJECT_LOCATORS_ONLY"
        or selected.get("receipt_policy")
        != "NO_SECOND_V140_ATTEMPT_FUTURE_FRESH_RECEIPT_REQUIRED"
        or web_research.get("selected_mirror_listed_by_gnu") is not True
        or secondary_diagnostic.get("qualification_evidence") is not False
        or secondary_diagnostic.get("promotion_evidence") is not False
        or secondary_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 secondary GNU mirror diagnostic drift")
    failure = json.loads((root / V145_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[27]
        or failure.get("authority_generation") != "product-orchestration-v145"
        or failure.get("authority_manifest_sha256") != V145_POINTER_SHA256
        or failure.get("source_commit") != V145_SOURCE_COMMIT
        or failure.get("capability_receipt_id")
        != "9ab0de6da66a336183f25efd9ee8f5b707498d4616a413b1a1d1b9f95d9d3dbf"
        or failure.get("capability_receipt_sha256")
        != "412d33f7134efa465b8c02e1b25654fa55fd865fca9bd4cea9b0167c7b2b3204"
        or failure.get("issuance_evidence_id")
        != "1be9540d98ec7f99e6078233161823951a4425489991f031846429e890bd56f8"
        or failure.get("issuance_evidence_sha256")
        != "04448bbb0ebb9f5da238e4779df147de2d3955e464cf759160edce1d2651ccf0"
        or failure.get("independent_verification_id")
        != "d867382a5fd9ff3d3dcd1aee75a05333c347b19c141e2daccdb8873b717be895"
        or failure.get("independent_verification_file_sha256")
        != "f6e4b149385f654c964fe5a123ac3b600e674ff169809aa3f3f8e3460afda3a5"
        or failure.get("capture_attempt_id")
        != "ed7ba2d165e2a603ced675f3cc1a33fc41e0fc262dbcf97ecafe67021e755898"
        or failure.get("capture_receipt_id")
        != "937e81571b6e2425742c1fedb45000e00dde395014e09faa32762791dab0821d"
        or failure.get("capture_receipt_sha256")
        != "95bf20d46101f7cd67dd12412de83170b9ffbfff8e5fae6610c0137a821057a3"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind")
        != "WAYLAND_SECOND_EXACT_REDIRECT_TUPLE_OBSERVED"
        or failure.get("source_id") != "SL-WAYLAND-1_25"
        or failure.get("source_identity_observed") is not True
        or failure.get("source_object_id") != "SL-WAYLAND-1_25"
        or failure.get("redirect_status") != 302
        or failure.get("redirect_ordinal") != 1
        or failure.get("redirect_source_host") != "gitlab.freedesktop.org"
        or failure.get("redirect_source_path")
        != "/-/project/121/uploads/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
        or failure.get("redirect_destination_host")
        != "fsn1.your-objectstorage.com"
        or failure.get("redirect_destination_path")
        != "/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
        or failure.get("redirect_source_query") != ""
        or failure.get("redirect_destination_query") != ""
        or failure.get("http_redirect_observed") is not True
        or failure.get("transport_connection_established") is not True
        or failure.get("http_request_completed") is not True
        or failure.get("exit_status") != 1
        or failure.get("exit_status_evidence")
        != "DIRECT_TOOL_EXIT_AND_STATUS_FILE_AND_TIMESTAMP_FILES"
        or failure.get("run_log_bytes") != 635
        or failure.get("run_log_sha256")
        != "9dfd8d0061d6af4d02b162cd732b5cbac2e110b77f96c9bd305a0fa305abf28b"
        or failure.get("run_evidence_manifest_sha256")
        != "9812effde77bbcd25cca6f364776348b74fff49ab7831e3a4f2832dfdb22357f"
        or failure.get("producer_source_sha256")
        != "f5da275a116bcaf926d9d2cd90799d7469e9366c336d820d211651b1636dcc89"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
        or failure.get("amd_capture_started") is not False
    ):
        raise ValidationFailure("V146 V145 failed attempt evidence drift")
    webpki_diagnostic = json.loads(
        (root / WEBPKI_DUAL_UPSTREAM_DIAGNOSTIC_PATH).read_bytes()
    )
    observed = webpki_diagnostic.get("observed_failure", {})
    root_cause = webpki_diagnostic.get("root_cause", {})
    profile = root_cause.get("profile_identity", {})
    repair = webpki_diagnostic.get("selected_repair", {})
    if (
        webpki_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("capture_attempt_id")
        != "b64d96cbadac3760fc3a8504ae3ab1b583ac4640917d89b5ed63c58bb1463642"
        or observed.get("actual_capture_failure_class") != "SOURCE_SIGNATURE_INVALID"
        or observed.get("failure_message") != "WebPKI VCS identity missing: peeled_commit"
        or observed.get("source_id")
        != "SL-GO-1_4-MAINTAINED_INFERRED_FROM_ONLY_MATCHING_RECIPE_PROFILE"
        or observed.get("receipt_consumed") is not True
        or observed.get("retry_performed") is not False
        or root_cause.get("authentication_mode")
        != "WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT"
        or root_cause.get("code_path") != "verifyWebPKIProfile"
        or root_cause.get("defect")
        != "DUAL_UPSTREAM_COMMIT_PROFILE_INCORRECTLY_REQUIRES_ANNOTATED_TAG_PEELED_COMMIT_AND_TREE"
        or profile.get("official_vcs_repository") != "HTTPS_DISTINCT_UPSTREAM"
        or profile.get("official_vcs_ref") != "40_HEX_COMMIT"
        or profile.get("peeled_commit") != "EMPTY"
        or profile.get("tree") != "EMPTY"
        or repair.get("scope") != "PRODUCER_WEBPKI_PROFILE_DISPATCH_ONLY"
        or repair.get("acceptance_semantics")
        != "FAIL_CLOSED_MODE_SPECIFIC_IDENTITY_VALIDATION"
        or repair.get("source_recipe") != "UNCHANGED_V20"
        or repair.get("receipt_policy")
        != "NO_SECOND_V141_ATTEMPT_FUTURE_FRESH_RECEIPT_REQUIRED"
        or webpki_diagnostic.get("network_read_performed") is not False
        or webpki_diagnostic.get("qualification_evidence") is not False
        or webpki_diagnostic.get("promotion_evidence") is not False
        or webpki_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 WebPKI dual-upstream diagnostic drift")
    wayland_redirect_diagnostic = json.loads(
        (root / WAYLAND_REDIRECT_DIAGNOSTIC_PATH).read_bytes()
    )
    observed = wayland_redirect_diagnostic.get("observed_failure", {})
    root_cause = wayland_redirect_diagnostic.get("root_cause", {})
    repair = wayland_redirect_diagnostic.get("selected_successor", {})
    if (
        wayland_redirect_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("capture_attempt_id")
        != "ed7ba2d165e2a603ced675f3cc1a33fc41e0fc262dbcf97ecafe67021e755898"
        or observed.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or observed.get("source_id") != "SL-WAYLAND-1_25"
        or observed.get("redirect_status") != 302
        or observed.get("redirect_ordinal") != 1
        or observed.get("redirect_source_host") != "gitlab.freedesktop.org"
        or observed.get("redirect_source_path")
        != "/-/project/121/uploads/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
        or observed.get("redirect_destination_host")
        != "fsn1.your-objectstorage.com"
        or observed.get("redirect_destination_path")
        != "/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
        or observed.get("receipt_consumed") is not True
        or observed.get("retry_performed") is not False
        or root_cause.get("code_path")
        != "tools/cmd/capture-native-bootstrap-sources/main.go:downloadExpected"
        or root_cause.get("exact_redirect_tuple_state")
        != "OBSERVED_AND_SANITIZED_BY_CONSUMED_V145_ATTEMPT"
        or root_cause.get("recipe_repair_state")
        != "JUSTIFIED_EXACT_SECOND_REDIRECT_AND_TERMINAL_HOST_PATH"
        or repair.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V38"
        or repair.get("acquisition_identity_change")
        != "ONE_ADDITIONAL_EXACT_SL_WAYLAND_1_25_REDIRECT_TUPLE"
        or repair.get("recipe")
        != "ADVANCE_TO_V24_WITH_EXACT_SECOND_WAYLAND_REDIRECT"
        or repair.get("retry_policy")
        != "NO_V145_REUSE_FUTURE_FRESH_PRODUCT_V146_AUTHORITY_AND_RECEIPT_REQUIRED"
        or wayland_redirect_diagnostic.get("network_read_performed") is not False
        or wayland_redirect_diagnostic.get("qualification_evidence") is not False
        or wayland_redirect_diagnostic.get("promotion_evidence") is not False
        or wayland_redirect_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V146 Wayland redirect diagnostic drift")
    recipe = json.loads((root / RECIPE_PATH).read_bytes())
    registry = json.loads((root / REGISTRY_PATH).read_bytes())
    if (
        recipe.get("recipe_id") != RECIPE_ID
        or registry.get("registry_id") != REGISTRY_ID
        or RECIPE_PATH == _V145.RECIPE_PATH
        or RECIPE_SHA256 == _V145.RECIPE_SHA256
        or RECIPE_ID == _V145.RECIPE_ID
        or REGISTRY_PATH == _V145.REGISTRY_PATH
        or REGISTRY_SHA256 == _V145.REGISTRY_SHA256
        or REGISTRY_ID == _V145.REGISTRY_ID
        or DESTINATION_SET_SHA256 == _V145.DESTINATION_SET_SHA256
    ):
        raise ValidationFailure("V146 recipe or command-registry identity drift")
    predecessor_recipe = json.loads((root / _V145.RECIPE_PATH).read_bytes())
    before_rows = predecessor_recipe["acquisition_plan"]["literal_rows"]
    after_rows = recipe["acquisition_plan"]["literal_rows"]
    changed = {
        row["source_id"]
        for prior, row in zip(before_rows, after_rows, strict=True)
        if prior != row
    }
    if changed != {"SL-WAYLAND-1_25"}:
        raise ValidationFailure("V146 acquisition change is not exact Wayland-only")
    prior_wayland = next(
        row for row in before_rows if row["source_id"] == "SL-WAYLAND-1_25"
    )
    wayland = next(
        row for row in after_rows if row["source_id"] == "SL-WAYLAND-1_25"
    )
    redirects = wayland.get("redirects", [])
    prior_redirects = prior_wayland.get("redirects", [])
    redirect = redirects[1] if len(redirects) == 2 else {}
    if (
        wayland.get("ordinal") != 38
        or wayland.get("initial_origin") != "https://gitlab.freedesktop.org"
        or wayland.get("initial_path")
        != "/wayland/wayland/-/releases/1.25.0/downloads/wayland-1.25.0.tar.xz"
        or wayland.get("redirect_count") != 2
        or len(redirects) != 2
        or len(prior_redirects) != 1
        or redirects[0] != prior_redirects[0]
        or redirect.get("ordinal") != 1
        or redirect.get("status") != 302
        or redirect.get("source_host") != "gitlab.freedesktop.org"
        or redirect.get("destination_host") != "fsn1.your-objectstorage.com"
        or redirect.get("destination_path")
        != "/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/188c2b7990519dc7c24e3a474a18d3a0/wayland-1.25.0.tar.xz"
        or wayland.get("terminal_host") != "fsn1.your-objectstorage.com"
        or wayland.get("terminal_path") != redirect.get("destination_path")
    ):
        raise ValidationFailure("V146 second exact Wayland redirect identity drift")
    for key in (
        "initial_origin", "initial_path", "expected_size", "sha256",
        "authentication_mode", "authentication_objects", "filename", "version",
    ):
        if wayland.get(key) != prior_wayland.get(key):
            raise ValidationFailure(f"V146 Wayland preserved field drift: {key}")
    go_source = next(
        row
        for row in recipe["acquisition_plan"]["literal_rows"]
        if row["source_id"] == "SL-GO-1_4-MAINTAINED"
    )
    commit = "6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f"
    if (
        go_source.get("ordinal") != 30
        or go_source.get("authentication_mode")
        != "WEBPKI_PLUS_COUNCIL_SHA256_AND_DUAL_UPSTREAM_COMMIT"
        or go_source.get("initial_origin") != "https://github.com"
        or go_source.get("initial_path") != f"/golang/go/archive/{commit}.tar.gz"
        or go_source.get("terminal_host") != "codeload.github.com"
        or go_source.get("terminal_path") != f"/golang/go/tar.gz/{commit}"
        or go_source.get("vcs_repository") != "https://go.googlesource.com/go"
        or go_source.get("vcs_ref") != commit
        or go_source.get("tag_object") != ""
        or go_source.get("peeled_commit") != ""
        or go_source.get("tree") != ""
    ):
        raise ValidationFailure("V146 maintained Go dual-upstream identity drift")
    mrustc = next(row for row in recipe["acquisition_plan"]["literal_rows"] if row["source_id"] == "SL-MRUSTC-0_12_0")
    if mrustc.get("vcs_ref") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" or mrustc.get("peeled_commit") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" or mrustc.get("tree") != "7a2135bf0768053832312e17c2568005f61d9dec":
        raise ValidationFailure("V146 MRustC VCS identity drift")
    for ordinal in (2, 14):
        roles = {
            item["schema_role"]
            for collection in ("inputs", "outputs")
            for item in registry["rows"][ordinal][collection]
            if item["object_kind"] == "RECIPE"
        }
        if roles != {"native-bootstrap-recipe.v24"}:
            raise ValidationFailure("V146 capture consumer recipe role drift")

def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v145_generation(root)))
    _set_generation_identity(generation); _repair_task_contract(generation); _repair_capability(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0: raise ValidationFailure("V146 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v147", "generation": "product-orchestration-v146",
        "phase_nodes": nodes, "phase_edges": edges, "phase_topological_order": order,
        "phase_node_count": len(nodes), "phase_edge_count": len(edges), "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(root, invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100", "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": list(SOURCE_PHASE_IDS), "authority_repair_waiting_external_capability_ids": [CAPABILITY_ID],
        "authority_repair_consumed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "authority_repair_fresh_receipt_required": True,
        "authority_repair_current_task_capture_authorized": False,
        "authority_repair_future_separate_authority_required": True,
        "predecessor_authority_sha256": V145_POINTER_SHA256, "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V146_GENERATION_CACHE, _V146_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V146_GENERATION_CACHE is None or _V146_GENERATION_ROOT != root:
        _V146_GENERATION_CACHE, _V146_GENERATION_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V146_GENERATION_CACHE)


def load_generation(root: Path) -> dict[str, Any]:
    manifest = json.loads((root / ACTIVE_POINTER).read_bytes())
    return {
        "generation": manifest["generation"], "task_graph": json.loads((root / OUTPUT_ORDER[0]).read_bytes()),
        "task_io": json.loads((root / OUTPUT_ORDER[1]).read_bytes()), "capabilities": json.loads((root / OUTPUT_ORDER[2]).read_bytes()),
        "evidence": json.loads((root / OUTPUT_ORDER[3]).read_bytes()), "proof_modules": json.loads((root / OUTPUT_ORDER[4]).read_bytes()),
        "proof_cases": json.loads((root / OUTPUT_ORDER[5]).read_bytes()), "invalidation": json.loads((root / OUTPUT_ORDER[6]).read_bytes()),
        "coverage": json.loads((root / OUTPUT_ORDER[7]).read_bytes()), "local_output_catalog": json.loads((root / OUTPUT_ORDER[8]).read_bytes()),
        "scoped_proof_cases": json.loads((root / SCOPED_PROOF_CASES_PATH).read_bytes()), "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"], "promotion_policy": manifest["promotion_policy"],
    }


def _validate_repair(root: Path, generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"]); commands = {row["id"]: row for row in task["commands"]}
    for command_id, argv in {"V1-000A.tdd.0": TDD_0, "V1-000A.tdd.1": TDD_1, "V1-000A.tdd.2": TDD_2, "V1-000A.tdd.3": TDD_3}.items():
        if commands[command_id]["argv"] != argv: raise ValidationFailure(f"V146 {command_id} repair drift")
    if commands["V1-000A.tdd.1"]["environment_refs"] != ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"] or commands["V1-000A.tdd.2"]["environment_refs"] != ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"] or commands["V1-000A.tdd.3"]["environment_refs"]:
        raise ValidationFailure("V146 capture environment binding drift")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != FOCUSED or "any consumed HOST_I receipt" not in detail["forbidden"] or "V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32/V33/V34/V35/V36/V37/V38" not in detail["done"]:
        raise ValidationFailure("V146 V1-000A task detail drift")
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if capability["kind"] != "two-site-fd-only-literal-source-capture" or "no proxy" not in capability["dispatch_requirement"] or capability["receipt_binding"] != ["site_id", "independence_domain", "destination_set_sha256", "recipe_id", "command_registry_id", "network_policy", "credential_absence_proof", "repository_absence_proof", "single_dns_resolution"]:
        raise ValidationFailure("V146 source-capture capability repair drift")
    transition = generation["transition_policy"]
    if transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE or transition.get("authority_repair_root_phase_ids") != list(SOURCE_PHASE_IDS) or transition.get("authority_repair_waiting_external_capability_ids") != [CAPABILITY_ID] or transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS or transition.get("authority_repair_fresh_receipt_required") is not True or transition.get("authority_repair_current_task_capture_authorized") is not False or transition.get("authority_repair_future_separate_authority_required") is not True:
        raise ValidationFailure("V146 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues: raise ValidationFailure("V146 selector identity mismatch: " + ", ".join(selector_issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches: raise ValidationFailure("V146 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation); _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]: raise ValidationFailure(f"V146 {key} digest closure drift")
    predecessor = load_v145_generation(ROOT)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V146 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v145_snapshot(root)
    if generation.get("generation") != "product-orchestration-v146": raise ValidationFailure("V146 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v146", "task_io": "tetra.v1.roadmap.task-io.v146",
        "capabilities": "tetra.v1.external-capabilities.v142",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v142",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v146", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v146",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v142",
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema or generation[key].get("generation") != "product-orchestration-v146":
            raise ValidationFailure(f"V146 {key} identity mismatch")
    _validate_repair(root, generation); _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"]); invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if invalidation.get("schema") != "tetra.v1.invalidation-graph.v147" or invalidation.get("phase_nodes") != nodes or invalidation.get("phase_edges") != edges or invalidation.get("phase_topological_order") != order or invalidation.get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V146 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    if scoped.get("schema") != SCOPED_SCHEMA or scoped.get("generation") != "product-orchestration-v146" or scoped.get("task_case_manifests") != [scoped_manifest]:
        raise ValidationFailure("V146 scoped proof registry drift")
    if generation != _build_generation(root): raise ValidationFailure("V146 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"]["invalidated_phase_ids"]
    return {
        "ready_phase_count": 0, "next_ready_phase": NEXT_READY_PHASE, "repository_local_phase_ids": [],
        "waiting_external_capability_ids": [CAPABILITY_ID], "proof_ref_mismatch_count": 0,
        "selector_identity_mismatch_count": 0, "expanded_proof_case_count": generation["proof_cases"]["expanded_case_count"],
        "repair_row_count": len(REPAIR_ROWS), "invalidated_phase_count": len(invalidated), "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS), "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V146 Wayland second exact redirect recovery\n\n"
        "V146 preserves immutable V145 and all twenty-eight consumed HOST_I attempts.\n"
        "The V145 Intel attempt reached `SL-WAYLAND-1_25`, emitted the exact sanitized\n"
        "second status-302 source and object-storage destination tuple, and failed closed.\n"
        "The V145 receipt is consumed. V146 advances Native V37 to V38, recipe V23 to\n"
        "V24, registry V22 to V23, and the output roots. Only the Wayland archive row\n"
        "gains the exact observed second redirect and terminal host/path. No second\n"
        "capture is authorized here.\n"
        "A future capture needs separate Product V146 authority and one fresh receipt.\n"
        "AMD waits for Intel success. V1-000A evidence waits for the external capability.\n"
        "No external publication is authorized.\n"
    )

def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root); validate_generation(root, generation); values: dict[str, bytes] = {}
    keys = ("task_graph", "task_io", "capabilities", "evidence", "proof_modules", "proof_cases", "invalidation", "coverage", "local_output_catalog")
    for index, key in enumerate(keys): values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v146", "generation": "product-orchestration-v146", "active_pointer": ACTIVE_POINTER,
        "entries": [{"path": path, "kind": "FILE", "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"} for path in registry_paths],
    }, canonical=True)
    output_rows = [{"task_id": row["task_id"], "locator": row["locator"], "availability_phase": row["availability_phase"], "owner": row["task_id"]} for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({"schema": "tetra.v1.roadmap.output-content-registry.v142", "generation": "product-orchestration-v146", "rows": output_rows, "row_count": len(output_rows)}, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode(); values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [{"path": path, "bytes_u64": str((root / path).stat().st_size), "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({"schema": "tetra.v1.roadmap.generation-closure.v141", "generation": "product-orchestration-v146", "members": closure_members, "member_count": len(closure_members), "source_rows": source_rows, "source_row_count": len(source_rows)}, canonical=True)
    content_rows = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(b"tetra-product-orchestration-v146\0" + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v146", "manifest_version": 146,
        "generation": "product-orchestration-v146", "active": True,
        "predecessor": {"path": V145_POINTER, "sha256": V145_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
        "native_authority": generation["native_authority"], "content_rows": content_rows, "content_row_count": len(content_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows), "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST", "transition_policy": generation["transition_policy"], "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER: raise ValidationFailure("partial or reordered V146 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]: continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True): raise ValidationFailure(f"noncanonical V146 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {"path": path, "bytes_u64": str(len(outputs[path])), "sha256": hashlib.sha256(outputs[path]).hexdigest()}:
            raise ValidationFailure(f"mixed or stale V146 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V146 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True); outputs = _render_outputs(root); _validate_output_bytes(root, outputs)
    output_count = len(outputs); generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("authoritative V146 successor differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists(): raise ValidationFailure("pending V146 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v146-stage-", dir=root)); backups = stage / "backups"; backups.mkdir(); published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_bytes(data)
        journal.write_bytes(_json_bytes({"schema": "tetra.v1.product-orchestration-transaction.v1", "state": "PREPARED", "output_order": list(OUTPUT_ORDER), "active_pointer": ACTIVE_POINTER}, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists(): shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True); os.replace(stage / "outputs" / path, destination); published.append(path)
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("published V146 member differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation); journal.unlink()
        return {"mode": "write", "status": "published", "output_count": output_count, "generation_sha256": generation_sha256}
    except BaseException:
        for path in reversed(published):
            index = OUTPUT_ORDER.index(path); destination = root / path; backup = backups / str(index)
            if backup.exists(): os.replace(backup, destination)
            elif destination.exists(): destination.unlink()
        if journal.exists(): journal.unlink()
        raise
    finally: shutil.rmtree(stage, ignore_errors=True)


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Product Orchestration V146 Wayland redirect diagnostic recovery authority renderer"
    )
    modes = parser.add_mutually_exclusive_group(); modes.add_argument("--check", action="store_true"); modes.add_argument("--write", action="store_true"); modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try: result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v146: {error}", file=os.sys.stderr); return 1
    print(json.dumps(result, sort_keys=True)); return 0


if __name__ == "__main__": raise SystemExit(main())
