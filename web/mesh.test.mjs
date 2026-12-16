import test from 'node:test'
import assert from 'node:assert/strict'
import {buildMesh,camera,heights} from './mesh.mjs'
import {effectsFor,endpoint} from './playback.mjs'
const square=(x,y,size)=>[{x,y},{x:x+size,y},{x:x+size,y:y+size},{x,y:y+size}]
const board={outline:square(0,0,20),layers:[{copper:.035,gap:1.53},{copper:.035,gap:0}],parts:[],vias:[],tracks:[],zones:[],cutouts:[square(5,5,4)]}
test('isolating inner copper hides both assemblies and trims the plated hole span',()=>{
 const layers=Array.from({length:8},()=>({gap:.19,copper:.035,color:'#876add'}))
 const component={id:'R1',kind:'resistor',footprint:'0402',angle:0,at:{x:4,y:6},pins:[-.5,.5].map(x=>({width:.5,height:.55,offset:{x,y:0}}))}
 const design={...board,layers,parts:[component,{...component,id:'R2',bottom:true}],vias:[{at:{x:6,y:8},width:.7,hole:.35,start:0,end:7}],tracks:[{layer:3,width:.22,net:'SIG',id:'T1',points:[{x:1,y:1},{x:10,y:1}]}]}
 const state=JSON.stringify(design)
 const hideExcept=(...show)=>new Set(layers.map((_,i)=>i).filter(i=>!show.includes(i)))
 for(const explode of [0,3]){
   const mesh=buildMesh(design,{hidden:hideExcept(3),explode})
   assert.ok(mesh.triangles.length>0)
   for(const face of mesh.triangles)for(const point of face.slice(0,3)){
     const offset=point[2]-mesh.zs[3]
     assert.ok(offset>=-.35&&offset<=.13,'geometry on a hidden layer: '+offset)
   }
   const mix=buildMesh(design,{hidden:hideExcept(1,4),explode})
   assert.ok(mix.triangles.some(t=>Math.abs(t[0][2]-mix.zs[1])<.08))
   assert.ok(mix.triangles.some(t=>Math.abs(t[0][2]-mix.zs[4])<.08))
   assert.equal(buildMesh(design,{hidden:hideExcept(),explode}).triangles.length,0)
 }
 assert.equal(JSON.stringify(design),state)
})
test('surface mount passives follow the footprint instead of a radial body',()=>{
 const part={id:'C1',kind:'capacitor',footprint:'C_0402_1005Metric',angle:0,at:{x:10,y:2},pins:[-.5,.5].map(x=>({width:.55,height:.62,offset:{x,y:0}}))}
 const mesh=buildMesh({...board,parts:[part]})
 let max=0
 for(const t of mesh.triangles)for(const [x,y,z] of t.slice(0,3))if(z>.1){
  max=Math.max(max,z)
  assert.ok(Math.abs(x-10)<1.1&&Math.abs(y-2)<.6,'SMD body exceeds local pads')
 }
 assert.ok(max>.2&&max<1)
})
test('eight layers do not turn modest assemblies into unmarked black boxes',()=>{
 const model={...board,layers:Array.from({length:8},()=>({gap:.19,copper:.035})),outline:square(0,0,110),cutouts:[],parts:Array.from({length:70},(_,i)=>({id:'D'+i,kind:'led',at:{x:8+i%10*9,y:8+Math.floor(i/10)*9},angle:0,pins:[-1,1].map(x=>({width:1.6,height:1.6,hole:.8,offset:{x,y:0}}))}))}
 const result=buildMesh(model,{packed:true})
 assert.equal(result.simplified,false)
 assert.ok(result.vertices.length>0)
 let height=0
 for(let i=2;i<result.vertices.length;i+=6)height=Math.max(height,result.vertices[i])
 assert.ok(height>7)
})
test('a four-layer board uses bounded geometry while retaining copper and component selection',()=>{
 const parts=Array.from({length:126},(_,i)=>({
   id:'R'+(i+1),kind:'resistor',value:1000,angle:0,at:{x:7+(i%14)*10,y:4+Math.floor(i/14)*6},
   pins:[-1,1].map((sign,j)=>({num:String(j+1),net:'GND',offset:{x:sign*3.81,y:0},width:1.6,height:1.6,hole:.8}))
 }))
 const large={...board,outline:square(0,0,155),cutouts:[],parts,layers:[...board.layers,...board.layers]}
 const state=JSON.stringify(large)
 const m=buildMesh(large,{explode:2,selected:'R1'})
 assert.ok(m.triangles.length<90000,'triangle count '+m.triangles.length)
 assert.equal(m.zs.length,4)
 assert.ok(m.triangles.some(t=>t[0][2]>1&&t[3][1]>t[3][0]))
 assert.ok(m.triangles.some(t=>t[0][2]<m.zs[2]&&t[3][0]>t[3][2]))
 assert.equal(JSON.stringify(large),state)
})
test('an unmatched imported resistor footprint never assumes a second electrical pin',()=>{
 const odd={...board,parts:[{id:'R1',angle:0,kind:'resistor',value:0,at:{x:10,y:2},pins:[{offset:{x:0,y:0},width:1,height:1}]}]}
 const m=buildMesh(odd)
 assert.ok(m.triangles.every(t=>t.every(v=>v.every(Number.isFinite))))
 assert.ok(m.triangles.some(t=>t[0][2]>1))
})
test('packed WebGL data matches the geometry reference without retaining triangle objects',()=>{
 const mesh=buildMesh(board), packed=buildMesh(board,{packed:true})
 assert.ok(packed.vertices instanceof Float32Array)
 assert.equal(packed.triangles,undefined)
 assert.equal(packed.vertices.length,mesh.triangles.length*18)
 let i=0
 for(const t of mesh.triangles)for(const vertex of t.slice(0,3))for(const value of [...vertex,...t[3]])assert.equal(packed.vertices[i++],Math.fround(value))
})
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
