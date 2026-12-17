import {test} from 'node:test'
import assert from 'node:assert/strict'
import {Playback, frame, effectsFor, checkConstruction} from './playback.mjs'

test('compact timeline exposes only the features and terminal nets that exist at the requested step',()=>{
 const base={parts:[],wires:[],zones:[],tracks:[],vias:[],layers:[{},{}],outline:[],rules:{}}
 const part={id:'R1',at:{x:1,y:2},sch:{x:20,y:3},pins:[{num:'1',net:'IN',offset:{x:0,y:0},symbol:{x:0,y:0}}]}
 const trace={id:'T1',layer:2,width:.2,net:'IN',points:[{x:2,y:4},{x:3,y:5}]}
 const target={...base,parts:[part],tracks:[trace],layers:[{},{},{},{}],silk:[{points:[{x:1,y:3}]}]}
 const ops=['start','outline','layers','rules','place','net','track','silk','inspect']
 const steps=ops.map((op,i)=>({number:i,revision:Math.min(7,i),hash:String(Math.min(i,7)),command:{op}}))
 steps[4].command.id='R1';steps[6].command.id='T1';steps[6].command.layer=2
 const tape={states:{0:base,7:target},build:{outline:1,layers:2,rules:3,parts:[4],tracks:[6],nets:{IN:5},wires:[],zones:[],vias:[],cutouts:[],silk:7},steps}
 Object.assign(steps[4].command,{at:part.at})
 Object.assign(steps[5].command,{net:'IN'})
 Object.assign(steps[6].command,{net:'IN',width:.2,points:trace.points})
 const raw=JSON.stringify(tape)
 checkConstruction(tape)
 for(const mutate of [t=>t.steps[4].command.at.x=11,t=>t.steps[6].command.width=7,t=>t.steps[6].command.points[0].x=99,t=>t.steps[4].number=2,t=>t.build.nets.extra=5,t=>t.build.tracks[0]=4,t=>t.steps[5].command.net='bad',t=>t.steps[7].revision=-1,t=>t.steps[6].command.id='OTHER',t=>t.steps[1].command.op='via']){
  const invalid=JSON.parse(raw)
  mutate(invalid)
  assert.throws(()=>checkConstruction(invalid))
 }
 assert.deepEqual(frame(tape,0).project,base)
 assert.equal(frame(tape,1).project.layers.length,2)
 assert.equal(frame(tape,2).project.layers.length,4)
 assert.equal(frame(tape,3).project.parts.length,0)
 assert.equal(frame(tape,4).project.parts[0].pins[0].net,undefined)
 assert.equal(frame(tape,5).project.parts[0].pins[0].net,'IN')
 assert.equal(frame(tape,5).project.tracks.length,0)
 assert.equal(frame(tape,6).project.silk?.length||0,0)
 assert.deepEqual(frame(tape,8).project,target)
 assert.deepEqual(effectsFor(tape,4)[0].points,[part.at])
 assert.deepEqual(effectsFor(tape,6)[0].points,trace.points)
 assert.equal(JSON.stringify(tape),raw)
})

test('returning to a saved measurement replaces newer stimulus even on identical copper',()=>{
 const steps=[{op:'start'},{op:'simulate'},{op:'restore'},{op:'reply'},{op:'restore'},{op:'undo',label:'restore'}].map((command,number)=>({command,number,status:'ok',hash:'project',revision:0}))
 steps[1].solution={current:{D1:0}}
 steps[2].solution={current:{D1:.009}}
 steps[2].report={errors:0}
 steps[5].solution=steps[2].solution
 const tape={steps,states:{project:{parts:[]}}}
 assert.equal(frame(tape,1).measurement.solution.current.D1,0)
 assert.equal(frame(tape,3).measurement.number,2)
 assert.equal(frame(tape,4).measurement,null)
 assert.equal(frame(tape,4).report,null)
 assert.equal(frame(tape,5).measurement.number,5)
})

