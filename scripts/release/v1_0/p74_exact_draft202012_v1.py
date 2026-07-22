#!/usr/bin/env python3
"""Bounded offline Draft 2020-12 engine for the closed P74 schema profile.

This module deliberately has no URI loader, network hook, package dependency or
ambient schema catalog.  It validates the schema document before applying it
and rejects every keyword outside the exact profile used by the versioned P74
formal-program contract.
"""

from __future__ import annotations

import math
import re
from typing import Any


ENGINE_ID = "tetra.p74.exact-draft2020-12-engine.v1"
DIALECT = "https://json-schema.org/draft/2020-12/schema"
KEYWORD_PROFILE_ID = "tetra.p74.draft2020-12-keyword-profile.v1"
MAX_SCHEMA_DEPTH = 64
MAX_EVALUATION_STEPS = 2_000_000

_KEYWORDS = frozenset(
    {
        "$defs",
        "$id",
        "$ref",
        "$schema",
        "additionalProperties",
        "const",
        "enum",
        "items",
        "maxItems",
        "maxLength",
        "maximum",
        "minItems",
        "minimum",
        "minLength",
        "oneOf",
        "pattern",
        "properties",
        "required",
        "title",
        "type",
        "uniqueItems",
    }
)
_TYPES = frozenset(
    {"array", "boolean", "integer", "null", "number", "object", "string"}
)


class Draft202012Reject(Exception):
    """Typed schema compilation or instance-validation rejection."""


def _is_number(value: Any) -> bool:
    return isinstance(value, (int, float)) and not isinstance(value, bool)


def _json_equal(left: Any, right: Any) -> bool:
    if _is_number(left) and _is_number(right):
        return math.isfinite(left) and math.isfinite(right) and left == right
    if type(left) is not type(right):
        return False
    if isinstance(left, dict):
        return set(left) == set(right) and all(
            _json_equal(left[key], right[key]) for key in left
        )
    if isinstance(left, list):
        return len(left) == len(right) and all(
            _json_equal(a, b) for a, b in zip(left, right, strict=True)
        )
    return left == right


def _json_marker(value: Any) -> Any:
    if value is None:
        return ("null",)
    if isinstance(value, bool):
        return ("boolean", value)
    if _is_number(value):
        if not math.isfinite(value):
            raise Draft202012Reject("non-finite JSON number")
        return ("number", value)
    if isinstance(value, str):
        return ("string", value)
    if isinstance(value, list):
        return ("array", tuple(_json_marker(item) for item in value))
    if isinstance(value, dict):
        return (
            "object",
            tuple(sorted((key, _json_marker(item)) for key, item in value.items())),
        )
    raise Draft202012Reject(f"non-JSON value {type(value).__name__}")


def _pointer_token(raw: str) -> str:
    return raw.replace("~1", "/").replace("~0", "~")


def _instance_type_matches(expected: str, value: Any) -> bool:
    return {
        "array": isinstance(value, list),
        "boolean": isinstance(value, bool),
        "integer": isinstance(value, int) and not isinstance(value, bool),
        "null": value is None,
        "number": _is_number(value),
        "object": isinstance(value, dict),
        "string": isinstance(value, str),
    }[expected]


