# API Diff Report Tool Internals

This directory contains internal phases for `scripts/tools/api_diff_report.mjs`.
Keep the top-level script as the canonical CLI entry point; modules here are
imported implementation details, not separate commands.
