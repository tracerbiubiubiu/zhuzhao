// Synthetic loopback browser scenarios for the reference-assets directory page.
// Drives one exclusive headless Chrome over CDP against the in-process mock
// server started by reference_assets_page_browser_test.go. Every auth, session,
// source and result response is synthetic; no real service is contacted.
//
// usage: node reference_assets_browser_check.mjs --base URL --report FILE --evidence DIR
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawn} from 'node:child_process';
import {readdirSync, mkdtempSync, writeFileSync} from 'node:fs';

const args = process.argv.slice(2);
function argValue(name) {
  const at = args.indexOf('--' + name);
  return at >= 0 ? args[at + 1] : '';
}
const base = argValue('base').replace(/\/$/, '');
const reportPath = argValue('report');
const evidenceDir = argValue('evidence') || mkdtempSync(path.join(os.tmpdir(), 'x03-evidence-'));
fs.mkdirSync(evidenceDir, {recursive: true});
if (!base || !reportPath) {
  console.error('missing --base or --report');
  process.exit(2);
}

function findChrome() {
  const candidates = [];
  if (process.env.X03_CHROME_BIN) candidates.push(process.env.X03_CHROME_BIN);
  if (process.platform === 'darwin') {
    candidates.push('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome');
    const cache = path.join(os.homedir(), 'Library/Caches/ms-playwright');
    for (const entry of safe.readdir(cache)) {
      if (entry.startsWith('chromium-')) {
        for (const mid of ['chrome-mac-arm64', 'chrome-mac', 'chrome-mac-x64']) {
          candidates.push(path.join(cache, entry, mid, 'Chromium.app/Contents/MacOS/Chromium'));
        }
      }
      if (entry.startsWith('chromium_headless_shell-')) {
        for (const sub of safe.readdir(path.join(cache, entry))) {
          candidates.push(path.join(cache, entry, sub, 'headless_shell'));
        }
      }
    }
  }
  return candidates.find(p => {
    try { fs.accessSync(p, fs.constants.X_OK); return true; } catch { return false; }
  });
}
const safe = {
  readdir(dir) {
    try { return readdirSync(dir); } catch { return []; }
  },
};

const chromeBin = findChrome();
if (!chromeBin) {
  console.error('no Chrome/Chromium binary found (set X03_CHROME_BIN)');
  process.exit(2);
}

let nextID = 1;
const pending = new Map();
const eventWaiters = [];

const profileDir = mkdtempSync(path.join(os.tmpdir(), 'x03-chrome-profile-'));
let ws = null;
// Declared before the bootstrap try so the bootstrap failure path can hand a
// real teardown verdict to finish() without touching a not-yet-initialized
// binding.
let teardownResult = null;
const chrome = spawn(chromeBin, [
  '--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profileDir}`,
  '--no-first-run', '--no-default-browser-check', '--disable-extensions',
  '--disable-features=Translate,BackingBrowserCache', '--window-size=1440,1000', 'about:blank',
], {stdio: ['ignore', 'pipe', 'pipe']});
const chromePID = chrome.pid ?? null;

let wsBrowserURL = '';
let spawnFailure = null;
const stderrTail = [];
let exitStatus = null;   // recorded only from a real exit event
chrome.on('error', error => { spawnFailure = new Error(`chrome spawn failed: ${error.message}`); });
chrome.stderr.on('data', chunk => {
  stderrTail.push(String(chunk));
  if (stderrTail.length > 40) stderrTail.shift();
  const match = String(chunk).match(/DevTools listening on (ws:\/\/\S+)/);
  if (match && !wsBrowserURL) wsBrowserURL = match[1];
});
// Spawn failures (e.g. a bad shebang) emit 'error' and never 'exit'; both
// paths must unbind the cleanup wait, with a bound so neither hangs it. Only
// a real exit observation counts as exited - an error callback is not an
// exit, with or without a kill in between.
const chromeExit = new Promise(resolve => {
  let settled = false;
  const settle = observation => { if (!settled) { settled = true; resolve(observation); } };
  chrome.on('exit', (code, signal) => { exitStatus = {code, signal}; settle({observed: true, code, signal}); });
  chrome.on('error', () => setTimeout(() => settle({observed: false}), 500));
});

// Bounded teardown shared by the bootstrap failure path and the main finally.
const shutdownChrome = async () => {
  try { ws?.close(); } catch {}
  for (const entry of pending.values()) entry.reject(new Error('devtools websocket closed'));
  pending.clear();
  // Terminate only a process we actually started and that has not already
  // exited; an unconfirmed kill keeps its evidence on this pid and profile
  // and never widens the kill or cleanup scope.
  if (chromePID !== null && exitStatus === null) {
    try { chrome.kill(); } catch {}
  }
  const verdictFor = observation =>
    observation?.observed ? 'exited' : chromePID !== null ? 'unconfirmed' : 'not_started';
  const outcome = await Promise.race([
    chromeExit.then(verdictFor),
    new Promise(r => setTimeout(() => r(chromePID !== null ? 'unconfirmed' : 'not_started'), 2000)),
  ]);
  if (outcome === 'exited') console.log(`teardown: chrome process exit observed (pid ${chromePID ?? 'n/a'}, status ${JSON.stringify(exitStatus)})`);
  else if (outcome === 'not_started') console.log('teardown: chrome never started; nothing to terminate');
  else console.error(`teardown: chrome exit unconfirmed within 2s; evidence limited to own pid ${chromePID ?? 'n/a'} and profile ${profileDir} (binary ${chromeBin})`);
  let profileError = null;
  try {
    fs.rmSync(profileDir, {recursive: true, force: true});
  } catch (rmError) {
    profileError = rmError.message;
    console.error(`teardown: profile cleanup failed for ${profileDir}: ${rmError.message}`);
  }
  return {outcome, profileError, exitStatus};
};

