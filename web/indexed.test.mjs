import test from 'node:test'
import assert from 'node:assert/strict'
import {IndexedFrames} from './playback.mjs'
const index={steps:Array.from({length:100},(_,i)=>({number:i,hash:'h'+i,revision:i,command:{op:'move'}}))}
function response(n){
 const before=n>0?index.steps[n-1]:null
 return {step:index.steps[n],before,states:{['h'+n]:{parts:[],i:n},...(before?{[before.hash]:{parts:[],i:n-1}}:{})}}
}
test('compact directory, random access, cache reuse and cancellation',async()=>{
 const calls=[]
 const r=new IndexedFrames(index,(n,signal)=>{calls.push(n);return Promise.resolve(response(n))},3)
 const s=await Promise.all([r.load(64),r.load(64)])
 assert.deepEqual(calls,[64]);assert.equal(s[0].project.i,64)
 assert.equal(r.load(64).project.i,64)
 for(const n of [5,50,6,7])assert.equal((await r.load(n)).step.number,n)
 assert.ok(r.cached<=3)
 assert.equal((await r.load(64)).project.i,64)
 assert.equal(calls.filter(i=>i===64).length,2)
 const wait=new IndexedFrames(index,(n,signal)=>new Promise((resolve,reject)=>signal.addEventListener('abort',()=>reject(new Error('cancelled')))))
 const request=wait.load(5);wait.cancel()
 await assert.rejects(request,/cancelled/)
 assert.equal(wait.cached,0)
})
test('mismatched branch contents cannot be presented as the selected step',async()=>{
 const frames=new IndexedFrames(index,async()=>response(15))
 await assert.rejects(frames.load(12))
 assert.equal(frames.cached,0)
})
