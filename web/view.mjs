import {effectsFor,endpoint,emission,lampColor,landings,projectAt} from './playback.mjs'
import {drawPCB,drawFootprint} from './pcb.mjs'
import {SolidRenderer,buildMesh,camera,heights} from './mesh.mjs'

const tau=Math.PI*2
const ink='#d9e9f0',gold='#f3c16c',mint='#50d6c6',slate='#8097a8'
const dist=(a,b)=>Math.hypot(a.x-b.x,a.y-b.y)
const offset=(p,x,y)=>({x:p.x+x,y:p.y+y})
function polygon(c,points,stroke,fill,width=1,closed=true) {
  if(!points.length)return
  c.beginPath()
  points.forEach(p=>c.lineTo(p.x,p.y));if(closed)c.closePath()
  if(fill){c.fillStyle=fill;c.fill()}
  if(stroke){c.strokeStyle=stroke;c.lineWidth=width;c.stroke()}
}
function line(c,points,color,width=1){polygon(c,points,color,null,width,false)}
function circle(c,p,r,fill,stroke=null,w=1){
  c.beginPath();c.arc(p.x,p.y,Math.max(.2,r),0,tau)
  if(fill){c.fillStyle=fill;c.fill()}
  if(stroke){c.strokeStyle=stroke;c.lineWidth=w;c.stroke()}
}
function text(c,p,t,color=ink,size=12,align='center',bold=false) {
  c.fillStyle=color;c.font=(bold?'600 ':'')+size+'px "Segoe UI","Microsoft YaHei",sans-serif'
  c.textAlign=align;c.textBaseline='middle';c.fillText(t,p.x,p.y)
}
function rect(c,x,y,w,h,r,fill,stroke,lw=1){
  c.beginPath();c.roundRect(x,y,w,h,r)
  if(fill){c.fillStyle=fill;c.fill()}
  if(stroke){c.strokeStyle=stroke;c.lineWidth=lw;c.stroke()}
}
function glow(c,p,r,color){
  const g=c.createRadialGradient(p.x,p.y,0,p.x,p.y,r)
  g.addColorStop(0,color+'bd');g.addColorStop(.3,color+'5a');g.addColorStop(1,color+'00')
  circle(c,p,r,g)
}
function boxOf(points){
  let x=Infinity,X=-Infinity,y=Infinity,Y=-Infinity
  for(const q of points){x=Math.min(x,q.x);X=Math.max(X,q.x);y=Math.min(y,q.y);Y=Math.max(Y,q.y)}
  if(!Number.isFinite(x))return {mid:{x:32,y:20},w:64,h:40}
  return {mid:{x:(x+X)/2,y:(y+Y)/2},w:Math.max(1,X-x),h:Math.max(1,Y-y)}
}
function nearestSegment(p,a,b) {
  const dx=b.x-a.x,dy=b.y-a.y
  const t=Math.min(1,Math.max(0,((p.x-a.x)*dx+(p.y-a.y)*dy)/(dx*dx+dy*dy||1)))
  return dist(p,offset(a,t*dx,t*dy))
}
function sym(c,o,s,selected,on,lit) {
  const color=selected?gold:ink
  if(o.glyph?.length){
    for(const m of o.glyph){
      if(!m.text)line(c,m.points.map(p=>({x:p.x*s,y:p.y*s})),color,Math.max(1,m.width*s))
    }
    return
  }
  if(o.pins.length===2){
    const [a,b]=o.pins.map(p=>p.symbol)
    const length=dist(a,b)
    if(length>.01){
      c.translate((a.x+b.x)*s/2,(a.y+b.y)*s/2)
      c.rotate(Math.atan2(b.y-a.y,b.x-a.x))
      const span=Math.max(length,15.24)
      s*=length/span
      o={...o,pins:[{symbol:{x:-span/2}},{symbol:{x:span/2}}]}
    }
  }
  const width=Math.max(1.2,Math.min(s*.35,2.7))
  c.strokeStyle=color;c.lineWidth=width;c.lineCap='round';c.lineJoin='round'
  const l=(a,col=color)=>line(c,a.map(([x,y])=>({x:x*s,y:y*s})),col,width)
  const dot=(x,y,r,fill,edge)=>circle(c,{x:x*s,y:y*s},r*s,fill,edge,width)
  const a=o.kind
  if(o.pins.length===2){
    const end=Math.max(...o.pins.map(p=>Math.abs(p.symbol.x)))
    const stub=x=>{l([[-end,0],[-x,0]]);l([[x,0],[end,0]])}
    if(a==='resistor'){
      stub(4.2);l([[-4.2,0],[-3.5,-1.6],[-2.1,1.6],[-.7,-1.6],[.7,1.6],[2.1,-1.6],[3.5,1.6],[4.2,0]])
    }else if(a==='capacitor'){stub(.9);l([[-.9,-2.7],[-.9,2.7]]);l([[.9,-2.7],[.9,2.7]])}
    else if(a==='inductor'){
      stub(4);c.beginPath();for(let i=-3;i<4;i+=2)c.arc(i*s,0,s,Math.PI,tau);c.stroke()
    }else if(a==='source'||a==='clock'||a==='sine'){
      stub(3.85);dot(0,0,3.85,'#142f40',color)
      if(a==='source'){l([[-2.9,0],[-.8,0]]);l([[-1.85,-1],[-1.85,1]]);l([[.9,0],[2.75,0]])}
      else if(a==='clock')l([[-2.7,1],[-1.8,1],[-1.8,-1],[0,-1],[0,1],[1.8,1],[1.8,-1],[2.7,-1]])
      else l(Array.from({length:25},(_,i)=>[(i-12)*.22,Math.sin(i*Math.PI/12)*1.2]))
    }else if(a==='led'||a==='diode'){
      stub(2);if(lit){c.save();c.globalAlpha=lit;glow(c,{x:0,y:0},s*6,lampColor(o,true));c.restore()}
      l([[-2,-2.6],[2,0],[-2,2.6],[-2,-2.6]]);l([[2,-2.6],[2,2.6]])
      if(a==='led')for(const i of [-1,1]){l([[i,-2.4],[i+1.7,-4.1],[i+.8,-4.1]],lit?lampColor(o,true):color);l([[i+1.7,-4.1],[i+1.7,-3.2]],color)}
    }else if(a==='switch'){
      stub(3);dot(-3,0,.49,'#182e40',color);dot(3,0,.49,'#182e40',color)
      l([[-3,0],[on?3:2.3,on?0:-3.15]],on?mint:gold)
    }else{stub(3);rect(c,-3*s,-2*s,6*s,4*s,2,'#1a3848',color,width)}
  }else if(o.pins.length===1){l([[0,0],[0,3.81]]);dot(0,0,1.25,'#142f40',color)}
  else{
    const hx=Math.max(3,Math.max(...o.pins.map(p=>Math.abs(p.symbol.x)))-2.54)
    const hy=Math.max(4.2,Math.max(...o.pins.map(p=>Math.abs(p.symbol.y)))+2.2)
    rect(c,-hx*s,-hy*s,hx*s*2,hy*s*2,2,'#142f40',color,width)
    for(const pin of o.pins){
      const {x,y}=pin.symbol,k=Math.sign(x)||1
      l([[x,y],[k*hx,y]])
      if(s>2.2)text(c,{x:k*(hx-.7)*s,y:y*s},pin.name||pin.num,color,Math.min(12,Math.max(8,1.6*s)),x<0?'left':'right')
    }
  }
}
export class CircuitView{
  constructor(host,{onLink=null,onPick=()=>{},onMove=()=>{},onPoint=()=>{},onHover=()=>{},onZoom=()=>{},onPan=()=>{}}={}){
    this.host=host
    this.events={onLink,onPick,onMove,onPoint,onHover,onZoom,onPan}
    const layer=()=>{
      const el=document.createElement('canvas')
      el.style.cssText='position:absolute;inset:0;width:100%;height:100%;pointer-events:none;'
      host.append(el);return el
    }
    this.solid=layer();this.canvas=layer();this.fx=layer()
    this.ctx=this.canvas.getContext('2d');this.effects=this.fx.getContext('2d')
    this.state={mode:'pcb',zoom:1,yaw:-.43,pitch:.83,dx:0,dy:0,explode:0,hidden:new Set(),parts:true,labels:true,grid:true,air:true,active:0,dim:false}
    this.jobs=new Map();this.serial=0;this.frame=0;this.targets=[]
    this.controller=new AbortController()
    if(getComputedStyle(host).position==='static')host.style.position='relative'
    host.style.touchAction='none'
    const signal=this.controller.signal
    for(const [event,fn] of Object.entries({pointerdown:'down',pointermove:'move',pointerup:'up',pointercancel:'cancelDrag',lostpointercapture:'cancelDrag',wheel:'wheel',contextmenu:'context'})){
      host.addEventListener(event,e=>this[fn](e),{signal,passive:false})
    }
    this.observer=new ResizeObserver(()=>this.resize());this.observer.observe(host)
    this.resize()
  }
  resize(){
    const w=this.host.clientWidth,h=this.host.clientHeight
    if(!w||!h)return
    this.w=w;this.h=h;this.dpr=Math.min(2,window.devicePixelRatio||1)
    for(const el of [this.canvas,this.solid,this.fx]){
      el.width=Math.floor(w*this.dpr);el.height=Math.floor(h*this.dpr)
    }
    for(const c of [this.ctx,this.effects]){c.setTransform(this.dpr,0,0,this.dpr,0,0);c.lineCap='round';c.lineJoin='round'}
    this.draw()
  }
  update(project,options={}){
    this.p=project;Object.assign(this.state,options);this.mesh=null
    if(!this.w||!this.h)this.resize();else this.draw()
  }
  fit(){Object.assign(this.state,{dx:0,dy:0,zoom:1,yaw:-.43,pitch:.83});this.draw();this.events.onZoom(1)}
  zoom(k,pos={x:this.w/2,y:this.h/2}){
    const s=this.state,z=Math.min(20,Math.max(.18,s.zoom*k)),ratio=z/s.zoom
    s.dx=(s.dx+this.w/2-pos.x)*ratio+pos.x-this.w/2
    s.dy=(s.dy+this.h/2-pos.y)*ratio+pos.y-this.h/2
    s.zoom=z;this.draw();this.events.onZoom(z)
  }
  location(e){const b=this.host.getBoundingClientRect();return {x:e.clientX-b.left,y:e.clientY-b.top}}
  context(e){e.preventDefault()}
  wheel(e){e.preventDefault();this.zoom(Math.exp(-e.deltaY*.0014),this.location(e))}
  down(e){
    if(!this.p||!this.mid||e.target!==this.host||this.drag)return
    e.preventDefault();this.host.setPointerCapture(e.pointerId)
    const q=this.location(e)
    const s=this.state,forcePan=e.button!==0||e.shiftKey
    const wire=!forcePan&&this.events.onLink&&s.editable&&s.mode!=='3d'&&(!s.tool||['track','connect'].includes(s.tool))
    const contact=wire?this.nearestPin(q,e.pointerType==='touch'?14:9):null
    this.drag={start:q,last:q,target:contact||this.hit(q),forcePan,moved:false,id:e.pointerId,contact,mode:s.mode,touch:e.pointerType==='touch'}
  }
  move(e){
    if(!this.p||!this.mid)return
    const pos=this.location(e),s=this.state,d=this.drag
    if(!d){
      const hit=this.hit(pos)
      this.host.style.cursor=hit?'pointer':s.tool?'crosshair':'grab'
      this.cursor=pos
      if(this.state.preview?.length)this.paintOverlay()
      this.events.onHover(hit,this.world(pos))
      return
    }
    if(e.pointerId!==d.id)return
    if(dist(pos,d.start)>4)d.moved=true
    if(!d.moved)return
    const dx=pos.x-d.last.x,dy=pos.y-d.last.y
    if(d.contact){
      d.last=pos;d.over=this.nearestPin(pos,d.touch?18:12)
      this.cursor=pos
      this.events.onHover(d.over||d.contact,this.world(pos))
      this.paintOverlay()
    }else if(!d.forcePan&&d.target?.type==='part'&&s.editable&&!s.tool){
      d.last=pos;d.preview=true;this.paintOverlay()
    }else if(s.mode==='3d'&&!d.forcePan){
      s.yaw+=dx*.009;s.pitch=Math.min(3.1,Math.max(.04,s.pitch+dy*.008));this.draw()
    }else{s.dx+=dx;s.dy+=dy;this.draw();this.events.onPan(s.dx,s.dy)}
    d.last=pos
  }
  cancelDrag(e){if(e&&this.drag&&e.pointerId!==this.drag.id)return;this.drag=null;this.paintOverlay()}
  up(e){
    const d=this.drag;if(!d||e.pointerId!==d.id)return
    const pos=this.location(e);this.drag=null;this.paintOverlay()
    if(d.forcePan)return
    if(d.contact&&(d.moved||dist(d.start,pos)>4)){
      if(!this.state.editable||this.state.mode!==d.mode)return
      const end=this.nearestPin(pos,d.touch?18:12)
      this.events.onLink(d.contact,end,this.world(pos))
    }else if(d.preview){
      const a=this.world(d.start),b=this.world(pos),part=this.p.parts.find(v=>v.id===d.target.id)
      if(a&&b&&part)this.events.onMove(part,offset(this.sch?part.sch:part.at,b.x-a.x,b.y-a.y))
    }else if(!d.moved){
      if(d.target)this.events.onPick(d.target,this.world(pos))
      else this.events.onPoint(this.world(pos))
    }
  }
  nearestPin(p,tolerance=0){
    let best=null,min=Infinity
    for(const t of this.targets){
      if(t.type!=='pin'||t.mechanical)continue
      const gap=dist(t.at,p)
      if(gap<=Math.max(t.radius,tolerance)&&gap<min){min=gap;best=t}
    }
    return best
  }
  hit(p){
    const pin=this.nearestPin(p)
    if(pin)return pin
    const d=this.targets
    for(let i=d.length-1;i>=0;i--){
      const t=d[i]
      if(t.b?nearestSegment(p,t.at,t.b)<=t.radius:dist(p,t.at)<=t.radius)return t
    }
    return null
  }
  world(pos){
    const s=this.state,x=(pos.x-this.ox)/this.scale,y=(pos.y-this.oy)/this.scale
    if(s.mode!=='3d')return {x:this.mid.x+(s.flip?-x:x),y:this.mid.y+y}
    const c=Math.cos(s.yaw),d=Math.sin(s.yaw),v=Math.cos(s.pitch)
    if(Math.abs(v)<.045)return null
    const f=(y+Math.sin(s.pitch)*(this.zs[s.active]-this.cam.mid[2]))/v
    return {x:this.mid.x+x*c+f*d,y:this.mid.y-x*d+f*c}
  }
  project(q,z=0){
    if(!q)return {x:0,y:0}
    if(this.state.mode==='3d'){
      const [x,y]=this.cam.project([q.x,q.y,z]);return {x:x+this.ox,y:y+this.oy}
    }
    return {x:this.ox+(q.x-this.mid.x)*this.scale*(this.state.flip?-1:1),y:this.oy+(q.y-this.mid.y)*this.scale}
  }
  draw(){
    if(!this.p||!this.w||!this.h)return
    const p=this.p,s=this.state,c=this.ctx,w=this.w,h=this.h
    this.sch=s.mode==='sch';this.targets=[]
    this.ox=w/2+s.dx;this.oy=h/2+s.dy
    this.pageParts=this.sch&&s.sheet?p.parts.filter(c=>(c.sheet||'/')===s.sheet):p.parts
    if(!this.pageParts.length)this.pageParts=p.parts
    const bounds=boxOf(this.sch&&this.pageParts.length?this.pageParts.flatMap(a=>[a.sch,...a.pins.map(b=>endpoint(a,b,true))]):s.fitPoints||p.outline)
    this.mid=bounds.mid
    const {w:pw,h:ph}=bounds
    this.zs=heights(p,s.explode)
    const three=s.mode==='3d'
    const border=w<500?25:55
    const aw=this.sch?Math.max(42,pw+18):three?Math.hypot(pw,ph)+4:pw
    const ah=this.sch?Math.max(30,ph+20):three?Math.max(ph+7,-this.zs.at(-1)+ph*.8+12):ph
    this.scale=Math.max(.005,Math.min(Math.max(50,w-border*2)/aw,Math.max(50,h-border*2)/ah))*s.zoom
    this.cam=camera(s.yaw,s.pitch,[this.mid.x,this.mid.y,this.zs.at(-1)/2+1.8],this.scale)
    c.clearRect(0,0,w,h)
    this.solid.style.display=three?'':'none'
    if(s.empty){this.solid.style.display='none';this.drawGrid()}
    else if(three)this.drawSolid()
    else{
      if(s.grid&&this.sch)this.drawGrid()
      if(this.sch)this.drawDiagram()
      else this.drawBoard()
    }
    this.paintOverlay()
  }
  drawGrid(){
    const c=this.ctx
    let step=this.scale*(this.sch?2.54:2)
    while(step<12)step*=2
    while(step>35)step/=2
    const o=this.project({x:0,y:0})
    c.fillStyle='#6c93a442'
    for(let x=o.x%step;x<this.w;x+=step)for(let y=o.y%step;y<this.h;y+=step)c.fillRect(Math.round(x),Math.round(y),1.35,1.35)
  }
  drawSolid(){
    const {p,state:s,ctx:c,scale,zs}=this
    if(!this.renderer)this.renderer=new SolidRenderer(this.solid)
    if(!this.mesh){this.mesh=buildMesh(p,{...s,packed:!!this.renderer.gl});this.renderer.set(this.mesh)}
    this.renderer.draw(this.cam,this.w,this.h,this.ox,this.oy,s.clipX)
    if(this.mesh.limited){
      text(c,{x:this.w/2,y:this.h/2},'模型过大，请隐藏非必要层或使用 PCB 2D',ink,14)
      return
    }
    if(this.mesh.simplified)text(c,{x:14,y:this.h-38},'简化封装预览',slate,12,'left')
    if(s.parts!==false)for(const part of p.parts){
      if(part.dnp||s.hidden.has(part.bottom?zs.length-1:0)||part.at.x>s.clipX)continue
      const sign=part.bottom?-1:1,base=part.bottom?zs.at(-1):0
      const center=this.project(part.at,base+sign*({led:5,source:4,capacitor:5,switch:3.4}[part.kind]||2))
      this.targets.push({id:part.id,type:'part',at:center,radius:Math.max(10,scale*4.4)})
      const light=emission(part,s.solution)
      if(light>0){c.save();c.globalAlpha=light;glow(c,center,Math.min(60,scale*4.7),lampColor(part,true));c.restore()}
      if(s.labels&&scale>2&&(part.id===s.selected||p.parts.length<=40||scale>12||part.pins.length>8)){
        const at=offset(center,0,-Math.min(48,scale*4.4)-10)
        line(c,[offset(center,0,-3),offset(at,0,9)],'#a5c9cb9c')
        const width=10+part.id.length*7.5
        rect(c,at.x-width/2,at.y-10,width,20,5,part.id===s.selected?'#f8bc61':'#112637e8','#85a4a96e')
        text(c,at,part.id,part.id===s.selected?'#102532':ink,11,'center',true)
      }
    }
  }
  netPoints(sch) {
    const nets=new Map(),refs=new Map()
    for(const part of (sch?this.pageParts:this.p.parts))for(const pin of (sch?part.pins:landings(part))){
      const ref=part.id+'.'+pin.num,at=this.project(endpoint(part,pin,sch))
      const d={part,pin,ref,at}
      refs.set(refs.has(ref)?ref+'@'+refs.size:ref,d)
      if(pin.net){
        if(!nets.has(pin.net))nets.set(pin.net,[])
        nets.get(pin.net).push(d)
      }
    }
    return {nets,refs}
  }
  drawDiagram(){
    const {ctx:c,state:s,scale:k,p}=this
    const {nets,refs}=this.netPoints(true)
    const byNet=new Map(),named=new Set()
    const annotations=[]
    for(const w of p.wires||[]){
      const name=refs.get(w.from)?.pin.net
      if(!byNet.has(name))byNet.set(name,[])
      byNet.get(name).push(w)
    }
    for(const [net,pins] of nets){
      const explicit=byNet.get(net)||[]
      const sets=new Map(pins.map(a=>[a.ref,a.ref]))
      const root=k=>{while(sets.get(k)!==k){sets.set(k,sets.get(sets.get(k)));k=sets.get(k)}return k}
      const connect=(a,b,points=[],labels=false)=>{
        if(!a||!b)return
        if(!sets.has(a.ref)||!sets.has(b.ref))return
        const x=root(a.ref),y=root(b.ref)
        if(x===y)return
        sets.set(y,x)
        if(labels||a.part.sheet!==b.part.sheet){named.add(a.ref);named.add(b.ref);return}
        const mid=(a.at.x+b.at.x)/2
        let path=points.length?points.map(v=>this.project(v)):[{x:mid,y:a.at.y},{x:mid,y:b.at.y}]
        if(!points.length&&Math.abs(a.at.x-b.at.x)>1&&Math.abs(a.at.y-b.at.y)>1){
          const xfirst=Math.abs(a.pin.symbol.x)>0&&a.part.schAngle%180===0
          path=xfirst?[{x:b.at.x,y:a.at.y}]:[{x:a.at.x,y:b.at.y}]
        }
        const pts=[a.at,...path,b.at]
        const color=net===s.net?gold:'#53baa9'
        line(c,pts,'#112531',4.6);line(c,pts,color,net===s.net?3:1.75)
        for(let i=1;i<pts.length;i++)this.targets.push({type:'net',id:net,net,at:pts[i-1],b:pts[i],radius:4})
      }
      for(const w of explicit)connect(refs.get(w.from),refs.get(w.to),w.points,w.named)
      if(s.drawingWires)continue
      if(!explicit.length&&pins.length===3&&pins[0].at.y===pins[1].at.y){
        const [a,b,branch]=pins
        const y=this.world(a.at).y
        const tap=this.world(branch.at)
        connect(a,b)
        connect(a,branch,[{x:tap.x,y}])
        circle(c,this.project({x:tap.x,y}),2.3,net===s.net?gold:'#53baa9')
      }else for(let i=1;i<pins.length;i++)connect(pins[i-1],pins[i],[],pins.length>6)
    }
    for(const part of this.pageParts){
      const at=this.project(part.sch)
      const active=part.id===s.selected
      c.save();c.translate(at.x,at.y);c.rotate((part.schAngle||0)*Math.PI/180)
      sym(c,part,k,active,s.stimulus?.switches?.[part.id],emission(part,s.solution))
      c.restore()
      if(part.glyph?.length){
        const world=q=>this.project(endpoint(part,{symbol:q},true))
        let unit=0
        for(const m of part.glyph){
          if(!m.text)continue
          const ref=m.role==='reference',value=m.role==='value',pin=m.role==='pin-name'
          if(!s.labels||pin&&k<7||value&&(k<5||part.label.length>18&&k<9)||k<1.6&&!active)continue
          const font=Math.min(ref?17:14,Math.max(ref?10:8,k*m.size))
          const suffix=ref&&part.units?.length>1?String.fromCharCode(65+(unit++%26)):''
          annotations.push({at:world(m.points[0]),str:ref?part.id+suffix:value?part.label:m.text,color:active?gold:ref?ink:'#a1c4ce',font,priority:active?0:ref?1:value?3:4})
        }
        const centers=part.units?.length?part.units.map(u=>world(u.offset)):[at]
        for(const pos of centers)this.targets.push({id:part.id,type:'part',at:pos,radius:Math.max(6,Math.min(6*k,k*3.4))})
        continue
      }
      if(s.labels){
        const tall=part.pins.length===2?Math.abs(endpoint(part,part.pins[0],true).x-endpoint(part,part.pins[1],true).x)<.01:part.schAngle%180!==0
        const dy=part.pins.length>3?Math.max(...part.pins.map(pin=>Math.abs(pin.symbol.y)))+4.6:5.4
        const label=tall?offset(at,4.7*k,0):offset(at,0,-dy*k)
        text(c,label,part.id,active?gold:ink,Math.max(11,Math.min(16,k*2.25)),tall?'left':'center',true)
        if(k>2&&(this.pageParts.length<30||k>6))text(c,tall?offset(label,0,16):offset(at,0,dy*k),part.label,'#a1bcca',Math.min(13,Math.max(10,k*1.8)),tall?'left':'center')
      }
      this.targets.push({id:part.id,type:'part',at,radius:Math.max(8,Math.min(9*k,k*(part.pins.length>3?8:4.5)))})
    }
    for(const d of refs.values()){
      const color=d.pin.nc?slate:!d.pin.net?'#ed887a':d.pin.net===s.net?gold:mint
      circle(c,d.at,Math.min(5,Math.max(2.1,k*.43)),color,'#102739',1)
      this.targets.push({type:'pin',id:d.part.id,ref:d.ref,net:d.pin.net,mechanical:d.pin.mechanical,at:d.at,radius:8})
    }
    if(s.labels&&k>2.6)for(const [name,pins] of nets){
      if(name!==s.net&&/(^|\/)N\$\d+$/.test(name))continue
      const labelled=pins.filter(pin=>named.has(pin.ref))
      for(const pin of labelled.length?labelled:[pins[0]]){
        const right=pin.at.x>=this.project(pin.part.sch).x
        annotations.push({at:offset(pin.at,right?5:-5,-9),str:name,color:name===s.net?gold:'#7bbcb5',font:10,align:right?'left':'right',priority:name===s.net?0:2})
      }
    }
    const cells=new Set()
    for(const a of annotations.sort((x,y)=>x.priority-y.priority)){
      if(a.at.x<0||a.at.x>this.w||a.at.y<0||a.at.y>this.h)continue
      c.font=a.font+'px "Segoe UI","Microsoft YaHei",sans-serif'
      const w=c.measureText(a.str).width+4
      const x=a.at.x-(a.align==='right'?w:a.align==='left'?0:w/2)
      const used=[]
      for(let i=Math.floor(x/6);i<=Math.floor((x+w)/6);i++)for(let j=Math.floor((a.at.y-a.font/2)/5);j<=Math.floor((a.at.y+a.font/2)/5);j++)used.push(i+','+j)
      if(used.some(k=>cells.has(k)))continue
      for(const k of used)cells.add(k)
      text(c,a.at,a.str,a.color,a.font,a.align,a.priority<=1)
    }
  }
  drawBoard(){drawPCB(this)}
  ghost(obj,pos,alpha,angle){
    const c=this.effects
    c.save();c.globalAlpha=alpha;c.translate(pos.x,pos.y)
    if(this.state.mode==='3d'){
      c.transform(Math.cos(this.state.yaw),Math.sin(this.state.yaw)*Math.cos(this.state.pitch),-Math.sin(this.state.yaw),Math.cos(this.state.yaw)*Math.cos(this.state.pitch),0,0)
    }
    c.rotate(((this.sch?obj.schAngle:obj.angle)||0)*Math.PI/180+angle)
    if(this.sch)sym(c,obj,this.scale,true,this.state.stimulus?.switches?.[obj.id],false)
    else drawFootprint(c,obj,this.scale,true)
    c.restore()
  }
  animate(tape,n,signal,{replay=false}={}){
    const step=tape.steps[n],effects=effectsFor(tape,n,this.sch,this.state.hidden)
    const moving=['move','place','rotate','remove','layout','flip'].includes(step.command.op)
    if(moving){
     const final=projectAt(tape,n),before=n?projectAt(tape,n-1):null
     for(const effect of effects){
      const part=final.parts.find(c=>c.id===effect.id)||before?.parts.find(c=>c.id===effect.id)
      if(part)effect.part=part
     }
    }
    if(signal?.aborted||!effects.length||matchMedia('(prefers-reduced-motion: reduce)').matches)return Promise.resolve()
    const key=++this.serial
    return new Promise(done=>{
      const finish=()=>{
        this.jobs.delete(key);signal?.removeEventListener('abort',finish);done()
        if(!this.jobs.size)this.paintOverlay()
      }
      this.jobs.set(key,{start:performance.now(),rate:replay?0.5:1,effects,step,finish})
      signal?.addEventListener('abort',finish,{once:true});this.startPaint()
    })
  }
  startPaint(){
    if(this.frame||!this.jobs.size)return
    this.frame=requestAnimationFrame(()=>{this.frame=0;this.paintOverlay();this.startPaint()})
  }
  clear(){
    cancelAnimationFrame(this.frame);this.frame=0
    for(const job of [...this.jobs.values()])job.finish()
    this.paintOverlay()
  }
  paintOverlay(){
    const c=this.effects
    if(!this.w)return
    c.clearRect(0,0,this.w,this.h)
    if(this.state.preview?.length){
      const path=this.state.preview.map(q=>this.project(q))
      line(c,path,mint,2)
      for(const p of path)circle(c,p,3.6,gold)
      if(this.cursor){
        c.setLineDash([5,4]);line(c,[path.at(-1),this.cursor],mint,1.6);c.setLineDash([])
        circle(c,this.cursor,5,null,mint,1.5)
      }
    }
    if(this.drag?.contact&&this.drag.moved){
      const {contact,over,last}=this.drag
      const a=contact.at,b=over?.at||last,dx=b.x-a.x,dy=b.y-a.y
      const m=Math.min(Math.abs(dx),Math.abs(dy))
      const bend=this.sch?{x:b.x,y:a.y}:{x:a.x+Math.sign(dx)*m,y:a.y+Math.sign(dy)*m}
      const conflict=over&&contact.net&&over.net&&contact.net!==over.net
      const color=conflict?'#ff755c':over?gold:mint
      line(c,[a,bend,b],'#0c1c28b0',5)
      line(c,[a,bend,b],color,2.3)
      circle(c,a,6,'#101820',color,2);circle(c,b,over?10:5,'#10182055',color,2)
      const label=conflict?'网络不同':contact.ref+(over?' → '+over.ref:'')
      const w=c.measureText(label).width+26
      const tip={x:Math.min(this.w-w/2-5,Math.max(w/2+5,b.x)),y:b.y>44?b.y-28:b.y+28}
      rect(c,tip.x-w/2,tip.y-12,w,24,3,'#112637eb',color)
      text(c,tip,label,color,12,'center',true)
    }
    if(this.drag?.preview){
      const {start,last,target}=this.drag
      const obj=this.p.parts.find(x=>x.id===target.id)
      line(c,[start,last],mint,1.5);circle(c,last,14,'#4dd9c839',mint,1.5)
      if(obj)this.ghost(obj,offset(target.at,last.x-start.x,last.y-start.y),.78,0)
    }
    for(const [key,job] of this.jobs){
      const elapsed=(performance.now()-job.start)*job.rate
      if(elapsed>860){job.finish();continue}
      const k=1-(1-Math.min(1,elapsed/650))**3
      const col=job.step.status==='ok'?mint:'#ff836e'
      c.globalAlpha=Math.min(1,(860-elapsed)/180)
      for(const e of job.effects.slice(0,150)){
        const pts=e.points.map(q=>this.project(q,this.zs[e.layer]||0))
        if(!pts.length)continue
        if(pts.length===1||dist(pts[0],pts.at(-1))<.1){
          if(job.step.command.op==='place')pts.unshift({x:Math.max(20,pts[0].x-125),y:Math.max(35,pts[0].y-80)})
          else pts.unshift(offset(pts[0],-42,-30))
        }
        const v=(pts.length-1)*k,a=Math.min(pts.length-2,Math.floor(v))
        const pos=offset(pts[a],(pts[a+1].x-pts[a].x)*(v-a),(pts[a+1].y-pts[a].y)*(v-a))
        line(c,[...pts.slice(0,a+1),pos],col+'aa',3.5);circle(c,pos,7+6*k,col+'28',col,1.5)
        if(e.part&&key===this.serial&&k<1){
          const removed=job.step.command.op==='remove'
          const rotation=job.step.command.op==='rotate'?-Math.PI/2*(1-k):0
          const ghostPos=removed?offset(pts.at(-1),0,-25*k):pos
          this.ghost(e.part,ghostPos,removed?.75*(1-k):.75,rotation)
        }
        if(key===this.serial&&e===job.effects[0]){
          if(elapsed>540)circle(c,pos,6+Math.min(1,(elapsed-540)/260)*16,null,col,1.4)
          polygon(c,[[0,0],[2,22],[8,16],[13,26],[18,23],[13,14],[21,13]].map(([x,y])=>offset(pos,x,y)),'#fff',col,1.5)
          const label=({agent:'Agent',student:'学生',example:'演示',engine:'检查'})[job.step.actor]||'操作'
          rect(c,pos.x+18,pos.y+21,52,22,6,col)
          text(c,offset(pos,44,32),label,'#0f2434',12,'center',true)
        }
      }
      c.globalAlpha=1
    }
  }
  destroy(){this.clear();this.controller.abort();this.observer.disconnect();this.renderer?.destroy();this.canvas.remove();this.solid.remove();this.fx.remove()}
}