try {
  const devtoolsURL = await new Promise((resolve, reject) => {
    const started = Date.now();
    const timer = setInterval(() => {
      if (spawnFailure) { clearInterval(timer); reject(spawnFailure); }
      else if (wsBrowserURL) { clearInterval(timer); resolve(wsBrowserURL); }
      else if (Date.now() - started > 15000) { clearInterval(timer); reject(new Error('chrome devtools endpoint timeout: ' + stderrTail.join(''))); }
    }, 100);
  });
  const httpBase = new URL(devtoolsURL.replace('ws://', 'http://')).origin;
  const target = await (await fetch(`${httpBase}/json/new?about:blank`, {method: 'PUT', signal: AbortSignal.timeout(5000)})).json();
  ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('devtools websocket open timeout')), 5000);
    ws.onopen = () => { clearTimeout(timer); resolve(); };
    ws.onerror = () => { clearTimeout(timer); reject(new Error('devtools websocket failed')); };
  });
} catch (bootstrapFailure) {
  // Report path is valid by construction (created before the driver runs);
  // keep the dedicated bootstrap exit 2 while naming the phase and reason.
  teardownResult = await shutdownChrome();
  finish({
    pass: false,
    phase: 'bootstrap',
    reason: `${bootstrapFailure.message}; chrome=${chromeBin} stderr=${stderrTail.join('')}`,
    teardownResult,
  });
}
// A mid-run devtools close OR error is terminal: reject every pending call
// and make subsequent sends fail immediately so the main finally can run —
// a clean close must not strand in-flight calls any more than an error.
let wsTerminal = false;
const failWebSocket = () => {
  if (wsTerminal) return;
  wsTerminal = true;
  for (const entry of pending.values()) entry.reject(new Error('devtools websocket closed'));
  pending.clear();
};
ws.addEventListener('error', failWebSocket);
ws.addEventListener('close', failWebSocket);

