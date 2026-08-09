#!/usr/bin/env bash
set -euo pipefail

# Usage: source scripts/release/v1_0/web-smoke/html.sh

write_web_smoke_ui_index_html() {
  cat > "$tmp_dir/index.html" << 'HTML'
<!doctype html>
<html>
  <body>
    <pre id="result">pending</pre>
    <pre id="runtime-trace"></pre>
    <script type="module">
      import { runTetra, instantiateTetra } from './web_smoke.mjs';
      import { runTetra as runMainProbe } from './web_main_probe.mjs';
      import {
        runTetra as runRuntimeProbe,
        instantiateTetra as instantiateRuntimeProbe,
      } from './web_runtime_probe.mjs';
      import { mountTetraUI } from './web_smoke.ui.web.mjs';
      const el = document.getElementById('result');
      const traceEl = document.getElementById('runtime-trace');
      const trace = [];
      const logs = [];
      const originalLog = console.log.bind(console);
      console.log = (...args) => {
        logs.push(args.map(String).join(' '));
        originalLog(...args);
      };
      function mark(name, ok, detail = '') {
        trace.push(`${name}:${ok ? 'ok' : `fail:${detail}`}`);
        traceEl.textContent = trace.join(';');
        if (!ok) {
          throw new Error(`runtime-${name}:${detail}`);
        }
      }
      try {
        const bundle = await mountTetraUI(document.body);
        const supportedSchemas = ['tetra.ui.v1', 'tetra.ui.v0.4.0'];
        if (!bundle || !supportedSchemas.includes(bundle.schema)) {
          throw new Error(`ui-schema:${String(bundle && bundle.schema)}`);
        }
        const host = document.querySelector('[data-tetra-ui="v1"]');
        mark(
          'window-mount',
          typeof window === 'object' && typeof document === 'object',
          'missing browser globals',
        );
        mark(
          'root-mount',
          !!host && document.body.contains(host),
          'missing mounted root',
        );
        const rect = host.getBoundingClientRect();
        const layoutOK =
          rect.width >= 0 &&
          rect.height >= 0 &&
          host.style.minWidth === '320px';
        mark('layout', layoutOK, `rect=${rect.width}x${rect.height}`);
        mark(
          'panel',
          host.getAttribute('data-tetra-widget') === 'panel',
          'missing panel widget',
        );
        const binding = host.querySelector('[data-tetra-binding]');
        const hasBoundText =
          !!binding && host.textContent.includes('Tetra UI Shell');
        mark('text', hasBoundText, 'missing text/binding node');
        const button = host.querySelector('button');
        mark(
          'button',
          !!button && button.textContent.includes('event'),
          'missing button widget',
        );
        const input = host.querySelector('input[data-tetra-widget="input"]');
        mark('input', !!input, 'missing input widget');
        const select = host.querySelector('select[data-tetra-widget="list"]');
        mark('list', !!select, 'missing list/select widget');
        input.focus();
        mark('focus', document.activeElement === input, 'input did not focus');
        input.value = '5';
        input.dispatchEvent(new Event('input', { bubbles: true }));
        mark('input-event', binding.textContent.includes('5'), binding.textContent);
        input.value = '6';
        input.dispatchEvent(new Event('change', { bubbles: true }));
        mark('change', binding.textContent.includes('6'), binding.textContent);
        select.value = 'item-2';
        select.dispatchEvent(new Event('change', { bubbles: true }));
        const selectedItem = host.getAttribute('data-tetra-selected');
        mark('select', selectedItem === 'item-2', selectedItem || 'missing');
        const beforeClick = binding.textContent;
        button.click();
        const clickChanged = binding.textContent !== beforeClick;
        mark('click', clickChanged, `${beforeClick} -> ${binding.textContent}`);
        await Promise.resolve();
        const asyncState = host.getAttribute('data-tetra-async');
        mark('async-command', asyncState === 'complete', asyncState || 'missing');
        await new Promise((resolve) => setTimeout(resolve, 25));
        const timerState = host.getAttribute('data-tetra-timer');
        mark('timer', timerState === 'tick', timerState || 'missing');
        const redrawCount = host.getAttribute('data-tetra-redraw-count') || '0';
        mark('redraw-update', Number.parseInt(redrawCount, 10) >= 3, redrawCount);
        const invalidUIURL = URL.createObjectURL(
          new Blob(['{"schema":"tetra.ui.invalid"}'], {
            type: 'application/json',
          }),
        );
        try {
          await mountTetraUI(document.body, invalidUIURL);
          mark('error-recovery', false, 'missing UI metadata unexpectedly mounted');
        } catch (err) {
          const recoveryError = String(err && err.message ? err.message : err);
          mark('error-recovery', document.body.contains(host), recoveryError);
        } finally {
          URL.revokeObjectURL(invalidUIURL);
        }
        trace.push('ui-event-dispatch:web-command-dispatch');
        const code = await runMainProbe();
        mark('main-exit', code === 0, `exit=${code}`);
        const stdoutStart = logs.length;
        const probeCode = await runRuntimeProbe();
        const sawStdout = logs
          .slice(stdoutStart)
          .some((line) => line.includes('web runtime smoke stdout'));
        mark('stdout', sawStdout, 'missing console output');
        mark('nonzero-exit', probeCode === 7, `exit=${probeCode}`);
        try {
          await runTetra(new URL('./missing-web-smoke.wasm', import.meta.url));
          mark('failure-propagation', false, 'missing module resolved');
        } catch (err) {
          const message = String(err && err.message ? err.message : err);
          const failurePropagated =
            message.includes('fetch failed') || message.includes('404');
          mark('failure-propagation', failurePropagated, message);
        }
        const firstProbe = await instantiateRuntimeProbe();
        const secondProbe = await instantiateRuntimeProbe();
        mark(
          'repeated-instantiation',
          firstProbe &&
            secondProbe &&
            firstProbe.instance &&
            secondProbe.instance &&
            firstProbe.instance !== secondProbe.instance,
          'instances were not distinct',
        );
        const firstMain = await instantiateTetra();
        const mainExports =
          firstMain && firstMain.instance && firstMain.instance.exports;
        mark(
          'main-instantiation',
          mainExports && typeof mainExports.tetra_main === 'function',
          'missing tetra_main',
        );
        const views = Array.isArray(bundle.views) ? bundle.views.length : 0;
        el.textContent = `ok:${code}:ui=${views}:runtime=ok`;
      } catch (err) {
        el.textContent = `error:${String(err)}`;
      } finally {
        traceEl.textContent = trace.join(';');
        console.log = originalLog;
      }
    </script>
  </body>
</html>
HTML
}

