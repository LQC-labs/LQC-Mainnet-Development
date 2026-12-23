// Local TEST-only consumer benchmark for a fresh Core/PQC SDK JSON envelope.
import { readFile, writeFile } from 'node:fs/promises';
import { performance } from 'node:perf_hooks';
import { parseRecoveryRequestState, recoveryRequestState } from './recovery-request-state.mjs';

const [input, output] = process.argv.slice(2);
if (!input || !output) throw new Error('usage: node perf-test.mjs SDK_ENVELOPE_JSON REPORT_JSON');
const raw = await readFile(input, 'utf8');
const counts = [1, 100, 1000, 10000];
const results = [];
for (const n of counts) {
  const times = [];
  const before = process.memoryUsage();
  for (let i = 0; i < n; i++) {
    const start = performance.now();
    const parsed = parseRecoveryRequestState(raw);
    if (recoveryRequestState(raw).kind !== 'ready' || parsed.revision == null) throw new Error('client rejected Core/PQC SDK envelope');
    times.push(performance.now() - start);
  }
  const after = process.memoryUsage();
  times.sort((a,b)=>a-b);
  const mean = times.reduce((a,b)=>a+b,0)/times.length;
  results.push({count:n,mean_ms:mean,max_ms:times.at(-1),p95_ms:times[Math.ceil(.95*n)-1],heap_used_delta_bytes:after.heapUsed-before.heapUsed,rss_bytes:after.rss});
}
await writeFile(output, JSON.stringify({scope:'local TEST only; Node client parser consuming live Core/PQC SDK envelope',node:process.version,input_bytes:Buffer.byteLength(raw),results},null,2), {mode:0o600,flag:'wx'});