ws.onmessage = message => {
  const data = JSON.parse(message.data);
  if (data.id && pending.has(data.id)) {
    const entry = pending.get(data.id);
    if (data.error) entry.reject(new Error(`${data.error.message} (${data.error.code}) for #${data.id}`));
    else entry.resolve(data.result);
    return;
  }
  for (let at = eventWaiters.length - 1; at >= 0; at -= 1) {
    if (eventWaiters[at].method === data.method) {
      eventWaiters[at].resolve(data.params);
      eventWaiters.splice(at, 1);
    }
  }
};
// A single CDP call waits at most this long for its reply before the entry
// releases itself; replies, protocol errors, send throws, the timeout and
// connection termination all settle through the same guarded path, so an
// unanswered call can never pile up into an indefinite hang.
const sendTimeoutMS = 15000;
function send(method, params = {}) {
  if (wsTerminal || !ws || ws.readyState !== WebSocket.OPEN) {
    return Promise.reject(new Error('devtools websocket not open'));
  }
  const id = nextID += 1;
  let settled = false;
  let timer = null;
  const settle = (call, value) => {
    if (settled) return;
    settled = true;
    if (timer) { clearTimeout(timer); timer = null; }
    pending.delete(id);
    call(value);
  };
  let resolveResult, rejectResult;
  const promise = new Promise((resolve, reject) => { resolveResult = resolve; rejectResult = reject; });
  const entry = {
    resolve: value => settle(resolveResult, value),
    reject: error => settle(rejectResult, error),
  };
  timer = setTimeout(() => settle(rejectResult, new Error(`devtools call timeout: ${method}`)), sendTimeoutMS);
  pending.set(id, entry);
  try {
    ws.send(JSON.stringify({id, method, params}));
  } catch (sendError) {
    settle(rejectResult, sendError instanceof Error ? sendError : new Error(String(sendError)));
  }
  promise.cancel = reason => settle(rejectResult, reason ?? new Error('cancelled'));
  return promise;
}
function waitEvent(method, timeout = 10000) {
  let resolveResult, rejectResult;
  const promise = new Promise((resolve, reject) => { resolveResult = resolve; rejectResult = reject; });
  let settled = false;
  let timer = null;
  let waiter = null;
  const settle = (call, value) => {
    if (settled) return;
    settled = true;
    if (timer) { clearTimeout(timer); timer = null; }
    if (waiter) {
      const at = eventWaiters.indexOf(waiter);
      if (at >= 0) eventWaiters.splice(at, 1);
    }
    call(value);
  };
  timer = setTimeout(() => settle(rejectResult, new Error(`event timeout: ${method}`)), timeout);
  waiter = {method, resolve: params => settle(resolveResult, params)};
  eventWaiters.push(waiter);
  promise.cancel = reason => settle(rejectResult, reason ?? new Error(`cancelled: ${method}`));
  return promise;
}
async function evalJs(expression) {
  const result = await send('Runtime.evaluate', {expression, returnByValue: true, awaitPromise: true});
  if (result.exceptionDetails) {
    throw new Error('page eval failed: ' + JSON.stringify(result.exceptionDetails.exception?.description || result.exceptionDetails.text));
  }
  return result.result.value;
}
async function poll(desc, fn, timeout = 6000) {
  const deadline = Date.now() + timeout;
  let last;
  while (Date.now() < deadline) {
    last = await fn();
    if (last) return last;
    await new Promise(r => setTimeout(r, 80));
  }
  let state = '';
  try {
    state = ' message=' + JSON.stringify(await messageText()) +
      ' busy=' + JSON.stringify(await evalJs(`document.getElementById('query-form').getAttribute('aria-busy')`)) +
      ' hits=' + await hits();
  } catch {}
  throw new Error(`timeout waiting for ${desc} (last=${JSON.stringify(last)})${state}`);
}
async function navigate(url) {
  // The command and the load event succeed or fail jointly: the load waiter
  // is registered before sending and both promises get their rejection
  // handlers synchronously. The first failure cancels the other side
  // (releasing its pending entry and timers) and the original error surfaces.
  const load = waitEvent('Page.loadEventFired');
  load.catch(() => {});
  const command = send('Page.navigate', {url});
  command.catch(() => {});
  try {
    await Promise.all([command, load]);
  } catch (firstError) {
    command.cancel?.(new Error('navigate cancelled'));
    load.cancel?.(new Error('navigate cancelled'));
    await Promise.allSettled([command, load]);
    throw firstError;
  }
  await poll('page scripts ready', () => evalJs(`document.readyState === 'complete' && !!document.getElementById('signin-form')`));
}
async function setViewport(width, height) {
  await send('Emulation.setDeviceMetricsOverride', {width, height, deviceScaleFactor: 1, mobile: false});
}
async function setScheme(value) {
  await send('Emulation.setEmulatedMedia', {features: [{name: 'prefers-color-scheme', value}]});
}
async function screenshot(name) {
  const shot = await send('Page.captureScreenshot', {format: 'png'});
  writeFileSync(path.join(evidenceDir, name), Buffer.from(shot.data, 'base64'));
}
async function clickAt(selector) {
  const box = await evalJs(`(() => { const el = document.querySelector(${JSON.stringify(selector)});
    if (!el) return null; const r = el.getBoundingClientRect();
    const c = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2);
    const hit = c === el || el.contains(c) ? 'ok' : (c ? (c.id || c.tagName) : 'none');
    return {x: r.x + r.width / 2, y: r.y + r.height / 2, hit}; })()`);
  if (!box) throw new Error(`element missing for click: ${selector}`);
  if (box.hit !== 'ok') throw new Error(`click on ${selector} would land on ${box.hit}`);
  for (const type of ['mousePressed', 'mouseReleased']) {
    await send('Input.dispatchMouseEvent', {type, x: box.x, y: box.y, button: 'left', clickCount: 1});
  }
}
async function typeInto(selector, text) {
  await evalJs(`(() => { const el = document.querySelector(${JSON.stringify(selector)});
    el.focus(); if (typeof el.select === 'function') el.select(); })()`);
  await send('Input.insertText', {text});
}
async function pressKey(descriptors) {
  for (const d of descriptors) {
    await send('Input.dispatchKeyEvent', {type: d.type === 'up' ? 'keyUp' : 'keyDown', key: d.key, code: d.code, windowsVirtualKeyCode: d.vk, text: d.text});
  }
}
let logBase = 0;
async function control(payload) {
  const res = await fetch(`${base}/__x03/control`, {method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify(payload)});
  if (!res.ok) throw new Error(`control ${JSON.stringify(payload)} rejected: ${res.status}`);
}
const arm = async (mode, delayMS = 0) => {
  await control({mode, delay_ms: delayMS, reset_hits: true});
  logBase = (await logRecords()).length;
};
const holdNextRead = () => control({gate: 'hold'});
const releaseGate = () => control({action: 'release'});
const newLog = async () => (await logRecords()).slice(logBase);
// Waits for the next completed read after the scenario baseline and returns it.
async function completedRead(desc, nth = 1) {
  return poll(desc, async () => {
    const entries = await newLog();
    return entries.length >= nth ? entries[entries.length - 1] : null;
  });
}
const hits = async () => Number(await (await fetch(`${base}/__x03/hits`)).text());
const logRecords = async () => (await (await fetch(`${base}/__x03/log`)).json()) || [];

async function login(user = 'SYN-001') {
  await poll('sign-in ready', () => evalJs(`!document.getElementById('signin-submit').disabled`));
  await typeInto('#employee-no', user);
  await typeInto('#password', 'synthetic-password');
  await clickAt('#signin-submit');
  await poll('query panel', () => evalJs(`!document.getElementById('query-panel').hidden`));
}
async function applyFilters({org, status = '', size = '20'}) {
  await typeInto('#org-refs', org);
  if (status) {
    await evalJs(`(() => { const s = document.getElementById('status-filter'); s.value = ${JSON.stringify(status)};
      s.dispatchEvent(new Event('change', {bubbles: true})); })()`);
  }
  if (size !== '20') {
    await evalJs(`(() => { const p = document.getElementById('page-size'); p.value = ${JSON.stringify(size)};
      p.dispatchEvent(new Event('input', {bubbles: true})); })()`);
  }
}
const activeID = () => evalJs(`document.activeElement ? (document.activeElement.id || document.activeElement.tagName) : 'none'`);
const rowText = () => evalJs(`Array.from(document.querySelectorAll('#rows tr')).map(tr => Array.from(tr.cells).map(td => td.textContent))`);
const messageText = () => evalJs(`document.getElementById('query-message').textContent`);
const sourceText = () => evalJs(`document.getElementById('source-info').textContent`);

const scenarios = [];
function scenario(name, fn) { scenarios.push({name, fn}); }

