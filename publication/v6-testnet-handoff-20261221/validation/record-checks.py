import os
import subprocess
from pathlib import Path

root=Path(__file__).resolve().parent.parent
source=root/'source'
evidence=root/'evidence'
env=os.environ.copy()
env.update({'GOCACHE':'/home/user/lqc-work/active-mainnet-pqc-integration-20261220/validation/go-cache','GOPROXY':'off','GOSUMDB':'off','GOWORK':'off'})
fence='/home/user/lqc-work/pqc06-request-service-test-20261219/network-fence-reference.py'
tests=['/usr/local/go/bin/go','test','-tags=pqc05cross,pqc06cross','-buildvcs=false','./...']
profile=['/usr/local/go/bin/go','test','-tags=pqc05cross,pqc06cross','-buildvcs=false','./app/pqc06batchtest','-run=^TestPQC06CumulativeBatchProfile$','-count=1','-v']
env.update({
 'LQC_PQC06_BATCH_REPORT':str(evidence/'recorded-stability-cumulative-profile.json'),
 'LQC_PQC06_BATCH_ENVELOPE':str(evidence/'recorded-stability-cumulative-sdk-envelope.json'),
 'LQC_PQC06_BATCH_CLIENT_REPORT':str(evidence/'recorded-stability-cumulative-client-profile.json'),
 'LQC_BATCH_CLIENT_SCRIPT':str(source/'clients/pqc06-preview/batch-perf.mjs'),
 'LQC_NODE_BIN':'/opt/node-v22.16.0/bin/node',
})
profileenv=env.copy()
profileenv['LQC_PQC06_BATCH_RUN']='1'
profileenv['LQC_PQC06_BATCH_SOAK_SECONDS']='120'
commands=[
 ('recorded-stability-go-build',['/usr/local/go/bin/go','build','-tags=pqc05cross,pqc06cross','-buildvcs=false','./...'],source,env),
 ('recorded-stability-go-vet',['/usr/local/go/bin/go','vet','-tags=pqc05cross,pqc06cross','-buildvcs=false','./...'],source,env),
 ('recorded-stability-batch-profile',['python3',fence,*profile],source,profileenv),
 ('recorded-stability-go-test-full',['python3',fence,*tests],source,env),
 ('recorded-stability-client-full',['python3',str(root/'validation/run-client-full.py')],root,env),
]
for name,command,cwd,runenv in commands:
 result=subprocess.run(command,cwd=cwd,env=runenv,stdout=subprocess.PIPE,stderr=subprocess.STDOUT)
 (evidence/(name+'.log')).write_bytes(result.stdout)
 (evidence/(name+'.exit')).write_text(str(result.returncode)+'\n')
 print(name,'exit',result.returncode,'bytes',len(result.stdout),flush=True)
