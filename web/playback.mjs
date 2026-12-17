export class IndexedFrames {
  constructor(directory,read,capacity=12){
    this.directory=directory
    this.read=read
    this.capacity=Math.max(1,capacity)
    this.cache=new Map()
    this.requests=new Map()
  }
  get cached(){return this.cache.size}
  cancel(){
    for(const item of this.requests.values())item.controller.abort()
    this.requests.clear()
  }
  load(n){
    if(this.cache.has(n)){
      const v=this.cache.get(n)
      this.cache.delete(n);this.cache.set(n,v)
      return v
    }
    if(this.requests.has(n))return this.requests.get(n).promise
    const controller=new AbortController()
    const {steps}=this.directory
    const promise=this.read(n,controller.signal).then(data=>{
      controller.signal.throwIfAborted()
      const {step,before,states,measurement,report}=data
      if(step.number!==n||step.hash!==steps[n]?.hash||!states[step.hash]||
        (n>0&&(before?.number!==n-1||before.hash!==steps[n-1].hash||!states[before.hash])))throw new Error('回放目录与步骤状态不一致')
      const pair=[]
      if(n)pair[n-1]=before
      pair[n]=step
      const value={step,project:states[step.hash],measurement,report,tape:{steps:pair,states}}
      this.cache.set(n,value)
      if(this.cache.size>this.capacity)this.cache.delete(this.cache.keys().next().value)
      return value
    }).finally(()=>{if(this.requests.get(n)?.controller===controller)this.requests.delete(n)})
    this.requests.set(n,{controller,promise})
    return promise
  }
}

export class Playback {
  constructor({length,load,show,animate,clear,select=()=>{},error=console.error}) {
    this.length=length
    this.target=0
    this.request=0
    this.jobs=new Set()
    this.disposed=false
    this.callbacks={load,show,animate,clear,select,error}
  }
  cancel() {
    for(const job of this.jobs)job.abort()
    this.jobs.clear()
    this.callbacks.clear()
  }
  dispose(){this.disposed=true;this.request++;this.cancel()}
  jump(n) {return this.navigate(n,false)}
  back() {return this.jump(this.target-1)}
  next() {return this.navigate(this.target+1,true)}
  replay() {
    if(this.disposed||this.target===0)return false
    this.cancel()
    this.effect(this.target)
    return true
  }
  effect(n){
    const job=new AbortController()
    this.jobs.add(job)
    const finish=()=>this.jobs.delete(job)
    const fail=err=>{finish();if(!job.signal.aborted)this.callbacks.error(err)}
    try{Promise.resolve(this.callbacks.animate(n,job.signal)).then(finish,fail)}
    catch(err){fail(err)}
  }
  navigate(n,motion) {
    if(this.disposed||!Number.isInteger(n)||n<0||n>=this.length)return false
    if(!motion)this.cancel()
    this.target=n
    const request=++this.request
    const current=()=>!this.disposed&&request===this.request
    const publish=state=>{if(current())this.callbacks.show(n,state)}
    const fail=err=>{if(current())this.callbacks.error(err)}
    this.callbacks.select(n)
    try{
      const state=this.callbacks.load(n)
      if(typeof state?.then==='function')state.then(publish,fail)
      else publish(state)
    }catch(err){fail(err)}
    if(motion)this.effect(n)
    return true
  }
}

export function taskProgress(steps,n){
 let begin=n
 while(begin>=0&&!steps[begin]?.command?.tasks?.length)begin--
 if(begin<0)return null
 const titles=steps[begin].command.tasks
 if(!Array.isArray(titles)||titles.length>256)return null
 const items=titles.map(title=>({title,state:'pending'}))
 let state='running'
 for(let i=begin+1;i<=n;i++){
  const s=steps[i],op=s?.command?.op
  if(!s)continue
  if(op==='pause')state='paused'
  if(op==='resume')state='running'
  if(op==='takeover'||op==='cancel'){state='cancelled';break}
  if(op==='finish'){state=items.some(item=>item.state!=='ok')?'review':'done';break}
  if(!s.task||s.actor!=='agent')continue
  const index=Number(String(s.task).split('.').at(-1))-1
  if(!Number.isInteger(index)||index<0||index>items.length||index>=256)continue
  items[index]={title:s.text||items[index]?.title,step:i,state:s.status}
 }
 if(state==='cancelled'||state==='review')for(const item of items)if(item.state==='pending')item.state='cancelled'
 return {state,items}
}