scenario('auth gate blocks reads until explicit apply', async () => {
  await arm('page1');
  await navigate(`${base}/extensions/reference-assets`);
  if (await evalJs(`document.getElementById('query-panel').hidden === false`)) throw new Error('query panel visible before login');
  if (await hits() !== 0) throw new Error('query fired before login');
  await login();
  if (await hits() !== 0) throw new Error('query fired without explicit apply');
  await applyFilters({org: '4101', status: 'healthy', size: '25'});
  await new Promise(r => setTimeout(r, 400));
  if (await hits() !== 0) throw new Error('draft filters triggered a read');
  await clickAt('#query-submit');
  await poll('first read', async () => await hits() === 1);
  const firstRead = await completedRead('first read completes');
  if (firstRead.query !== 'limit=25&owner_org_refs=4101&status=healthy') throw new Error(`applied params wrong: ${firstRead.query}`);
  const rows = await poll('page1 rows', async () => {
    const current = await rowText();
    return current.length === 2 && current[0][1] === '车间一号网关' ? current : null;
  });
  if (!(await messageText()).includes('本页显示 2 条资产')) throw new Error('page count message missing');
  if (await evalJs(`document.getElementById('next-page').hidden`)) throw new Error('next page hidden despite cursor');
  if (await activeID() !== 'results') throw new Error(`focus after render is ${await activeID()}, expected results`);
});

scenario('status, stale, no-observation and long Chinese names', async () => {
  await arm('rows');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4201'});
  await clickAt('#query-submit');
  await poll('rows render', async () => (await rowText()).length === 4);
  const rows = await rowText();
  const byID = Object.fromEntries(rows.map(r => [r[0], r]));
  if (byID['420101'][4] !== '正常' || byID['420101'][6] !== '当前') throw new Error(`healthy row wrong: ${byID['420101']}`);
  if (byID['420102'][4] !== '不可用') throw new Error(`down row status: ${byID['420102'][4]}`);
  if (byID['420103'][4] !== '未知' || byID['420103'][5] !== '无观测' || byID['420103'][6] !== '未知') throw new Error(`unknown row: ${byID['420103']}`);
  if (byID['420104'][6] !== '陈旧') throw new Error(`stale freshness: ${byID['420104'][6]}`);
  if (byID['420101'][1].length < 15) throw new Error('long Chinese name not rendered');
  const source = await sourceText();
  if (!source.includes('源观测时刻') || !source.includes('页面获取时刻')) throw new Error(`source times not separated: ${source}`);
  const observed = source.match(/源观测时刻\s+(.+?)(?:\s*·|$)/)?.[1] || '';
  const fetched = source.match(/页面获取时刻\s+(.+)$/)?.[1] || '';
  if (!observed || !fetched || observed === fetched) throw new Error(`observation and fetch times must differ: ${source}`);
  const overflow = await evalJs(`(() => { const r = document.getElementById('results');
    return {inner: r.scrollWidth > r.clientWidth, page: document.body.scrollWidth <= window.innerWidth + 1}; })()`);
  if (!overflow.inner) throw new Error('wide table does not scroll inside the results container');
  if (!overflow.page) throw new Error('page itself scrolls horizontally');
  await screenshot('1440-light-rows.png');
});

scenario('pagination reuses applied filters and keeps focus on last page', async () => {
  await arm('page1');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4101'});
  await clickAt('#query-submit');
  await poll('page1 rows', async () => (await rowText()).length === 2);
  await typeInto('#org-refs', '999999');
  await clickAt('#next-page');
  await poll('second read', async () => await hits() === 2);
  const cursorRead = await completedRead('cursor read completes');
  if (cursorRead.query !== 'limit=20&owner_org_refs=4101&cursor=synthetic-cursor-page-2') throw new Error(`cursor page ignored applied filters: ${cursorRead.query}`);
  const rows = await poll('page2 rows', async () => {
    const current = await rowText();
    return current.length === 1 && current[0][1] === '车间三号摄像头' ? current : null;
  });
  if (!(await messageText()).includes('已是最后一页')) throw new Error('last page hint missing');
  if (!await evalJs(`document.getElementById('next-page').hidden`)) throw new Error('next page still visible on last page');
  if (await activeID() !== 'results') throw new Error(`focus lost on last page: ${await activeID()}`);
});

