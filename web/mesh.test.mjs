import test from 'node:test'
import assert from 'node:assert/strict'
import {buildMesh,camera,heights} from './mesh.mjs'
import {effectsFor,endpoint} from './playback.mjs'
const square=(x,y,size)=>[{x,y},{x:x+size,y},{x:x+size,y:y+size},{x,y:y+size}]
const board={outline:square(0,0,20),layers:[{copper:.035,gap:1.53},{copper:.035,gap:0}],parts:[],vias:[],tracks:[],zones:[],cutouts:[square(5,5,4)]}
test('cutouts remove face area, walls have thickness and all triangles are finite',()=>{
 const {triangles}=buildMesh(board)
 assert.ok(triangles.every(t=>t.every(v=>v.every(Number.isFinite))))
 const top=triangles.filter(t=>t.slice(0,3).every(p=>Math.abs(p[2]+.08)<1e-7))
 const area=top.reduce((s,[a,b,c])=>s+Math.abs((b[0]-a[0])*(c[1]-a[1])-(b[1]-a[1])*(c[0]-a[0]))/2,0)
 assert.ok(Math.abs(area-384)<.001,'top area '+area)
 assert.ok(triangles.some(t=>t[0][0]===5&&t[0][1]===5&&t[0][2]!==t[2][2]))
})
test('copper layer projection and hidden-geometry changes do not mutate board',()=>{
 const before=JSON.stringify(board),zs=heights(board,4)
 assert.ok(Math.abs(zs[1]+5.565)<1e-6)
 const cam=camera(.226,.87,[10,10,-1],6)
 assert.deepEqual(cam.project([10,10,-1]),[0,0,0])
 const o={at:{x:5,y:8},bottom:true,angle:90},pin={offset:{x:2,y:1}}
 assert.deepEqual(endpoint(o,pin),{x:4,y:6})
 buildMesh(board,{hidden:new Set([0]),explode:3,transparent:true})
 assert.equal(JSON.stringify(board),before)
})
test('cross-view effects use each view’s coordinates and the correct copper layer',()=>{
 const part={id:'R1',at:{x:2,y:2},sch:{x:4,y:4},pins:[]}
 const b={...board,parts:[part],tracks:[{id:'T1',layer:1,points:[{x:0,y:1},{x:5,y:1}]}]}
 const tape={states:{a:board,b},steps:[{number:0,hash:'a',command:{op:'start'}},{number:1,hash:'b',command:{op:'place',id:'R1'}},{number:2,hash:'b',command:{op:'track',id:'T1',layer:1,points:b.tracks[0].points}}]}
 assert.deepEqual(effectsFor(tape,1,true)[0].points,[part.sch])
 assert.equal(effectsFor(tape,2)[0].layer,1)
})
