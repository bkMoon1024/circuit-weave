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

export function frame(tape,n) {
  const step=tape.steps[n]
  const project=tape.states[step?.hash]
  if(!project||step?.number!==n)throw new RangeError('此步骤没有可验证的工程状态')
  let measurement=null,report=null
  for(let i=n;i>=0&&tape.steps[i].revision===step.revision;i--){
    const prev=tape.steps[i]
    if(!measurement&&prev.command.op==='simulate')measurement=prev
    report??=prev.report
    if(measurement&&report)break
  }
  return {step,project,report,measurement}
}
export function rotate(pt,angle=0) {
  const a=angle*Math.PI/180,c=Math.cos(a),s=Math.sin(a)
  return {x:pt.x*c-pt.y*s,y:pt.y*c+pt.x*s}
}
export function endpoint(part,pin,sch=false) {
  const center=sch?part.sch:part.at
  const v=sch?pin.symbol:{...pin.offset,x:part.bottom?-pin.offset.x:pin.offset.x}
  const d=rotate(v,sch?part.schAngle:part.angle)
  return {x:center.x+d.x,y:center.y+d.y}
}
export function effectsFor(tape,n,sch=false) {
  const {project:p,step}=frame(tape,n)
  const old=n?frame(tape,n-1).project:p
  const c=step.command,id=c.id||c.part?.id
  const objects=q=>[...q.parts,...q.tracks||[],...q.vias||[],...q.zones||[]]
  const find=(q,k)=>objects(q).find(a=>a.id===k)
  const pos=o=>sch&&o?.sch?o.sch:o?.at
  const point=(ref,q=p)=>{
    const [key,...num]=(ref||'').split('.')
    const part=find(q,key)
    const pin=part?.pins?.find(a=>a.num===num.join('.'))
    return pin?endpoint(part,pin,sch):pos(part)||part?.points?.[0]
  }
  const line=(k,path,layer=0)=>({id:k,points:path.filter(Boolean),layer})
  const before=find(old,id),after=find(p,id)
  if(c.op==='connect')return [line(c.from,[point(c.from),...c.points||[],point(c.to)])]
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