scenario('page-2 failure offers explicit retry that ignores drafts', async () => {
  await arm('page1');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4101', status: 'healthy'});
  await clickAt('#query-submit');
  await poll('page1 rows', async () => (await rowText()).length === 2);
  await control({mode: '503'});
  await clickAt('#next-page');
  await poll('page-2 failure message', async () => (await messageText()).includes('数据源暂不可用'));
  if (await evalJs(`document.querySelectorAll('#rows tr').length`)) throw new Error('failed page left rows behind');
  if (await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('explicit retry missing after transient page-2 failure');
  if (await activeID() !== 'retry-read') throw new Error(`focus after page-2 failure is ${await activeID()}, expected retry`);
  await applyFilters({org: '999999', status: 'degraded'});
  await control({mode: 'page1'});
  const beforeRetry = await hits();
  await clickAt('#retry-read');
  await poll('retry read', async () => await hits() === beforeRetry + 1);
  const retryRead = await completedRead('retry read completes', 2);
  if (retryRead.query !== 'limit=20&owner_org_refs=4101&status=healthy&cursor=synthetic-cursor-page-2') throw new Error(`retry ignored the failed request params: ${retryRead.query}`);
  await poll('page-2 restored', async () => {
    const current = await rowText();
    return current.length === 1 && current[0][1] === '车间三号摄像头' ? current : null;
  });
  if (!(await messageText()).includes('已是最后一页')) throw new Error('retry lost the last-page hint');
  if (!await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('retry button not cleared after success');
  if (await activeID() !== 'results') throw new Error(`focus after retry render is ${await activeID()}`);
  // Degradation interplay: an invalid local submission must clear the armed
  // retry (button gone, no request fired) while keeping the invalid message.
  await control({mode: '503'});
  await applyFilters({org: '4101', status: 'healthy'});
  await clickAt('#query-submit');
  await poll('retry re-armed after fresh failure', async () => !await evalJs(`document.getElementById('retry-read').hidden`));
  const beforeInvalid = await hits();
  await typeInto('#org-refs', 'not-a-number');
  await clickAt('#query-submit');
  await poll('invalid message shown', async () => (await messageText()).includes('请输入有效的组织 ID'));
  if (await hits() !== beforeInvalid) throw new Error('invalid submission fired a request');
  if (!await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('invalid submission kept the retry button');
  // The legal same-page retry is covered earlier in this scenario. Here the
  // draft must first be restored to a legal value: the fixture mode switch
  // alone fires nothing, and only the legal resubmit reads and renders again.
  await control({mode: 'page1'});
  const beforeResubmit = await hits();
  await applyFilters({org: '4101', status: 'healthy'});
  await clickAt('#query-submit');
  await poll('legal resubmit fired', async () => await hits() === beforeResubmit + 1);
  const resubmitQuery = await completedRead('legal resubmit completes', 5);
  if (resubmitQuery.query !== 'limit=20&owner_org_refs=4101&status=healthy') {
    throw new Error(`legal resubmit used wrong params: ${resubmitQuery.query}`);
  }
  await poll('legal resubmit renders', async () => (await rowText()).length === 2);
});

scenario('transient 503 keeps last success only for the same scope', async () => {
  await arm('page1');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4101'});
  await clickAt('#query-submit');
  await poll('rows visible', async () => (await rowText()).length === 2);
  const keepRows = await rowText();
  const source = await sourceText();
  const fetched = source.match(/页面获取时刻\s+(.+)$/)?.[1] || '';
  if (!fetched) throw new Error(`fetch time missing: ${source}`);
  await control({mode: '503'});
  await clickAt('#query-submit');
  await poll('stale notice', async () => (await messageText()).includes('已保留'));
  if (!(await messageText()).includes(fetched)) throw new Error('stale notice lacks original fetch time');
  if (!(await messageText()).includes('可能已过期')) throw new Error('stale notice lacks expiry hint');
  if (JSON.stringify(await rowText()) !== JSON.stringify(keepRows)) throw new Error('rows dropped on same-scope transient failure');
  if (!await evalJs(`!document.getElementById('results').hidden`)) throw new Error('results hidden on same-scope transient failure');
  if (await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('explicit retry missing after same-scope 503');
  await control({mode: 'page1'});
  const beforeSameScopeRetry = await hits();
  await clickAt('#retry-read');
  // Rows stay visible through the retained refresh, so wait for the read to
  // actually finish instead of counting rows.
  await poll('same-scope retry completes', async () =>
    await hits() === beforeSameScopeRetry + 1 &&
    (await evalJs(`document.getElementById('query-form').getAttribute('aria-busy')`)) === null);
  if (JSON.stringify(await rowText()) !== JSON.stringify(keepRows)) throw new Error('retry render lost the kept rows');
  if (!await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('retry button not cleared after success');
  await control({mode: '503'});
  await applyFilters({org: '4103'});
  await clickAt('#query-submit');
  await poll('different scope failure', async () => (await messageText()).includes('数据源暂不可用'));
  const cleared = await evalJs(`document.getElementById('results').hidden && document.querySelectorAll('#rows tr').length === 0`);
  if (!cleared) throw new Error('old rows survived a different-scope failure');
  if (await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('explicit retry missing after different-scope 503');
  await arm('page1');
  await clickAt('#query-submit');
  await poll('fresh apply renders', async () => (await rowText()).length === 2);
  if (!await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('explicit apply did not clear the retry offer');
  if (await activeID() !== 'results') throw new Error('focus not restored after retry');
});

scenario('throttled reads keep the visible page with a stale hint', async () => {
  await arm('page1');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4101'});
  await clickAt('#query-submit');
  await poll('rows visible', async () => (await rowText()).length === 2);
  const keepRows = await rowText();
  await control({mode: '429'});
  await clickAt('#query-submit');
  await poll('throttle message', async () => (await messageText()).includes('查询过于频繁'));
  if (!(await messageText()).includes('已保留')) throw new Error('throttle failure dropped the stale hint');
  if (JSON.stringify(await rowText()) !== JSON.stringify(keepRows)) throw new Error('rows dropped on throttled same-scope read');
  if (await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('explicit retry missing after 429');
  if (await activeID() !== 'retry-read') throw new Error(`focus after failure is ${await activeID()}, expected retry button`);
});

scenario('fresh rejections clear previously visible results', async () => {
  await arm('page1');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4101'});
  await clickAt('#query-submit');
  await poll('page1 rows', async () => (await rowText()).length === 2);
  if (!await evalJs(`!document.getElementById('next-page').hidden`)) throw new Error('cursor missing before rejection check');
  await control({mode: '403'});
  await clickAt('#query-submit');
  await poll('403 message', async () => (await messageText()).includes('没有查询权限'));
  if (!await evalJs(`document.getElementById('results').hidden && document.querySelectorAll('#rows tr').length === 0`)) {
    throw new Error('403 kept previously visible rows');
  }
  if (!await evalJs(`document.getElementById('next-page').hidden`)) throw new Error('403 kept the old cursor affordance');
  if (!await evalJs(`document.getElementById('retry-read').hidden`)) throw new Error('403 must not offer a replay of the rejected page');
  if (await activeID() !== 'query-submit') throw new Error(`focus after 403 is ${await activeID()}`);
  await control({mode: 'page1'});
  await clickAt('#query-submit');
  await poll('rows again', async () => (await rowText()).length === 2);
  await control({mode: '409'});
  await clickAt('#next-page');
  await poll('409 message', async () => (await messageText()).includes('分页状态已失效'));
  if (!await evalJs(`document.getElementById('results').hidden && document.getElementById('next-page').hidden`)) {
    throw new Error('409 kept the invalidated page visible');
  }
  await control({mode: '401'});
  await applyFilters({org: '4105'});
  await clickAt('#query-submit');
  await poll('401 returns to sign-in', () => evalJs(`!document.getElementById('signin-panel').hidden`));
  if (!(await evalJs(`document.getElementById('signin-message').textContent`)).includes('会话已失效')) throw new Error('401 message missing');
});

const expectStillOnlyB = async () => {
  // Re-fetched fresh from the DOM every time; never a captured snapshot.
  const rows = await rowText();
  if (rows.length !== 1 || rows[0][0] !== '410201' || rows[0][1] !== '库房门禁') {
    throw new Error(`page does not show only account B rows: ${JSON.stringify(rows)}`);
  }
  if (!(await messageText()).includes('已是最后一页')) {
    throw new Error(`message no longer describes B's last page: ${await messageText()}`);
  }
};

scenario('account swap: held read ends after release and the DOM stays B', async () => {
  await arm('page1');
  await holdNextRead();
  await navigate(`${base}/extensions/reference-assets`);
  await login('SYN-001');
  await applyFilters({org: '4101'});
  await clickAt('#query-submit');
  await poll('read A arrived and is held', async () => await hits() === 1);
  await control({mode: 'singlepage'});
  await clickAt('#clear-session');
  await poll('session cleared', () => evalJs(`!document.getElementById('signin-panel').hidden`));
  await login('SYN-002');
  await applyFilters({org: '4102'});
  await clickAt('#query-submit');
  await poll('account B page renders', async () => {
    const current = await rowText();
    return current.length === 1 && current[0][1] === '库房门禁' ? current : null;
  });
  const bObserved = Date.now();
  await releaseGate();
  const log = await poll('read A path ends after the explicit release', async () => {
    const entries = await newLog();
    return entries.length >= 2 ? entries : null;
  });
  const a = log.find(e => e.account === 'SYN-001');
  const b = log.find(e => e.account === 'SYN-002');
  if (!a || !b) throw new Error(`log missing entries: ${JSON.stringify(log)}`);
  if (!a.held_until_gate) throw new Error(`read A did not wait at the gate: ${JSON.stringify(log)}`);
  if (a.unblocked_by !== 'gate') throw new Error(`read A left the gate without release: ${a.unblocked_by}`);
  if (!a.query.includes('owner_org_refs=4101') || !b.query.includes('owner_org_refs=4102')) {
    throw new Error(`query pairing broken: ${JSON.stringify([a.query, b.query])}`);
  }
  if (a.completed_ms < b.completed_ms) {
    throw new Error(`held read ended before the fresh one: ${JSON.stringify(log.map(e => [e.seq, e.account, e.completed_ms]))}`);
  }
  // Same-millisecond rounding is fine: the gate unblock source ('gate', not
  // 'done') already proves A ended because of the explicit release.
  if (a.completed_ms < bObserved) throw new Error(`read A ended before B presented: a=${a.completed_ms} b=${bObserved}`);
  console.log(`FACT read A: held_until_gate=${a.held_until_gate} server_ended_after_release=true client_canceled=${a.client_canceled} ended_ms=${a.completed_ms} b_presented_ms=${bObserved}`);
  if (!a.client_canceled) throw new Error('browser request for A was not canceled by the session swap');
  if (b.client_canceled) throw new Error('browser request for B unexpectedly canceled');
  // Detector re-reads the DOM after A's path ended; captured snapshots would miss leaks.
  await expectStillOnlyB();
  // Negative control (synthetic, browser-context only): corrupt the DOM the way a
  // leaked late render would and prove the same detector fires, then restore.
  await evalJs(`document.getElementById('rows').insertAdjacentHTML('beforeend',
    '<tr><td>410101</td><td>车间一号网关（A迟到）</td><td>4101</td><td>网关</td><td>正常</td><td>2026/11/30 10:10</td><td>当前</td></tr>')`);
  let detected = false;
  try { await expectStillOnlyB(); } catch { detected = true; }
  if (!detected) throw new Error('negative control escaped: detector missed post-release DOM corruption');
  await evalJs(`document.getElementById('rows').lastElementChild.remove()`);
  await expectStillOnlyB();
});

scenario('empty, source-not-queried and partial pages are discernible', async () => {
  await arm('empty');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4202'});
  await clickAt('#query-submit');
  await poll('empty message', async () => (await messageText()).includes('没有匹配或可见的资产'));
  if (!await evalJs(`document.getElementById('results').hidden`)) throw new Error('empty page rendered a table');
  if (!await evalJs(`document.getElementById('next-page').hidden`)) throw new Error('next page shown without cursor');
  await control({mode: 'not_queried'});
  await applyFilters({org: '4203'});
  await clickAt('#query-submit');
  await poll('not queried info', async () => (await sourceText()).includes('未查询数据源'));
  if (!(await sourceText()).includes('本地判定时刻')) throw new Error('local decision time missing for skipped source');
  if (!(await messageText()).includes('没有匹配或可见的资产')) throw new Error('not-queried count message wrong');
  await arm('partial');
  await applyFilters({org: '4301'});
  await clickAt('#query-submit');
  await poll('partial message', async () => (await messageText()).includes('数据源仅返回部分结果'));
  if (!(await messageText()).includes('本页显示 1 条资产')) throw new Error('partial page count missing');
  if (await evalJs(`document.getElementById('next-page').hidden`)) throw new Error('next page hidden on partial page');
  const beforeTail = await hits();
  await clickAt('#next-page');
  await poll('partial tail read', async () => await hits() === beforeTail + 1);
  await poll('tail message', async () => (await messageText()).includes('没有匹配或可见的资产'));
});

scenario('keyboard flow: tab order, enter submits, focus lands on results', async () => {
  await arm('page1');
  await navigate(`${base}/extensions/reference-assets`);
  await poll('captcha probe ready', () => evalJs(`!document.getElementById('signin-submit').disabled`));
  const focus0 = await activeID();
  await pressKey([{key: 'Tab', code: 'Tab', vk: 9, type: 'down'}, {key: 'Tab', code: 'Tab', vk: 9, type: 'up'}]);
  if (await activeID() !== 'employee-no') throw new Error(`first tab landed on ${await activeID()} (was ${focus0})`);
  await pressKey([{key: 'Tab', code: 'Tab', vk: 9, type: 'down'}, {key: 'Tab', code: 'Tab', vk: 9, type: 'up'}]);
  if (await activeID() !== 'password') throw new Error(`second tab landed on ${await activeID()}`);
  await typeInto('#employee-no', 'SYN-001');
  await typeInto('#password', 'synthetic-password');
  await pressKey([{key: 'Enter', code: 'Enter', vk: 13, type: 'down', text: '\r'}, {key: 'Enter', code: 'Enter', vk: 13, type: 'up'}]);
  await poll('signed in via enter', () => evalJs(`!document.getElementById('query-panel').hidden`));
  if (await activeID() !== 'org-refs') throw new Error(`focus after login is ${await activeID()}, expected org field`);
  await pressKey([{key: 'Enter', code: 'Enter', vk: 13, type: 'down', text: '\r'}, {key: 'Enter', code: 'Enter', vk: 13, type: 'up'}]);
  await poll('default read fired', async () => await hits() === 1);
  const defaultRead = await completedRead('default read completes');
  if (defaultRead.query !== 'limit=20') throw new Error(`default read params wrong: ${defaultRead.query}`);
  await poll('focus on results', async () => await activeID() === 'results');
  await pressKey([{key: 'Tab', code: 'Tab', vk: 9, type: 'down'}, {key: 'Tab', code: 'Tab', vk: 9, type: 'up'}]);
  if (await activeID() !== 'next-page') throw new Error(`tab from results landed on ${await activeID()}`);
});

scenario('narrow 390px keeps filters, capacity and hints visible', async () => {
  await setViewport(390, 844);
  await arm('rows');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4201'});
  await clickAt('#query-submit');
  await poll('rows at 390', async () => (await rowText()).length === 4);
  const visible = await evalJs(`(() => { const onscreen = id => { const el = document.getElementById(id); if (!el) return false;
      const r = el.getBoundingClientRect(); if (r.width <= 0 || r.height <= 0) return false;
      const c = document.elementFromPoint(r.x + r.width / 2, Math.min(r.y + r.height / 2, window.innerHeight - 1));
      return !!c && (el === c || el.contains(c)); };
    return {org: onscreen('org-refs'), size: onscreen('page-size'), submit: onscreen('query-submit'),
      message: onscreen('query-message'), clear: onscreen('clear-session')}; })()`);
  for (const [key, value] of Object.entries(visible)) {
    if (!value) throw new Error(`${key} not visible at 390px`);
  }
  const overflow = await evalJs(`(() => { const r = document.getElementById('results');
    return {inner: r.scrollWidth > r.clientWidth, page: document.body.scrollWidth <= window.innerWidth + 1}; })()`);
  if (!overflow.page) throw new Error('390px page scrolls horizontally');
  if (!overflow.inner) throw new Error('390px table does not keep scrolling inside its container');
  await screenshot('390-light-rows.png');
});

scenario('narrow 390px keeps pagination affordances visible', async () => {
  await setViewport(390, 844);
  await arm('partial');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4301'});
  await clickAt('#query-submit');
  await poll('partial rows at 390', async () => (await messageText()).includes('数据源仅返回部分结果'));
  const visible = await evalJs(`(() => { const onscreen = id => { const el = document.getElementById(id); if (!el) return false;
      const r = el.getBoundingClientRect(); if (r.width <= 0 || r.height <= 0) return false;
      const c = document.elementFromPoint(r.x + r.width / 2, Math.min(r.y + r.height / 2, window.innerHeight - 1));
      return !!c && (el === c || el.contains(c)); };
    return {next: onscreen('next-page'), message: onscreen('query-message')}; })()`);
  for (const [key, value] of Object.entries(visible)) {
    if (!value) throw new Error(`${key} not visible at 390px on partial page`);
  }
  await clickAt('#next-page');
  await poll('tail read at 390', async () => await hits() === 2);
});

scenario('768px layout keeps the same guarantees', async () => {
  await setViewport(768, 1024);
  await arm('rows');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4201'});
  await clickAt('#query-submit');
  await poll('rows at 768', async () => (await rowText()).length === 4);
  const visible = await evalJs(`(() => { const onscreen = id => { const el = document.getElementById(id); if (!el) return false;
      const r = el.getBoundingClientRect(); return r.width > 0 && r.height > 0; };
    return {org: onscreen('org-refs'), size: onscreen('page-size'), submit: onscreen('query-submit'), message: onscreen('query-message')}; })()`);
  for (const [key, value] of Object.entries(visible)) {
    if (!value) throw new Error(`${key} not visible at 768px`);
  }
  if (!await evalJs(`document.body.scrollWidth <= window.innerWidth + 1`)) throw new Error('768px page scrolls horizontally');
  await screenshot('768-light-rows.png');
});

scenario('dark scheme renders both surfaces and keeps readability', async () => {
  await setViewport(1440, 900);
  await setScheme('dark');
  await arm('rows');
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4201'});
  await clickAt('#query-submit');
  await poll('rows in dark', async () => (await rowText()).length === 4);
  const styles = await evalJs(`(() => {
    const pick = sel => { const el = document.querySelector(sel); const s = getComputedStyle(el); return {bg: s.backgroundColor, fg: s.color}; };
    return {scheme: getComputedStyle(document.documentElement).colorScheme, body: pick('body'),
      panel: pick('.panel'), message: pick('#query-message'), heading: pick('h1')}; })()`);
  if (!String(styles.scheme).includes('dark')) throw new Error(`color scheme not dark: ${styles.scheme}`);
  if (styles.body.bg === 'rgb(241, 245, 243)') throw new Error('body still uses the light background in dark mode');
  const luminous = value => value.match(/\d+/g).slice(0, 3).map(Number);
  const dark = luminous(styles.body.bg);
  if (dark.some(ch => ch > 60)) throw new Error(`dark background too light: ${styles.body.bg}`);
  await screenshot('1440-dark-rows.png');
  await setViewport(390, 844);
  await screenshot('390-dark-rows.png');
  await setScheme('light');
  await setViewport(1440, 900);
});

scenario('busy state exposes aria-busy and disables submit during reads', async () => {
  await arm('page1', 500);
  await navigate(`${base}/extensions/reference-assets`);
  await login();
  await applyFilters({org: '4101'});
  await clickAt('#query-submit');
  await poll('aria-busy set', () => evalJs(`document.getElementById('query-form').getAttribute('aria-busy') === 'true'`));
  if (await evalJs(`document.getElementById('query-submit').disabled`) !== true) throw new Error('submit not disabled during read');
  if (!(await messageText()).includes('正在')) throw new Error('progress message missing during read');
  await pressKey([{key: 'Tab', code: 'Tab', vk: 9, type: 'down'}, {key: 'Tab', code: 'Tab', vk: 9, type: 'up'}]);
  if (await activeID() !== 'clear-session') throw new Error(`tab during read landed on ${await activeID()}`);
  await poll('read done', async () => (await rowText()).length === 2);
  if (await activeID() !== 'clear-session') throw new Error(`response stole focus from the user's control: ${await activeID()}`);
  if (await evalJs(`document.getElementById('query-form').getAttribute('aria-busy')`)) throw new Error('aria-busy not cleared');
  if (await evalJs(`document.getElementById('query-submit').disabled`)) throw new Error('submit stayed disabled');
});

const results = [];
let failed = 0;
// Single aggregation point for report writing and the exit code: bootstrap
// keeps exit 2, initialization/scenario/teardown failures exit 1, a fully
// clean run exits 0. Skipped scenarios are never counted as passed.
function finish({pass, failedScenarios = [], scenarios = [], phase = 'scenarios', reason = ''}) {
  const teardownOk = !!teardownResult && teardownResult.outcome === 'exited' && !teardownResult.profileError;
  const teardownDetail = !teardownResult ? 'teardown did not run'
    : teardownOk ? ''
    : teardownResult.profileError ? `profile cleanup failed: ${teardownResult.profileError}`
    : `chrome exit ${teardownResult.outcome ?? 'unknown'} within the teardown bound`;
  const report = {
    pass: pass && teardownOk,
    failed_scenarios: failedScenarios,
    phase,
    reason,
    teardown: {pass: teardownOk, outcome: teardownResult?.outcome ?? 'unknown', detail: teardownDetail},
    scenarios,
    evidence_dir: evidenceDir,
  };
  try {
    writeFileSync(reportPath, JSON.stringify(report, null, 2));
  } catch (writeError) {
    console.error(`report write failed for ${reportPath}: ${writeError.message}`);
  }
  const exitCode = phase === 'bootstrap' ? 2 : pass && teardownOk ? 0 : 1;
  console.log(`report=${reportPath} evidence=${evidenceDir} phase=${phase}${report.pass ? '' : ' FAILED'}${reason ? ` reason=${reason}` : ''}`);
  process.exit(exitCode);
}

let initializationError = '';
let phase = 'initialization';
try {
  try {
    await send('Page.enable');
    await send('Runtime.enable');
    await setViewport(1440, 900);
  } catch (initError) {
    initializationError = String(initError && initError.message || initError);
    console.error(`initialization failed: ${initializationError}`);
  }
  if (!initializationError) {
    phase = 'scenarios';
    for (const {name, fn} of scenarios) {
      try {
        await fn();
        results.push({name, pass: true});
        console.log(`SCENARIO ${name} PASS`);
      } catch (error) {
        failed += 1;
        results.push({name, pass: false, detail: String(error && error.message || error)});
        console.log(`SCENARIO ${name} FAIL ${error && error.message || error}`);
      } finally {
        await setViewport(1440, 900).catch(() => {});
        await setScheme('light').catch(() => {});
      }
    }
  }
} finally {
  teardownResult = await shutdownChrome();
}

finish({
  pass: !initializationError && failed === 0,
  failedScenarios: results.filter(r => !r.pass).map(r => r.name),
  scenarios: results,
  phase: initializationError ? 'initialization' : phase,
  reason: initializationError,
});
