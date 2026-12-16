import {test} from 'node:test'
import assert from 'node:assert/strict'
import {Playback, frame, effectsFor} from './playback.mjs'

const tape={states:{a:{parts:[{id:'R1',at:{x:1,y:1}}]},b:{parts:[]}},steps:Array.from({length:51},(_,i)=>({number:i,hash:i===10?'b':'a',command:{op:'move',id:'R1',at:{x:i,y:i}}}))}
test('next never waits, resolving earlier work cannot rewind',async()=>{
 const seen=[],starts=[],pending=[]
 const p=new Playback({length:51,load:n=>new Promise(ok=>pending.push({n,ok})),show:n=>seen.push(n),animate:n=>{starts.push(n);return new Promise(()=>{})},clear:()=>{}})
 p.jump(12);pending[0].ok()
 for(let i=0;i<5;i++)p.next()
 assert.equal(p.target,17);assert.deepEqual(starts,[13,14,15,16,17])
 for(const r of pending.reverse())r.ok()
 await Promise.resolve()
 assert.deepEqual(seen,[17])
})
test('jump to selected index cancels old effects, never animates',async()=>{
 let running=[],count=0
 const p=new Playback({length:51,load:n=>n,show:()=>{},animate:(n,signal)=>{count++;running.push(n);signal.addEventListener('abort',()=>running.splice(running.indexOf(n),1));return new Promise(()=>{})},clear:()=>{}})
 p.jump(12);p.next();p.next();p.jump(42)
 assert.deepEqual(running,[]);assert.equal(count,2);assert.equal(p.target,42)
 p.next();assert.deepEqual(running,[43]);p.jump(43);assert.deepEqual(running,[])
 for(const i of [-1,NaN,1.1,Infinity,51,'42'])assert.equal(p.jump(i),false)
 p.jump(50);assert.equal(p.next(),false);p.back();assert.equal(p.target,49);p.replay();assert.deepEqual(running,[49])
 p.dispose();assert.deepEqual(running,[])
})
test('state lookup and delete use the immutable before-state',()=>{
 const b=structuredClone(tape);b.steps[10].command={op:'remove',id:'R1'}
 assert.equal(frame(b,10).project.parts.length,0)
 assert.equal(effectsFor(b,10)[0].id,'R1')
 assert.throws(()=>frame(b,51))
 assert.equal(b.states.a.parts.length,1)
})
test('old async result after ABA jump or disposal is ignored',async()=>{
 const show=[],resolve=[]
 const p=new Playback({length:100,load:n=>new Promise(ok=>resolve.push(ok)),show:(n,v)=>show.push(v),animate:()=>{},clear:()=>{}})
 p.jump(12);p.jump(35);p.jump(12);resolve[2]('new');resolve[0]('old');resolve[1]('mid')
 await Promise.resolve();assert.deepEqual(show,['new'])
 p.jump(10);p.dispose();resolve[3]('disposed');await Promise.resolve();assert.deepEqual(show,['new'])
})