export function projectAt(tape,n){
 const step=tape.steps[n]
 if(step?.number!==n||!Number.isInteger(n)||n<0)throw new RangeError('步骤不存在')
 const stored=Object.hasOwn(tape.states,step.hash)?tape.states[step.hash]:undefined
 if(!tape.build||n===0||n===tape.steps.length-1)return stored
 const s=tape.build,base=tape.states[tape.steps[0].hash],final=tape.states[tape.steps.at(-1).hash]
 if(!base||!final)throw new RangeError('缺少起始或完成工程')
 const part=c=>{
   if(!c.pins.some(pin=>pin.net&&s.nets[pin.net]>n))return c
   return {...c,pins:c.pins.map(pin=>{
     if(!pin.net||s.nets[pin.net]<=n)return pin
     const item={...pin};delete item.net;return item
   })}
 }
 const p={...final}
 for(const key of ['outline','layers','rules'])if(s[key]>n)p[key]=base[key]
 if(s.silk>n)delete p.silk
 for(const key of ['cutouts','parts','wires','tracks','vias','zones']){
   if(!final[key])continue
   p[key]=final[key].filter((_,i)=>s[key][i]<=n)
 }
 p.parts=p.parts.map(part)
 return p
}

export function checkConstruction(tape){
 if(!tape.build)return
 const s=tape.build,steps=tape.steps
 if(!Array.isArray(steps)||steps.length<4||steps.length>5001||!tape.states||!Object.hasOwn(tape.states,steps[0]?.hash)||!Object.hasOwn(tape.states,steps.at(-1)?.hash))throw new Error('教学步骤目录不完整')
 const p=tape.states[steps.at(-1).hash],base=tape.states[steps[0].hash]
 const equalPoint=(a,b)=>a&&b&&a.x===b.x&&a.y===b.y
 const samePoints=(a=[],b=[])=>a.length===b.length&&a.every((pt,i)=>equalPoint(pt,b[i]))
 const used=new Set([0]),traces=new Map(),pins=new Map()
 const inspect=new Set(['inspect','check','simulate'])
 let done=false
 for(const [i,x] of steps.entries()){
  if(x?.number!==i||!x.command?.op||!x.hash||x.revision!==(i?steps[i-1].revision+Number(x.hash!==steps[i-1].hash):0))throw new Error('教学步骤序号或版本不一致')
  if(inspect.has(x.command.op)){done=true;used.add(i);if(x.hash!==steps.at(-1).hash)throw new Error('验收工程不一致')}
  else if(done||x.solution||x.report||x.stimulus||x.analysis||!i&&x.command.op!=='start')throw new Error('操作顺序不正确')
 }
 if(!p||!base||Object.keys(tape.states).length!==2||!s.nets||[base.parts,base.tracks,base.vias,base.wires,base.zones,base.cutouts,base.silk].some(a=>a?.length))throw new Error('无效的教学起点')
 const at=(n,op)=>Number.isInteger(n)&&n>0&&n<steps.length&&steps[n].command?.op===op
 for(const key of ['outline','layers','rules','silk'])if(key!=='silk'||p.silk?.length){
  if(!at(s[key],key))throw new Error('工程设置步骤无效')
  used.add(s[key])
 }
 const config=steps[s.outline].command
 if(config.points&&!samePoints(config.points,p.outline))throw new Error('板框与原始坐标不符')
 for(const [key,n] of Object.entries(s.nets)){
  if(!key||!at(n,'net')||steps[n].command.net!==key)throw new Error('网络索引不一致')
  used.add(n)
 }
 const nets=new Set()
 const multi=new Map()
 for(const [key,op] of Object.entries({parts:'place',wires:'wire',tracks:'track',vias:'via',zones:'zone',cutouts:'cutout'})){
  const objects=p[key]||[]
  if(!Array.isArray(s[key])||objects.length!==s[key].length)throw new Error('教学对象数量不一致')
  objects.forEach((o,i)=>{
    const n=s[key][i]
    if(!at(n,o.keepout?'keepout':op))throw new Error('教学对象步骤无效')
    const c=steps[n].command
    if(used.has(n)&&!['zones','tracks'].includes(key))throw new Error('对象步骤重复')
    used.add(n)
    if(key==='parts'){
     if(n<=Math.max(s.layers,s.outline,s.rules))throw new Error('器件放置早于板框设置')
     for(const pin of o.pins){
      pins.set(o.id+'.'+pin.num,pin.net)
      if(pin.net)nets.add(pin.net)
     }
    }
    if(key==='cutouts'&&!samePoints(o,c.points))throw new Error('开槽坐标不完整')
    if(key==='vias'&&((o.start??0)!==(c.start??0)||o.end!==c.end||o.hole!==c.hole||o.width!==c.width))throw new Error('过孔孔径或层对不一致')
    if((key==='parts'||key==='vias')&&!equalPoint(o.at,c.at))throw new Error('位置与目标对象不一致')
    if(key==='tracks'){
     if(o.width!==c.width)throw new Error('线宽与目标走线不一致')
     if(!traces.has(n))traces.set(n,[])
     traces.get(n).push(o)
    }
    if(key==='zones'){
     if(!multi.has(n))multi.set(n,[])
     multi.get(n).push(o)
     if(c.points&&!samePoints(c.points,o.points))throw new Error('铜区边界不一致')
    }
    if(key==='wires'&&(pins.get(o.from)!==c.net||pins.get(o.to)!==c.net||!!o.named!==!!c.named||!samePoints(o.points,c.points)))throw new Error('连线与端点不一致')
    if((key==='parts'||key==='vias')&&o.id!==c.id)throw new Error('位号与操作不一致')
    if(key==='parts'&&o.pins.some(pin=>pin.net&&(!at(s.nets[pin.net],'net')||s.nets[pin.net]<=n||steps[s.nets[pin.net]].command.net!==pin.net)))throw new Error('网络步骤与引脚不一致')
    if(key==='wires'&&(o.from!==c.from||o.to!==c.to||!(s.nets[c.net]<n)))throw new Error('原理图连线步骤无效')
    if(o.net&&(o.net!==c.net||!(s.nets[o.net]<n)))throw new Error('布线步骤与网络不一致')
    if(o.layer!=null&&o.layer!==(c.layer??0))throw new Error('布线步骤与铜层不一致')
  })
 }
 if(used.size!==steps.length||nets.size!==Object.keys(s.nets).length)throw new Error('存在未使用的步骤或网络')
 for(const [n,objects] of multi)if(!objects.some(o=>o.id===steps[n].command.id))throw new Error('铜区编号不一致')
 for(const [n,routes] of traces){
  const c=steps[n].command,parts=new Map()
  const key=(a,b)=>[a.x+','+a.y,b.x+','+b.y].sort().join(';')
  const edges=(list,fn)=>{if(!Array.isArray(list)||list.length<2)throw new Error('走线缺少折点');for(let i=1;i<list.length;i++)fn(key(list[i-1],list[i]))}
  if(!routes.some(o=>o.id===c.id&&(equalPoint(c.points?.[0],o.points[0])||equalPoint(c.points?.[0],o.points.at(-1)))))throw new Error('起始走线不一致')
  for(const t of routes)edges(t.points,k=>parts.set(k,(parts.get(k)||0)+1))
  edges(c.points,k=>{if(!parts.has(k))throw new Error('走线坐标不一致');if(parts.get(k)===1)parts.delete(k);else parts.set(k,parts.get(k)-1)})
  if(parts.size)throw new Error('缺少走线段')
 }
}