class _Engine:
    def __init__(self, root: dict[str, Any]) -> None:
        self.root = root
        self.steps = 0

    def step(self, location: str) -> None:
        self.steps += 1
        if self.steps > MAX_EVALUATION_STEPS:
            raise Draft202012Reject(
                f"schema evaluation step limit exceeded at {location}"
            )

    def resolve(self, reference: str) -> dict[str, Any] | bool:
        if reference == "#":
            return self.root
        if not reference.startswith("#/"):
            raise Draft202012Reject(
                f"external or non-pointer schema reference is forbidden: {reference}"
            )
        current: Any = self.root
        for raw in reference[2:].split("/"):
            token = _pointer_token(raw)
            if isinstance(current, dict) and token in current:
                current = current[token]
                continue
            if isinstance(current, list) and token.isascii() and token.isdigit():
                index = int(token, 10)
                if index < len(current):
                    current = current[index]
                    continue
            raise Draft202012Reject(f"unresolved local schema reference: {reference}")
        if not isinstance(current, (dict, bool)):
            raise Draft202012Reject(f"reference does not name a schema: {reference}")
        return current

    def compile_schema(
        self,
        schema: dict[str, Any] | bool,
        location: str = "#",
        depth: int = 0,
    ) -> None:
        self.step(location)
        if depth > MAX_SCHEMA_DEPTH:
            raise Draft202012Reject(f"schema depth exceeds limit at {location}")
        if isinstance(schema, bool):
            return
        if not isinstance(schema, dict):
            raise Draft202012Reject(f"schema is not an object or boolean at {location}")
        unknown = set(schema) - _KEYWORDS
        if unknown:
            raise Draft202012Reject(
                f"unsupported schema keyword(s) at {location}: {sorted(unknown)}"
            )
        if "$schema" in schema and schema["$schema"] != DIALECT:
            raise Draft202012Reject(f"wrong schema dialect at {location}")
        if "$id" in schema and not isinstance(schema["$id"], str):
            raise Draft202012Reject(f"non-string $id at {location}")
        if "title" in schema and not isinstance(schema["title"], str):
            raise Draft202012Reject(f"non-string title at {location}")
        if "$ref" in schema:
            if not isinstance(schema["$ref"], str):
                raise Draft202012Reject(f"non-string $ref at {location}")
            self.resolve(schema["$ref"])
        if "type" in schema and schema["type"] not in _TYPES:
            raise Draft202012Reject(f"unsupported type at {location}")
        if "required" in schema:
            required = schema["required"]
            if (
                not isinstance(required, list)
                or any(not isinstance(item, str) for item in required)
                or len(set(required)) != len(required)
            ):
                raise Draft202012Reject(f"invalid required list at {location}")
        if "properties" in schema:
            properties = schema["properties"]
            if not isinstance(properties, dict) or any(
                not isinstance(key, str) for key in properties
            ):
                raise Draft202012Reject(f"invalid properties at {location}")
            for key, child in properties.items():
                self.compile_schema(child, f"{location}/properties/{key}", depth + 1)
        if "$defs" in schema:
            definitions = schema["$defs"]
            if not isinstance(definitions, dict):
                raise Draft202012Reject(f"invalid $defs at {location}")
            for key, child in definitions.items():
                self.compile_schema(child, f"{location}/$defs/{key}", depth + 1)
        if "additionalProperties" in schema:
            additional = schema["additionalProperties"]
            if not isinstance(additional, (dict, bool)):
                raise Draft202012Reject(
                    f"invalid additionalProperties at {location}"
                )
            if isinstance(additional, dict):
                self.compile_schema(
                    additional,
                    f"{location}/additionalProperties",
                    depth + 1,
                )
        if "items" in schema:
            self.compile_schema(schema["items"], f"{location}/items", depth + 1)
        if "oneOf" in schema:
            alternatives = schema["oneOf"]
            if not isinstance(alternatives, list) or not alternatives:
                raise Draft202012Reject(f"empty or invalid oneOf at {location}")
            for index, child in enumerate(alternatives):
                self.compile_schema(
                    child,
                    f"{location}/oneOf/{index}",
                    depth + 1,
                )
        if "enum" in schema:
            values = schema["enum"]
            if not isinstance(values, list) or not values:
                raise Draft202012Reject(f"empty or invalid enum at {location}")
            markers = [_json_marker(value) for value in values]
            if len(set(markers)) != len(markers):
                raise Draft202012Reject(f"duplicate enum member at {location}")
        for keyword in ("minItems", "maxItems", "minLength", "maxLength"):
            if keyword in schema and (
                not isinstance(schema[keyword], int)
                or isinstance(schema[keyword], bool)
                or schema[keyword] < 0
            ):
                raise Draft202012Reject(f"invalid {keyword} at {location}")
        if (
            "minItems" in schema
            and "maxItems" in schema
            and schema["minItems"] > schema["maxItems"]
        ):
            raise Draft202012Reject(f"inverted item bounds at {location}")
        if (
            "minLength" in schema
            and "maxLength" in schema
            and schema["minLength"] > schema["maxLength"]
        ):
            raise Draft202012Reject(f"inverted string bounds at {location}")
        for keyword in ("minimum", "maximum"):
            if keyword in schema and not _is_number(schema[keyword]):
                raise Draft202012Reject(f"invalid {keyword} at {location}")
        if (
            "minimum" in schema
            and "maximum" in schema
            and schema["minimum"] > schema["maximum"]
        ):
            raise Draft202012Reject(f"inverted numeric bounds at {location}")
        if "uniqueItems" in schema and not isinstance(schema["uniqueItems"], bool):
            raise Draft202012Reject(f"invalid uniqueItems at {location}")
        if "pattern" in schema:
            if not isinstance(schema["pattern"], str):
                raise Draft202012Reject(f"non-string pattern at {location}")
            try:
                re.compile(schema["pattern"])
            except re.error as error:
                raise Draft202012Reject(
                    f"invalid pattern at {location}: {error}"
                ) from error

    def validate(
        self,
        schema: dict[str, Any] | bool,
        instance: Any,
        schema_location: str = "#",
        instance_location: str = "$",
        depth: int = 0,
    ) -> None:
        self.step(f"{schema_location} for {instance_location}")
        if depth > MAX_SCHEMA_DEPTH:
            raise Draft202012Reject(
                f"instance validation depth exceeds limit at {instance_location}"
            )
        if schema is True:
            return
        if schema is False:
            raise Draft202012Reject(f"false schema rejects {instance_location}")
        if "$ref" in schema:
            self.validate(
                self.resolve(schema["$ref"]),
                instance,
                schema["$ref"],
                instance_location,
                depth + 1,
            )
        if "type" in schema and not _instance_type_matches(schema["type"], instance):
            raise Draft202012Reject(
                f"type mismatch at {instance_location}: want {schema['type']}"
            )
        if "const" in schema and not _json_equal(schema["const"], instance):
            raise Draft202012Reject(f"const mismatch at {instance_location}")
        if "enum" in schema and not any(
            _json_equal(candidate, instance) for candidate in schema["enum"]
        ):
            raise Draft202012Reject(f"enum mismatch at {instance_location}")
        if "oneOf" in schema:
            matches = 0
            for index, alternative in enumerate(schema["oneOf"]):
                try:
                    self.validate(
                        alternative,
                        instance,
                        f"{schema_location}/oneOf/{index}",
                        instance_location,
                        depth + 1,
                    )
                except Draft202012Reject:
                    continue
                matches += 1
            if matches != 1:
                raise Draft202012Reject(
                    f"oneOf matched {matches} alternatives at {instance_location}"
                )
        if isinstance(instance, dict):
            required = schema.get("required", [])
            missing = [key for key in required if key not in instance]
            if missing:
                raise Draft202012Reject(
                    f"missing required key(s) at {instance_location}: {missing}"
                )
            properties = schema.get("properties", {})
            for key, value in instance.items():
                if key in properties:
                    self.validate(
                        properties[key],
                        value,
                        f"{schema_location}/properties/{key}",
                        f"{instance_location}/{key}",
                        depth + 1,
                    )
                    continue
                additional = schema.get("additionalProperties", True)
                if additional is False:
                    raise Draft202012Reject(
                        f"additional property {key!r} at {instance_location}"
                    )
                if isinstance(additional, dict):
                    self.validate(
                        additional,
                        value,
                        f"{schema_location}/additionalProperties",
                        f"{instance_location}/{key}",
                        depth + 1,
                    )
        if isinstance(instance, list):
            if len(instance) < schema.get("minItems", 0):
                raise Draft202012Reject(f"minItems mismatch at {instance_location}")
            if "maxItems" in schema and len(instance) > schema["maxItems"]:
                raise Draft202012Reject(f"maxItems mismatch at {instance_location}")
            if schema.get("uniqueItems", False):
                markers = [_json_marker(value) for value in instance]
                if len(set(markers)) != len(markers):
                    raise Draft202012Reject(
                        f"uniqueItems mismatch at {instance_location}"
                    )
            if "items" in schema:
                for index, value in enumerate(instance):
                    self.validate(
                        schema["items"],
                        value,
                        f"{schema_location}/items",
                        f"{instance_location}/{index}",
                        depth + 1,
                    )
        if isinstance(instance, str):
            if len(instance) < schema.get("minLength", 0):
                raise Draft202012Reject(f"minLength mismatch at {instance_location}")
            if "maxLength" in schema and len(instance) > schema["maxLength"]:
                raise Draft202012Reject(f"maxLength mismatch at {instance_location}")
            if "pattern" in schema and re.search(schema["pattern"], instance) is None:
                raise Draft202012Reject(f"pattern mismatch at {instance_location}")
        if _is_number(instance):
            if "minimum" in schema and instance < schema["minimum"]:
                raise Draft202012Reject(f"minimum mismatch at {instance_location}")
            if "maximum" in schema and instance > schema["maximum"]:
                raise Draft202012Reject(f"maximum mismatch at {instance_location}")


def validate_schema_and_instance(
    schema: dict[str, Any],
    instance: Any,
) -> int:
    """Compile the exact offline schema and validate one instance.

    Returns the bounded evaluation-step count for evidence reporting.
    """

    if not isinstance(schema, dict) or schema.get("$schema") != DIALECT:
        raise Draft202012Reject("root is not the exact Draft 2020-12 schema")
    engine = _Engine(schema)
    engine.compile_schema(schema)
    engine.validate(schema, instance)
    return engine.steps
