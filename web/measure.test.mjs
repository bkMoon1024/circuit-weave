import test from 'node:test'
import assert from 'node:assert/strict'
import {readSample,waveChart,readout,reportTable} from './review.mjs'
import {emission} from './playback.mjs'
test('a saved report needs a rectangular table and keeps all values as text',()=>{
 const report={kind:'bom',title:'BOM',summary:'Done',columns:['Ref','Change'],rows:[{ref:'R1',status:'changed',cells:['<330>']}]}
 assert.match(reportTable(report),/&lt;330&gt;/)
 assert.match(reportTable({...report,rows:[]}),/Done/)
 for(const bad of [{columns:null},{columns:[]},{rows:null},{rows:[null]},{rows:[{ref:'R1',cells:[]}]},{notes:'invalid'},{rows:[{ref:'R1',cells:[null]}]}]){
  assert.throws(()=>reportTable({...report,...bad}),/报告/)
 }
})
test('only LEDs emit light and current controls brightness',()=>{
 const sol={current:{C1:.002,D1:.009,D2:.003,D3:-.002}}
 assert.equal(emission({id:'C1',kind:'capacitor'},sol),0)
 assert.equal(emission({id:'D3',kind:'led'},sol),0)
 assert.ok(emission({id:'D1',kind:'led'},sol)>emission({id:'D2',kind:'led'},sol))
})
const measured={volts:{OUT:3,VCC:5},current:{D1:0},power:{D1:0},probe:'OUT',traces:{D1:[{i:.01,p:.02},{i:0,p:0}]},wave:[{t:0,v:1},{t:1,v:3}]}
test('channels share time and voltage axes and the cursor uses actual captured values',()=>{
 const two={...measured,channels:{OUT:[1,3],VIN:[-1,5]}}
 assert.deepEqual(readSample(two,0).volts,{OUT:1,VIN:-1})
 assert.equal((waveChart(two).match(/<polyline/g)||[]).length,2)
 assert.match(waveChart(two),/VIN/)
 assert.match(readout(readSample(two,0)),/-1 <small>V/)
 assert.doesNotMatch(waveChart({...two,channels:{'<x>':[1,0]}}),/<x>/)
})
test('probe cursor uses only recorded samples, with static end-state preserved',()=>{
 const v=readSample(measured,0)
 assert.equal(v.volts.OUT,1)
 assert.equal(v.current.D1,.01)
 assert.equal(v.power.D1,.02)
 assert.equal(measured.volts.OUT,3)
 assert.equal(measured.current.D1,0)
 assert.throws(()=>readSample(measured,2))
 assert.match(waveChart(measured),/type="range"/)
 assert.match(readout(v),/10 <small>mA/)
})
test('pressing an old recording without current samples never invents the past',()=>{
 const old={...measured,traces:undefined}
 assert.deepEqual(readSample(old,0).current,{})
 assert.deepEqual(readSample(old,1).current,measured.current)
})
