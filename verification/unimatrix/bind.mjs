// First consumer pilot: empirical tests and addressed evidence, not a formal proof.
import {readFileSync,writeFileSync} from 'node:fs';
import {createHash} from 'node:crypto';
import {spawnSync} from 'node:child_process';
const sha=b=>'sha256:'+createHash('sha256').update(b).digest('hex');
const read=p=>readFileSync(p);
const command=(bin,args)=>{const r=spawnSync(bin,args,{encoding:'utf8',timeout:30000});if(r.status!==0)throw Error(bin+' failed: '+r.stderr);return r.stdout.trim();};
const source=command('git',['-C','subject','rev-parse','HEAD']);
if(source!==process.env.SUBJECT_SOURCE)throw Error('subject source mismatch');
const rows=read('evidence/tests.jsonl').toString().trim().split('\n').map(JSON.parse);
if(rows.some(r=>r.Action==='fail'))throw Error('failed test');
const root='github.com/nkhine/gohtmxelm',sim=root+'/internal/simnet';
const expected=[
 [sim,'TestContract_ConvergesUnderChaos/snapshot'],
 [sim,'TestContract_ConvergesUnderChaos/delta'],
 [sim,'TestContract_TinyBufferStillConverges'],
 [sim,'TestContract_DivergesWithoutResync/snapshot'],
 [sim,'TestContract_DivergesWithoutResync/delta'],
 [sim,'TestDeterminism'],
 [root,'TestServe_ConvergesAfterDropViaReHydrate'],
 [root,'TestServe_HydrateThenStream'],
 [root,'TestServe_EndToEndOverHTTP']
];
for(const [pkg,test] of expected)if(!rows.some(r=>r.Package===pkg&&r.Test===test&&r.Action==='pass'))throw Error('missing passing test '+test);
for(const pkg of [root,sim])if(!rows.some(r=>r.Package===pkg&&!r.Test&&r.Action==='pass'))throw Error('missing package completion');
const subject={schema:'gohtmxelm.source-subject.v1',repository:'https://github.com/nkhine/gohtmxelm',commit:source,tree:command('git',['-C','subject','rev-parse','HEAD^{tree}']),source_archive_sha256:'sha256:'+read('evidence/source-archive.sha256').toString().split(/\s/)[0],go_mod:sha(read('subject/go.mod')),go_sum:sha(read('subject/go.sum'))};
writeFileSync('evidence/subject.json',JSON.stringify(subject));
const cli='public-release/assets/unimatrix-linux-x86_64';
const id=(kind,path)=>command(cli,['id',kind,path]);
const subjectId=id('subject','evidence/subject.json');
const result={schema:'gohtmxelm.empirical-evidence.v1',subject:subjectId,source,harness:process.env.GITHUB_SHA,run:process.env.GITHUB_RUN_ID,attempt:process.env.GITHUB_RUN_ATTEMPT,producer:'GitHub Actions under repository owner',method:'existing deterministic simulation, synctest, HTTP and Go race tests',command:'go test -mod=readonly -race -count=1 -timeout=10m -json ./...',external_test_network:'disabled; loopback enabled for httptest',tests_sha256:sha(read('evidence/tests.jsonl')),go_version:read('evidence/go-version.txt').toString().trim(),go_environment_sha256:sha(read('evidence/go-environment.json')),generation_log_sha256:sha(read('evidence/generation.log')),release_authentication:JSON.parse(read('evidence/release-authentication.json')),required_tests:expected.map(([pkg,test])=>({package:pkg,test,result:'passed'})),negative_control:'resync disabled produces divergence for both event semantics',mathematical:'not_evaluated',implementation_formal_verification:'not_evaluated',empirical:'tests_passed',independent_operators:0,limitations:['finite seed coverage','no browser DOM execution','no Allium-to-Go refinement','no general convergence theorem','not a signed verification attestation','not a portable proof bundle']};
writeFileSync('evidence/result.json',JSON.stringify(result));
const evidenceId=id('evidence','evidence/result.json');
const verifyBinding=(subjectPath,evidencePath)=>{if(id('subject',subjectPath)!==subjectId||id('evidence',evidencePath)!==evidenceId||JSON.parse(read(evidencePath)).subject!==subjectId)throw Error('binding mismatch');};
verifyBinding('evidence/subject.json','evidence/result.json');
writeFileSync('evidence/altered-subject.json',JSON.stringify({...subject,commit:'0'.repeat(40)}));
writeFileSync('evidence/altered-evidence.json',JSON.stringify({...result,empirical:'fabricated'}));
const controls=[];
for(const [name,s,e] of [['changed-subject','evidence/altered-subject.json','evidence/result.json'],['changed-evidence','evidence/subject.json','evidence/altered-evidence.json']]){
 let rejected=false;try{verifyBinding(s,e);}catch{rejected=true;}if(!rejected)throw Error('mutation accepted');controls.push({name,rejected});
}
const receipt={source,harness:process.env.GITHUB_SHA,run:process.env.GITHUB_RUN_ID,subject:subjectId,evidence:evidenceId,required_tests:expected.length,test_cases_passed:rows.filter(r=>r.Test&&r.Action==='pass').length,controls,mathematical:'not_evaluated',empirical:'tests_passed',scope:'external-project empirical consumer pilot; same operator; no proof bundle or formal implementation claim'};
writeFileSync('evidence/receipt.json',JSON.stringify(receipt,null,2)+'\n');
console.log('GOHTMXELM_UNIMATRIX_RESULT '+JSON.stringify(receipt));
