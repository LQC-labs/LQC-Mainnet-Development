"""Independent standard-library verifier for local TEST record handoffs.
No network, key, wallet or chain access. Hashes prove content consistency,
not the authenticity of the files, recorded DB state or authority.
"""
import hashlib,json,math,os,re,stat,sys
from pathlib import Path

INPUT_LIMIT=12000
REPORT_LIMIT=12000
RECORD_KEYS={'scope','rolloutStatus','storageVersion','commitHash','marker','registered','version','registrationSequence'}
SCOPE='PQC06-INERT-PERSISTENT-CONTINUITY-TEST-NOT-A-CHAIN'
STEPS=[('create',0,1),('advance-two',2,2),('advance-three',4,3),('reopen-final',5,3)]

def require(condition):
    if not condition:raise ValueError('local record comparison failed')

def strict_object(pairs):
    out={}
    for k,v in pairs:
        require(k not in out)
        out[k]=v
    return out

def invalid_constant(_):
    raise ValueError('invalid JSON constant')

def decode(data,limit):
    require(isinstance(data,bytes) and 0<len(data)<=limit)
    # Use the same finite-number semantics as JS for small fixed values.
    return json.loads(data.decode('utf-8','strict'),object_pairs_hook=strict_object,
                      parse_int=float,parse_float=float,parse_constant=invalid_constant)

def exact_number(v,expected):
    return type(v) in (int,float) and math.isfinite(v) and v==expected

def record(v,version):
    require(type(v) is dict and set(v)==RECORD_KEYS)
    require(v['scope']==SCOPE and v['rolloutStatus']=='MAINNET_NO_GO')
    require(exact_number(v['storageVersion'],version) and v['marker']=='checkpoint-'+str(version))
    require(v['registered'] is False and exact_number(v['version'],0) and exact_number(v['registrationSequence'],0))
    s=v['commitHash'];require(type(s) is str and s!='0'*64 and re.fullmatch('[0-9a-f]{64}',s) is not None)
    return v

def fingerprint(content,count):
    return {'sha256':hashlib.sha256(content).hexdigest(),'bytes':len(content),'records':count}

def expected_report(ref_bytes,archive_bytes):
    ref=decode(ref_bytes,INPUT_LIMIT);arch=decode(archive_bytes,INPUT_LIMIT)
    require(type(ref) is list and len(ref)==6)
    for i,version in enumerate((1,1,2,2,3,3)):record(ref[i],version)
    for i in (0,2,4):require(ref[i]==ref[i+1])
    require(len({ref[i]['commitHash'] for i in (0,2,4)})==3)
    require(type(arch) is dict and set(arch)=={s[0] for s in STEPS})
    rows=[]
    for name,index,version in STEPS:
        r=record(arch[name],version);require(r==ref[index])
        rows.append({'step':name,'storageVersion':version,'continuityHash':ref[index]['commitHash'],'reopenHash':r['commitHash']})
    return {
      'schema':'PQC06-LOCAL-RECOVERY-HANDOFF-V1',
      'scope':'PQC06-ARCHIVED-REPLAY-RECORD-HANDOFF-NOT-A-CHAIN',
      'rolloutStatus':'MAINNET_NO_GO','recordStatus':'MATCHED_RECORD_VALUES_ONLY','authority':'NO_AUTHORIZATION',
      'source':{'continuity':fingerprint(ref_bytes,6),'archivedReplay':fingerprint(archive_bytes,4)},
      'recordedWalletState':{'registered':False,'keyVersion':'0','registrationSequence':'0'},
      'rows':rows
    }

def verify_report(ref_bytes,archive_bytes,report_bytes):
    # Canonical deterministic bytes, not an assertion made by the report.
    if not isinstance(report_bytes,bytes) or not 0<len(report_bytes)<=REPORT_LIMIT:return False
    try:
        expected=expected_report(ref_bytes,archive_bytes)
        canonical=(json.dumps(expected,ensure_ascii=False,indent=2)+'\n').encode('utf-8')
        return canonical==report_bytes
    except (ValueError,TypeError,UnicodeError,RecursionError,OverflowError):return False

def read_bounded(path,limit):
    with Path(path).open('rb') as f:
        st=os.fstat(f.fileno())
        require(stat.S_ISREG(st.st_mode) and 0<st.st_size<=limit)
        data=f.read(limit+1)
        require(0<len(data)<=limit)
        return data

def main(args):
    try:
        require(len(args)==3)
        ref,arc,report=(read_bounded(n,INPUT_LIMIT if i<2 else REPORT_LIMIT) for i,n in enumerate(args))
        valid=verify_report(ref,arc,report)
    except (OSError,ValueError):valid=False
    print(json.dumps({'status':'MATCHED_RECORD_VALUES_AND_INPUT_DIGESTS_ONLY' if valid else 'INCOMPLETE',
      'rolloutStatus':'MAINNET_NO_GO','authority':'NO_AUTHORIZATION'}))
    return 0 if valid else 1
if __name__=='__main__':sys.exit(main(sys.argv[1:]))
