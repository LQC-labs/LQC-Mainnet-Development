// Local file CLI. No network or wallet, and never overwrite a report.
import {openSync,fstatSync,readSync,closeSync,writeFileSync} from "node:fs";
import {fileURLToPath} from "node:url";
import {HANDOFF_INPUT_LIMIT,createRecoveryHandoff} from "./recovery-handoff.mjs";

function readBounded(filename){
 const fd=openSync(filename,"r");
 try{
  const st=fstatSync(fd);
  if(!st.isFile()||st.size<1||st.size>HANDOFF_INPUT_LIMIT)throw Error("Unsupported TEST input");
  const buf=Buffer.alloc(HANDOFF_INPUT_LIMIT+1);
  let n=0;
  while(n<buf.length){
   const nr=readSync(fd,buf,n,buf.length-n,null);
   if(nr===0)break;n+=nr;
  }
  if(n<1||n>HANDOFF_INPUT_LIMIT)throw Error("Unsupported TEST input");
  return buf.subarray(0,n);
 }finally{closeSync(fd);}
}
export function writeRecoveryHandoff(args){
 if(args.length!==3)throw Error("Usage: reference.json archive.json new-report.json");
 const [reference,archive,output]=args;
 const report=createRecoveryHandoff(readBounded(reference),readBounded(archive));
 writeFileSync(output,report,{flag:"wx",mode:0o600});
 return {status:"LOCAL_RECORD_HANDOFF_WRITTEN",rolloutStatus:"MAINNET_NO_GO",authority:"NO_AUTHORIZATION"};
}
if(process.argv[1]===fileURLToPath(import.meta.url)){
 try{console.log(JSON.stringify(writeRecoveryHandoff(process.argv.slice(2))));}
 catch(e){console.error("TEST handoff not written: "+e.message);process.exitCode=1;}
}