test('task history only exposes work known at the selected step',async()=>{
 const {taskProgress}=await import('./playback.mjs')
 const commands=['start','ask','reply','move','check','undo','check','finish','ask','reply','place','pause','takeover']
 const steps=commands.map((op,number)=>({number,status:'ok',actor:'agent',command:{op},text:op}))
 steps[2].command.tasks=['move','check']
 for(let i=3;i<=6;i++)steps[i].task='33.'+(i-2)
 steps[4].status='failed'
 steps[9].command.tasks=['place','connect','route']
 steps[10].task='1'
 const original=JSON.stringify(steps)
 assert.equal(taskProgress(steps,1),null)
 assert.deepEqual(taskProgress(steps,2).items.map(x=>x.state),['pending','pending'])
 assert.deepEqual(taskProgress(steps,4).items.map(x=>x.state),['ok','failed'])
 assert.equal(taskProgress(steps,5).items[2].step,5)
 assert.equal(taskProgress(steps,7).items.length,4)
 assert.equal(taskProgress(steps,11).state,'paused')
 assert.deepEqual(taskProgress(steps,12).items.map(x=>x.state),['ok','cancelled','cancelled'])
 assert.equal(taskProgress(steps,3).items.length,2)
 assert.equal(JSON.stringify(steps),original)
})

test('drawing an existing net follows its symbol endpoints and does not project bends into copper',()=>{
 const board={parts:[{id:'V1',at:{x:4,y:2},sch:{x:10,y:20},pins:[{num:'1',symbol:{x:1,y:0},offset:{x:0,y:0}}]},{id:'R1',at:{x:18,y:9},sch:{x:50,y:30},pins:[{num:'2',symbol:{x:-1,y:0},offset:{x:0,y:0}}]}]}
 const cmd={op:'wire',view:'sch',from:'V1.1',to:'R1.2',points:[{x:11,y:30}]}
 const t={states:{s:board},steps:[{number:0,hash:'s',command:{op:'start'}},{number:1,hash:'s',command:cmd}]}
 assert.deepEqual(effectsFor(t,1,true)[0].points,[{x:11,y:20},{x:11,y:30},{x:49,y:30}])
 assert.deepEqual(effectsFor(t,1,false).map(e=>e.points),[[{x:4,y:2}],[{x:18,y:9}]])
 cmd.named=true;cmd.points=[]
 assert.equal(effectsFor(t,1,true).length,2)
})

const tape={states:{a:{parts:[{id:'R1',at:{x:1,y:1}}]},b:{parts:[]}},steps:Array.from({length:51},(_,i)=>({number:i,hash:i===10?'b':'a',command:{op:'move',id:'R1',at:{x:i,y:i}}}))}
test('cursor follows the visible side, track layer and via span without filtering the diagram',()=>{
 const element={id:'R6',bottom:true,at:{x:1,y:1},sch:{x:3,y:4},pins:[]}
 const board={layers:[{},{},{},{}],parts:[element],vias:[{id:'V2',start:1,end:3,at:{x:6,y:7}}],tracks:[{id:'T1',layer:2,points:[{x:1,y:1},{x:4,y:4}]}]}
 const events=[{op:'start'},{op:'place',id:'R6'},{op:'track',id:'T1'},{op:'via',id:'V2'}]
 const t={states:{s:board,initial:{...board,parts:[]}},steps:events.map((command,number)=>({command,number,hash:number?'s':'initial'}))}
 assert.equal(effectsFor(t,1)[0].layer,3)
 assert.deepEqual(effectsFor(t,1,false,new Set([3])),[])
 assert.deepEqual(effectsFor(t,1,true,new Set([3]))[0].points,[element.sch])
 assert.deepEqual(effectsFor(t,2,false,new Set([2])),[])
 assert.equal(effectsFor(t,3,false,new Set([1,3]))[0].layer,2)
 assert.deepEqual(effectsFor(t,3,false,new Set([1,2,3])),[])
})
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
