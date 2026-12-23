// Measures the client parser against an envelope emitted by live Core + SDK TEST code.
import {readFile,writeFile} from 'node:fs/promises';
import {performance} from 'node:perf_hooks';
import {parseTestBatchSDKView} from './batch-state.mjs';
const [input,output]=process.argv.slice(2);if(!input||!output)throw Error('usage: node batch-perf.mjs ENVELOPE_JSON REPORT_JSON');
const raw=await readFile(input,'utf8');const counts=[1,100,1000,10000],results=[];
for(const n of counts){const times=[],before=process.memoryUsage();for(let i=0;i<n;i++){const start=performance.now(),parsed=parseTestBatchSDKView(raw);if(parsed.count<1)throw Error('client rejected Core batch result');times.push(performance.now()-start)}const after=process.memoryUsage();times.sort((a,b)=>a-b);results.push({count:n,mean_ms:times.reduce((a,b)=>a+b,0)/n,max_ms:times.at(-1),p95_ms:times[Math.ceil(.95*n)-1],heap_delta_bytes:after.heapUsed-before.heapUsed,rss_bytes:after.rss})}
await writeFile(output,JSON.stringify({scope:'local TEST client parser; Core/PQC SDK emitted synthetic envelope',node:process.version,input_bytes:Buffer.byteLength(raw),results},null,2),{mode:0o600,flag:'wx'});
