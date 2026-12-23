import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {Script,createContext} from "node:vm";
import {compareRecoveryReports} from "./recovery-report-comparison.mjs";

const names=["draft","submitted","review","closed","cancelled","expired"];
const statuses=["DRAFT","SUBMITTED","IN_REVIEW","CLOSED_NO_ACTION","CANCELLED","EXPIRED"];
const versions=[1,2,3,4,4,4];
const inputs=names.map(name=>readFileSync(new URL("./testdata/continuity-reports/"+name+".json",import.meta.url),"utf8"));
const fields=["leftStatus","rightStatus","leftVersion","rightVersion","leftHash","rightHash",
"leftTick","rightTick","leftExpiry","rightExpiry","versionCheck","hashCheck","requestCheck"];
const html=readFileSync(new URL("./preview.html",import.meta.url),"utf8");
const script=html.match(/<script>([\s\S]*?)<\/script>/)[1];
function doc(){
  const ids=[...html.matchAll(/\bid="([^"]+)"/g)].map(m=>m[1]);assert.equal(ids.length,new Set(ids).size);
  const elements=Object.fromEntries(ids.map(id=>{const events=new Map();return [id,{textContent:"",value:"",dataset:{},files:[],addEventListener(n,f){events.set(n,f);},dispatch(n){return events.get(n)({preventDefault(){}});}}];}));
  new Script(script,{filename:"preview.html:inline"}).runInContext(createContext({TextDecoder,document:{getElementById:id=>elements[id]}}),{timeout:1000});
  return {get:id=>elements["reportpair-"+id]};
}
function blank(d){for(const k of fields)assert.equal(d.get(k).textContent,"—",k);}
function shown(d,kind){assert.equal(d.get("status").dataset.state,kind);}
function submit(d,a,b){d.get("left-json").value=a;d.get("right-json").value=b;return d.get("form").dispatch("submit");}
function load(d,slot,file){const el=d.get(slot+"-file");el.files=[file];return el.dispatch("change");}
const file=raw=>({size:Buffer.byteLength(raw),text:async()=>raw,arrayBuffer:async()=>new Blob([raw]).arrayBuffer()});

