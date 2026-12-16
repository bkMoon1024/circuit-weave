import test from 'node:test'
import assert from 'node:assert/strict'
import {silk,boardStyles} from './pcb.mjs'
const dual={id:'R1',kind:'resistor',footprint:'Axial-7.62',pins:[{offset:{x:-3.81,y:0},width:1.65,height:1.65,hole:.8},{offset:{x:3.81,y:0},width:1.65,height:1.65,hole:.8}]}
test('technical PCB is independent from schematic and simulation state',()=>{
 const g=silk(dual)
 assert.equal(g.lines.length>2,true)
 assert.equal(g.body,undefined)
 assert.deepEqual(silk({...dual,label:'1k',value:1000}),g)
 assert.deepEqual(silk({...dual,kind:'switch',value:1}),silk({...dual,kind:'switch',value:0}))
 assert.equal(boardStyles.top,'#ff3c36')
 assert.notEqual(boardStyles.top,boardStyles.bottom)
})
test('silkscreen respects DIP span and identifies pin one',()=>{
 const c={id:'U1',kind:'timer',pins:Array.from({length:8},(_,i)=>({offset:{x:i%2?3.81:-3.81,y:2.54*Math.floor(i/2)-3.81},width:1.6,height:1.6}))}
 const f=silk(c)
 assert.ok(f.bounds.h>9&&f.bounds.w>8)
 assert.ok(f.arcs.length>=1)
 assert.deepEqual(f,silk({...c,bottom:true}))
})
