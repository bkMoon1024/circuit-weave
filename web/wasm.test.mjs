import assert from 'node:assert/strict'
import {readFile} from 'node:fs/promises'
import {execFileSync} from 'node:child_process'
import {pathToFileURL} from 'node:url'
import {resolve} from 'node:path'
import {start} from './wasm.mjs'
const [runtime,wasm,cli]=process.argv.slice(2)
if(!runtime||!wasm||!cli)throw new Error('node web/wasm.test.mjs <wasm_exec.js> <weave.wasm> <weave executable>')
await import(pathToFileURL(resolve(runtime)))
const sdk=await start(await readFile(wasm))
for(const key of ['led','rc','layers','logic','timer','divider','bank','clockdiv']){
  const tape=await sdk('demo',{example:key})
  const native=JSON.parse(execFileSync(cli,['-example',key,'-steps'],{encoding:'utf8',maxBuffer:32*1024*1024}))
  assert.deepEqual(tape.steps.map(i=>i.hash),native.steps.map(i=>i.hash),key+' state hashes')
  const p=tape.states[tape.steps.at(-1).hash]
  const report=await sdk('check',{project:p})
  assert.equal(report.errors,0)
  const solution=await sdk('simulate',{project:p,stimulus:tape.steps.at(-1).stimulus})
  for(const [k,v] of Object.entries(native.steps.at(-1).solution.volts))assert.ok(Math.abs(solution.volts[k]-v)<1e-6)
  const out=await sdk('export',{project:p,format:'kicad_pcb'})
  const round=await sdk('import',{file:out})
  assert.deepEqual(await sdk('compare',{project:p,other:round.project}),[])
  const info=await sdk('inspect',{project:p})
  const recon=await sdk('reconstruct',{project:round.project,bom:info.bom})
  assert.equal(recon.ready,true,key+' needs verification')
  assert.deepEqual(await sdk('compare',{project:p,other:recon.project}),[])
  const first=p.parts[0]
  const pkg=await sdk('pack',{project:p,command:{id:first.id},source:'self-drawn',license:'Apache-2.0'})
  const part=await sdk('instantiate',{package:pkg,command:{id:'X1',at:{x:20,y:20}}})
  assert.equal(part.id,'X1')
  assert.ok(part.pins.every(v=>!v.net))
  if(key==='led'){
    const best=await sdk('optimize',{project:p})
    assert.equal(best.report.errors,0)
    assert.ok(best.trials>=1)
    assert.deepEqual(await sdk('compare',{project:p,other:best.project}),[])
  }
}
assert.throws(()=>sdk('unknown',{}))
const base=await sdk('example',{example:'led'})
assert.throws(()=>sdk('apply',{project:base,command:{op:'remove',id:'bad'}}))
const changed=await sdk('apply',{project:base,command:{op:'set',id:'R1',value:470}})
assert.equal(changed.parts.find(p=>p.id==='R1').value,470)
assert.equal(base.parts.find(p=>p.id==='R1').value,330)
console.log('Wasm/native parity: 8 histories, DRC, simulation, KiCad round trips, reconstruction, packages, routing and atomic edits passed')
await sdk.close()
await sdk.close()
assert.throws(()=>sdk('example',{example:'led'}),/closed/)