for(let i=0;i<names.length;i++)for(let j=0;j<names.length;j++){
 test("actual Go report pair "+names[i]+" / "+names[j],()=>{
  const a=JSON.parse(inputs[i]).restored.core,b=JSON.parse(inputs[j]).restored.core;
  const result=compareRecoveryReports(inputs[i],inputs[j]);
  const kind=i===j?"matched":versions[i]===versions[j]?"same-version-different":"different-version";
  assert.equal(result.kind,kind);assert.match(result.message,/증거가 아닙니다/);
  assert.equal(result.data.leftStatus,statuses[i]);assert.equal(result.data.rightStatus,statuses[j]);
  assert.equal(result.data.leftVersion,String(versions[i]));assert.equal(result.data.rightVersion,String(versions[j]));
  assert.equal(result.data.leftHash,a.commitHash);assert.equal(result.data.rightHash,b.commitHash);
  assert.equal(result.data.leftTick,String(a.request.tick));assert.equal(result.data.rightTick,String(b.request.tick));
  assert.equal(result.data.leftExpiry,String(a.request.expiryTick));assert.equal(result.data.rightExpiry,String(b.request.expiryTick));
  assert.equal(result.data.versionCheck,i===j||versions[i]===versions[j]?"일치":versions[i]<versions[j]?"왼쪽 < 오른쪽":"왼쪽 > 오른쪽");
  assert.equal(result.data.hashCheck,i===j?"일치":"다름");assert.equal(result.data.requestCheck,i===j?"일치":"다름");
  assert(Object.isFrozen(result));assert(Object.isFrozen(result.data));
  // Exercise the exact generated HTML, not a separate display implementation.
  const d=doc();submit(d,inputs[i],inputs[j]);shown(d,kind);
  for(const k of fields)assert.equal(d.get(k).textContent,result.data[k],k);
 });
}
function reverseKeys(v){
 if(v===null||typeof v!=="object")return v;
 return Object.fromEntries(Object.entries(v).reverse().map(([k,x])=>[k,reverseKeys(x)]));
}
test("meaningful comparison ignores formatting and member order",()=>{
 const pretty=JSON.stringify(reverseKeys(JSON.parse(inputs[0])),null,2);
 assert.equal(compareRecoveryReports(inputs[0],pretty).kind,"matched");
});
test("full request comparison detects different expiry even if version and supplied hash match",()=>{
 const r=JSON.parse(inputs[0]);
 for(const k of ["sourceBefore","restored","reopened","sourceAfter"])r[k].core.request.expiryTick=6;
 const x=compareRecoveryReports(inputs[0],JSON.stringify(r));
 assert.equal(x.kind,"same-version-different");assert.equal(x.data.versionCheck,"일치");
 assert.equal(x.data.hashCheck,"일치");assert.equal(x.data.requestCheck,"다름");
 assert.equal(x.data.leftExpiry,"5");assert.equal(x.data.rightExpiry,"6");
});
const badcases=[
 ["empty left","", "incomplete"],["malformed","{","unavailable"],["unknown schema",inputs[0].replace("PQC06-TEST-SOURCE-CONTINUITY-REPORT-V1","OTHER"),"unavailable"],
 ["duplicate field",inputs[0].replace('"revision":0','"revision":0,"revision":0'),"unavailable"],
 ["inconsistent report",inputs[0].replace('"expiryTick":5','"expiryTick":6'),"unavailable"],
 ["wrong authority",inputs[0].replace("NO_AUTHORIZATION","OTHER"),"unavailable"],
 ["oversized",inputs[0]+" ".repeat(16384),"unavailable"],
 ["bad unicode",inputs[0]+"\ud800","unavailable"],
 ["UTF-8 bound",inputs[0]+"é".repeat(8000),"unavailable"],
];
for(const [label,raw,kind] of badcases)test("invalid pair clears both displays: "+label,()=>{
 for(const side of ["left","right"]){
  const d=doc();submit(d,inputs[0],inputs[0]);shown(d,"matched");
  const [a,b]=side==="left"?[raw,inputs[0]]:[inputs[0],raw];
  const result=compareRecoveryReports(a,b);assert.equal(result.kind,kind);assert.equal(result.data,null);
  submit(d,a,b);shown(d,kind);blank(d);
 }
});
test("both empty",()=>{const d=doc();submit(d,"","");shown(d,"empty");blank(d);});
test("exact byte boundary accepted",()=>{
 const padded=inputs[0]+" ".repeat(16384-Buffer.byteLength(inputs[0]));
 assert.equal(compareRecoveryReports(padded,inputs[0]).kind,"matched");
});
test("local file pair awaits explicit comparison",async()=>{
 const d=doc();await load(d,"left",file(inputs[0]));await load(d,"right",file(inputs[1]));shown(d,"empty");blank(d);
 d.get("form").dispatch("submit");shown(d,"different-version");assert.equal(d.get("rightStatus").textContent,"SUBMITTED");
});
test("edit invalidates previous comparison",()=>{
 const d=doc();submit(d,inputs[0],inputs[1]);shown(d,"different-version");
 d.get("right-json").value=inputs[2];d.get("right-json").dispatch("input");shown(d,"empty");blank(d);
 d.get("form").dispatch("submit");assert.equal(d.get("rightStatus").textContent,"IN_REVIEW");
});
test("pending read cleared; delayed result cannot restore old data",async()=>{
 const d=doc();submit(d,inputs[0],inputs[0]);let resolve;
 const p=load(d,"right",{size:inputs[1].length,arrayBuffer:()=>new Promise(r=>resolve=r)});
 shown(d,"loading");blank(d);d.get("form").dispatch("submit");shown(d,"loading");
 d.get("clear").dispatch("click");resolve(await new Blob([inputs[1]]).arrayBuffer());await p;shown(d,"empty");blank(d);
 assert.equal(d.get("left-json").value,"");assert.equal(d.get("right-json").value,"");
});
test("newer local read wins over older one",async()=>{
 const d=doc();let resolve;const slow=load(d,"left",{size:inputs[0].length,arrayBuffer:()=>new Promise(r=>resolve=r)});
 await load(d,"left",file(inputs[2]));await load(d,"right",file(inputs[1]));
 resolve(await new Blob([inputs[0]]).arrayBuffer());await slow;d.get("form").dispatch("submit");
 assert.equal(d.get("leftStatus").textContent,"IN_REVIEW");assert.equal(d.get("rightStatus").textContent,"SUBMITTED");
});
test("concurrent different slots retain correct values",async()=>{
 const d=doc();let l,r;
 const a=load(d,"left",{size:inputs[0].length,arrayBuffer:()=>new Promise(x=>l=x)});
 const b=load(d,"right",{size:inputs[1].length,arrayBuffer:()=>new Promise(x=>r=x)});
 r(await new Blob([inputs[1]]).arrayBuffer());await b;shown(d,"loading");blank(d);
 l(await new Blob([inputs[0]]).arrayBuffer());await a;d.get("form").dispatch("submit");shown(d,"different-version");
 assert.equal(d.get("leftStatus").textContent,"DRAFT");assert.equal(d.get("rightStatus").textContent,"SUBMITTED");
});
test("bad file size and read rejection never preserve stale data",async()=>{
 const d=doc();submit(d,inputs[0],inputs[0]);
 await load(d,"left",{size:16385,arrayBuffer:async()=>{assert.fail("oversize file read");}});shown(d,"unavailable");blank(d);
 await load(d,"left",{size:10,arrayBuffer:async()=>{throw Error("read error");}});shown(d,"unavailable");blank(d);
 await load(d,"left",file(inputs[0]));d.get("form").dispatch("submit");shown(d,"matched");
});
test("actual decoded content is bounded even if file size metadata is smaller",async()=>{
 const d=doc();submit(d,inputs[0],inputs[0]);
 await load(d,"right",{size:1,arrayBuffer:async()=>new Blob([inputs[0]+" ".repeat(16384)]).arrayBuffer()});shown(d,"unavailable");blank(d);
});
