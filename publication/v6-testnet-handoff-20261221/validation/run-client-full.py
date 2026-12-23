import hashlib, json, os, shutil, subprocess, sys, tempfile
from pathlib import Path
stage=Path(__file__).resolve().parent.parent
source=stage/'source'
inputs=Path('/home/user/lqc-work/pqc06-request-service-test-20261219/validation-inputs')
fence=Path('/home/user/lqc-work/pqc06-request-service-test-20261219/network-fence-reference.py')
node='/opt/node-v22.16.0/bin/node'
def manifest(d):
 return {p.relative_to(d).as_posix():hashlib.file_digest(p.open('rb'),'sha256').hexdigest() for p in d.rglob('*') if p.is_file()}
base=manifest(source)
with tempfile.TemporaryDirectory(prefix='lqc-v6-client-full-',dir='/tmp') as td:
 tmp=Path(td); s=tmp/'source'; shutil.copytree(source,s)
 fix=tmp/'fixture'; rest=tmp/'restored'; shutil.copytree(inputs/'generated-exports',fix); shutil.copytree(fix,rest)
 client=s/'clients/pqc06-preview'
 env={'PATH':'/opt/node-v22.16.0/bin:/usr/local/bin:/usr/bin:/bin','LANG':'C.UTF-8','HOME':td,'TMPDIR':td,
      'LQC_CONTINUITY_RECORDS':str(client/'testdata/persistent-continuity/observations.json'),
      'LQC_ARCHIVED_REPLAY_RECORDS':str(inputs/'replay-observations.json'),
      'LQC_PQC06_SNAPSHOT_FIXTURE_DIR':str(fix),'LQC_PQC06_SNAPSHOT_RESTORED_DIR':str(rest),
      'LQC_PQC06_SNAPSHOT_ORIGINAL_RESULT':str(tmp/'original.out'),'LQC_PQC06_SNAPSHOT_RESTORED_RESULT':str(tmp/'restored.out')}
 def run(args):
  p=subprocess.run([sys.executable,str(fence),node,*args],cwd=client,env=env,stdin=subprocess.DEVNULL,stdout=subprocess.PIPE,stderr=subprocess.PIPE,timeout=180)
  sys.stderr.buffer.write(p.stderr)
  if p.returncode: raise RuntimeError(f'command failed rc={p.returncode}: {args}\n{p.stdout.decode(errors="replace")}')
  return p.stdout
 run(['build-viewer.mjs']); first=(client/'preview.html').read_bytes(); run(['build-viewer.mjs']); assert (client/'preview.html').read_bytes()==first
 for label,d in [('original',fix),('restored',rest)]: (tmp/(label+'.out')).write_bytes(run(['sdk-snapshot-replay.test.mjs','--synthetic-replay-child',str(d)]))
 assert (tmp/'original.out').read_bytes()==(tmp/'restored.out').read_bytes()
 tests=['client.test.mjs','file-bridge.test.mjs','generated-viewer.test.mjs','wallet-observation.test.mjs','sdk-snapshot-replay.test.mjs','persistent-observation.test.mjs','persistent-comparison.test.mjs','continuity.test.mjs','continuity-view.test.mjs','archived-replay.test.mjs','native-asset.test.mjs','continuity-optimization.test.mjs','archived-replay-view.test.mjs','recovery-handoff.test.mjs','local-wallet-state.test.mjs','recovery-request-state.test.mjs','recovery-sdk-envelope.integration.test.mjs','batch-state.test.mjs']
 out=run(['--test','--experimental-test-isolation=none',*tests]).decode(); print(out,end='')
 counts={k:int(next(x.rsplit(' ',1)[1] for x in out.splitlines() if x.startswith('# '+label+' '))) for k,label in [('tests','tests'),('pass','pass'),('fail','fail'),('skipped','skipped')]}
 assert counts=={'tests':189,'pass':189,'fail':0,'skipped':0},counts
 assert manifest(source)==base
 print('CLIENT_FULL_RESULT '+json.dumps(counts,sort_keys=True))
