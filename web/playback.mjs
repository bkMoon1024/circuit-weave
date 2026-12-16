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

export function frame(tape,n) {
  const step=tape.steps[n]
  const project=tape.states[step?.hash]
  if(!project||step?.number!==n)throw new RangeError('此步骤没有可验证的工程状态')
  let measurement=null,report=null
  for(let i=n;i>=0&&tape.steps[i]?.revision===step.revision;i--){
    const prev=tape.steps[i]
    if(!measurement&&prev.command.op==='simulate')measurement=prev
    report??=prev.report
    if(measurement&&report)break
  }
  return {step,project,report,measurement}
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