write_web_smoke_runtime_index_html() {
  cat > "$tmp_dir/index.html" << 'HTML'
<!doctype html>
<html>
  <body>
    <pre id="result">pending</pre>
    <pre id="runtime-trace"></pre>
    <script type="module">
      import { runTetra, instantiateTetra } from './web_smoke.mjs';
      import { runTetra as runMainProbe } from './web_main_probe.mjs';
      import {
        runTetra as runRuntimeProbe,
        instantiateTetra as instantiateRuntimeProbe,
      } from './web_runtime_probe.mjs';
      const el = document.getElementById('result');
      const traceEl = document.getElementById('runtime-trace');
      const trace = [];
      const logs = [];
      const originalLog = console.log.bind(console);
      console.log = (...args) => {
        logs.push(args.map(String).join(' '));
        originalLog(...args);
      };
      function mark(name, ok, detail = '') {
        trace.push(`${name}:${ok ? 'ok' : `fail:${detail}`}`);
        if (!ok) {
          throw new Error(`runtime-${name}:${detail}`);
        }
      }
      try {
        const code = await runMainProbe();
        mark('main-exit', code === 0, `exit=${code}`);
        const stdoutStart = logs.length;
        const probeCode = await runRuntimeProbe();
        const sawStdout = logs
          .slice(stdoutStart)
          .some((line) => line.includes('web runtime smoke stdout'));
        mark('stdout', sawStdout, 'missing console output');
        mark('nonzero-exit', probeCode === 7, `exit=${probeCode}`);
        try {
          await runTetra(new URL('./missing-web-smoke.wasm', import.meta.url));
          mark('failure-propagation', false, 'missing module resolved');
        } catch (err) {
          const message = String(err && err.message ? err.message : err);
          const failurePropagated =
            message.includes('fetch failed') || message.includes('404');
          mark('failure-propagation', failurePropagated, message);
        }
        const firstProbe = await instantiateRuntimeProbe();
        const secondProbe = await instantiateRuntimeProbe();
        mark(
          'repeated-instantiation',
          firstProbe &&
            secondProbe &&
            firstProbe.instance &&
            secondProbe.instance &&
            firstProbe.instance !== secondProbe.instance,
          'instances were not distinct',
        );
        const firstMain = await instantiateTetra();
        const mainExports =
          firstMain && firstMain.instance && firstMain.instance.exports;
        mark(
          'main-instantiation',
          mainExports && typeof mainExports.tetra_main === 'function',
          'missing tetra_main',
        );
        el.textContent = `ok:${code}:runtime=ok`;
      } catch (err) {
        el.textContent = `error:${String(err)}`;
      } finally {
        traceEl.textContent = trace.join(';');
        console.log = originalLog;
      }
    </script>
  </body>
</html>
HTML
}
