"""Closed RTM v1 Go-source projection; standard library only, no Go execution."""

import hashlib
import re

LINUX = "repo/compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go"
DENIALS = "repo/compiler/internal/runtimeobjecttrust/generated_denials_v1.go"
TARGETS = ("TargetMacOSX64", "TargetWindowsX64", "TargetWasm32WASI", "TargetWasm32Web")


def project(identity, contents):
    if identity not in (LINUX, DENIALS):
        raise ValueError("RTM projection V3: unknown source identity")
    result = bytearray(contents)
    seen = set()
    positions = []

    def mask(block, minimum, first, end):
        literals = list(re.finditer(rb"0x[0-9a-f]{2}", block.group("body")))
        if len(literals) < minimum or end > len(literals):
            raise ValueError("RTM projection V3: byte extent changed")
        residue = re.sub(rb"0x[0-9a-f]{2}", b"", block.group("body"))
        if re.sub(rb"[\s,]", b"", residue):
            raise ValueError("RTM projection V3: noncanonical byte array")
        for literal in literals[first:end]:
            at = block.start("body") + literal.start() + 2
            result[at:at + 2] = b"00"
            positions.extend((at, at + 1))

    if identity == LINUX:
        variables = (
            ("embeddedLinuxX64ManifestBytesV1", rb"\[\]byte", 192, False),
            ("embeddedLinuxX64ManifestDigestV1", rb"\[32\]byte", 32, True),
            ("embeddedLinuxX64GeneratorSourceDigestV1", rb"\[32\]byte", 32, True),
            ("embeddedLinuxX64ProducerSetDigestV1", rb"\[32\]byte", 32, True),
        )
        for name, datatype, minimum, digest in variables:
            pattern = rb"(?m)^var " + name.encode() + rb" = " + datatype
            matches = list(re.finditer(pattern + rb"\{\n(?P<body>.*?)^\}\n", contents, re.S | re.M))
            if len(matches) != 1:
                raise ValueError("RTM projection V3: generated variable changed")
            block = matches[0]
            seen.add(name)
            if digest:
                if len(re.findall(rb"0x[0-9a-f]{2}", block.group("body"))) != 32:
                    raise ValueError("RTM projection V3: digest extent changed")
                mask(block, 32, 0, 32)
            else:
                mask(block, minimum, 64, 96)
                mask(block, minimum, 160, 192)
        expected = 320
    else:
        for name, datatype, digest in (
            ("embeddedDenialManifestBytesV1", rb"\[\]byte", False),
            ("embeddedDenialManifestDigestsV1", rb"\[32\]byte", True),
        ):
            pattern = rb"(?m)^var " + name.encode() + rb" = map\[TargetIDV1\]" + datatype
            maps = list(re.finditer(pattern + rb"\{\n(?P<map>.*?)^\}\n", contents, re.S | re.M))
            if len(maps) != 1:
                raise ValueError("RTM projection V3: denial map changed")
            enclosing = maps[0]
            blocks = list(re.finditer(rb"(?m)^\t(?P<target>\w+): \{\n(?P<body>.*?)^\t\},\n",
                                     contents, re.S | re.M))
            blocks = [b for b in blocks
                      if enclosing.start("map") <= b.start() < enclosing.end("map")]
            if tuple(b.group("target").decode() for b in blocks) != TARGETS:
                raise ValueError("RTM projection V3: denial target order changed")
            for block in blocks:
                want = 32 if digest else 192
                if len(re.findall(rb"0x[0-9a-f]{2}", block.group("body"))) != want:
                    raise ValueError("RTM projection V3: denial byte extent changed")
                if digest:
                    mask(block, 32, 0, 32)
                else:
                    mask(block, 192, 64, 96)
                    mask(block, 192, 160, 192)
        expected = 768
    if len(positions) != expected or len(set(positions)) != expected:
        raise ValueError("RTM projection V3: incomplete digest coverage")
    return bytes(result)


def source_digest(record, contents):
    identity, kind = record["path"], record["kind"]
    selected = identity in (LINUX, DENIALS)
    if selected != (kind == 14):
        raise ValueError("RTM projection V3: projection path/kind changed")
    return hashlib.sha256(project(identity, contents) if selected else contents).hexdigest()