export function frame(tape,n) {
  const step=tape.steps[n]
  const project=projectAt(tape,n)
  if(!project||step?.number!==n)throw new RangeError('此步骤没有可验证的工程状态')
  let measurement=null,report=null
  for(let i=n;i>=0&&tape.steps[i]?.revision===step.revision;i--){
    const prev=tape.steps[i]
    if(!measurement&&(prev.command.op==='simulate'||prev.solution))measurement=prev
    report??=prev.report??null
    const restore=prev.status==='ok'&&(prev.command.op==='restore'||(['undo','redo'].includes(prev.command.op)&&['restore','clear'].includes(prev.command.label)))
    if(restore||measurement&&report)break
  }
  return {step,project,report,measurement}
}
const lampPalettes={red:['#7b2827','#ff4938'],green:['#194e3e','#21eb94'],amber:['#886123','#ffbd24'],white:['#a8b4b7','#efffff'],blue:['#293e80','#4da3ff']}
export function lampColor(part,on){
 const palette=Object.hasOwn(lampPalettes,part.light)?lampPalettes[part.light]:lampPalettes.red
 return palette[on?1:0]
}
export function emission(part,solution){
  if(part.kind!=='led')return 0
  const current=solution?.current?.[part.id]||0
  return current>0?Math.min(1,Math.sqrt(current/.012)):0
}
export function rotate(pt,angle=0) {
  const a=angle*Math.PI/180,c=Math.cos(a),s=Math.sin(a)
  return {x:pt.x*c-pt.y*s,y:pt.y*c+pt.x*s}
}
export function landings(part){
  if(!part.lands?.length)return part.pins
  return [...part.pins,...part.lands.map(x=>({...x,net:part.pins.find(pin=>pin.num===x.num)?.net}))]
}
export function endpoint(part,pin,sch=false) {
  const center=sch?part.sch:part.at
  const v=sch?pin.symbol:{...pin.offset,x:part.bottom?-pin.offset.x:pin.offset.x}
  const d=rotate(v,sch?part.schAngle:part.angle)
  return {x:center.x+d.x,y:center.y+d.y}
}
export function effectsFor(tape,n,sch=false,hidden) {
  const paths=motionPaths(tape,n,sch,hidden)
  return sch||!hidden?.size?paths:paths.filter(effect=>!hidden.has(effect.layer))
}
function motionPaths(tape,n,sch,hidden) {
  const {project:p,step}=frame(tape,n)
  const old=n?frame(tape,n-1).project:p
  const c=step.command,id=c.id||c.part?.id
  const objects=q=>[...q.parts,...q.tracks||[],...q.vias||[],...q.zones||[]]
  const ids=new Map()
  const find=(q,k)=>{
    if(!ids.has(q))ids.set(q,new Map(objects(q).map(a=>[a.id,a])))
    return ids.get(q).get(k)
  }
  const pos=o=>sch&&o?.sch?o.sch:o?.at
  const point=(ref,q=p)=>{
    const [key,...num]=(ref||'').split('.')
    const part=find(q,key)
    const pin=part?.pins?.find(a=>a.num===num.join('.'))
    return pin?endpoint(part,pin,sch):pos(part)||part?.points?.[0]
  }
  const line=(k,path,layer)=>{
    if(!sch&&layer==null&&k){
      const key=k.split('.')[0]
      const obj=find(p,key)||find(old,key)
      if(obj?.bottom)layer=(p.layers?.length||1)-1
      else if(obj?.start!=null){
        layer=obj.start
        while(layer<obj.end&&hidden?.has(layer))layer++
      }else layer=obj?.layer
    }
    return {id:k,points:path.filter(Boolean),layer:layer??0}
  }
  const before=find(old,id),after=find(p,id)
  if(c.op==='net')return [line(c.from,[point(c.from)]),line(c.to,[point(c.to)])]
  if(c.op==='track'&&tape.build&&c.points?.length)return [line(c.id,c.points,c.layer??0)]
  if(c.op==='zone'&&tape.build)return p.zones.filter(z=>!find(old,z.id)).map(z=>line(z.id,[...z.points,z.points[0]],z.layer))
  if(c.op==='outline'||c.op==='cutout')return sch?[]:[line(c.id,[...c.points,c.points[0]])]
  if(c.op==='wire'&&(c.named||!sch))return [line(c.from,[point(c.from)]),line(c.to,[point(c.to)])]
  if(c.op==='connect'||c.op==='wire')return [line(c.from,[point(c.from),...(sch?c.points||[]:[]),point(c.to)])]
  if(['route','layout','schematic','undo','redo','unroute'].includes(c.op)){
    const q=c.op==='unroute'?old:p
    if(c.op==='route'||c.op==='unroute')return (q.tracks||[]).filter(t=>!c.net||c.net===t.net).map(t=>line(t.id,t.points,t.layer))
    const prev=new Map(objects(old).map(a=>[a.id,a]))
    const changed=objects(q).filter(a=>JSON.stringify(prev.get(a.id))!==JSON.stringify(a))
    for(const a of objects(old))if(!find(q,a.id))changed.push(a)
    return changed.map(o=>line(o.id,o.points||[pos(prev.get(o.id)),pos(o)],o.layer))
  }
  if(step.report?.issues?.length)return step.report.issues.map(i=>line(i.object,[point(i.object)||i.at]))
  if(c.op==='simulate'&&!id)return p.parts.filter(c=>c.kind==='switch'||c.kind==='led').map(o=>line(o.id,[pos(o)]))
  const path=after?.points||before?.points||c.points
  if(path?.length)return [line(id,path,c.layer??after?.layer??before?.layer)]
  const points=[pos(before),pos(after)||point(c.from)||point(id,old)]
  if(c.op==='move'&&step.status==='rejected')points.push(c.at)
  if(!points.some(Boolean))return []
  return [line(id,points)]
}
