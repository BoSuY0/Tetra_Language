#!/usr/bin/env node

import fs from "node:fs";
import path from "node:path";

import { buildBaseline, buildDiff, parseAPIDocs } from "./api_diff_report/core.mjs";

function usage() {
  console.error(
    "Usage: node scripts/tools/api_diff_report.mjs --docs <path> " +
      "[--baseline <path>] [--diff-out <path>] [--write-baseline] " +
      "[--enforce <none|no-breaking|no-change>]",
  );
}

function parseArgs(argv) {
  const out = {
    docs: "",
    baseline: "",
    diffOut: "",
    writeBaseline: false,
    enforce: "none",
  };
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    switch (arg) {
      case "--docs":
        out.docs = argv[++i] || "";
        break;
      case "--baseline":
        out.baseline = argv[++i] || "";
        break;
      case "--diff-out":
        out.diffOut = argv[++i] || "";
        break;
      case "--write-baseline":
        out.writeBaseline = true;
        break;
      case "--enforce":
        out.enforce = argv[++i] || "";
        break;
      default:
        throw new Error(`unknown argument: ${arg}`);
    }
  }
  if (!out.docs) {
    throw new Error("--docs is required");
  }
  if (!["none", "no-breaking", "no-change"].includes(out.enforce)) {
    throw new Error(`invalid --enforce mode ${JSON.stringify(out.enforce)}`);
  }
  if (!out.baseline && (out.writeBaseline || out.diffOut || out.enforce !== "none")) {
    throw new Error("--baseline is required when writing or enforcing baseline/diff checks");
  }
  return out;
}

function main() {
  let args;
  try {
    args = parseArgs(process.argv.slice(2));
  } catch (err) {
    usage();
    console.error(String(err.message || err));
    process.exit(2);
  }

  const docsRaw = fs.readFileSync(args.docs, "utf8");
  const parsed = parseAPIDocs(docsRaw);

  if (parsed.metadata.schema !== "tetra.api.v1alpha1") {
    throw new Error(`unsupported API metadata schema ${JSON.stringify(parsed.metadata.schema)}`);
  }
  if (parsed.metadata.api_hash !== parsed.apiSurfaceSHA256) {
    throw new Error(
      `api hash mismatch: metadata=${parsed.metadata.api_hash} computed=${parsed.apiSurfaceSHA256}`,
    );
  }
  if (Number(parsed.metadata.entry_count) !== parsed.symbols.length) {
    throw new Error(
      `entry_count mismatch: metadata=${parsed.metadata.entry_count} ` +
        `parsed=${parsed.symbols.length}`,
    );
  }

  if (args.writeBaseline) {
    const baseline = buildBaseline(parsed, args.docs);
    fs.mkdirSync(path.dirname(args.baseline), { recursive: true });
    fs.writeFileSync(args.baseline, JSON.stringify(baseline, null, 2) + "\n");
  }

  if (!args.baseline) {
    return;
  }

  if (!fs.existsSync(args.baseline)) {
    throw new Error(`baseline not found: ${args.baseline}`);
  }

  const baselineRaw = fs.readFileSync(args.baseline, "utf8");
  const baseline = JSON.parse(baselineRaw);
  if (baseline.schema !== "tetra.api.diff-baseline.v1alpha1") {
    throw new Error(`unsupported baseline schema ${JSON.stringify(baseline.schema)}`);
  }

  const diff = buildDiff(baseline, parsed, args.baseline, args.docs);
  if (args.diffOut) {
    fs.mkdirSync(path.dirname(args.diffOut), { recursive: true });
    fs.writeFileSync(args.diffOut, JSON.stringify(diff, null, 2) + "\n");
  }

  const majorChanges = diff.changes.filter((change) => change.severity === "major").length;
  const totalChanges = diff.summary.added + diff.summary.removed + diff.summary.changed;

  if (args.enforce === "no-breaking" && majorChanges > 0) {
    throw new Error(`API diff enforcement failed (no-breaking): ${majorChanges} major change(s)`);
  }
  if (args.enforce === "no-change" && totalChanges > 0) {
    throw new Error(`API diff enforcement failed (no-change): ${totalChanges} change(s)`);
  }
}

try {
  main();
} catch (err) {
  console.error(String(err.message || err));
  process.exit(1);
}
