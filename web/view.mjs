import {effectsFor,endpoint,rotate} from './playback.mjs'
import {SolidRenderer,buildMesh,camera,heights} from './mesh.mjs'

const tau=Math.PI*2
const ink='#d9e9f0',gold='#f3c16c',mint='#50d6c6',slate='#8097a8'
const dist=(a,b)=>Math.hypot(a.x-b.x,a.y-b.y)
const offset=(p,x,y)=>({x:p.x+x,y:p.y+y})
const fmt=v=>Number(v.toFixed(2)).toString()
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
      stub(2);if(lit)glow(c,{x:0,y:0},s*6,'#ff6845')
      l([[-2,-2.6],[2,0],[-2,2.6],[-2,-2.6]]);l([[2,-2.6],[2,2.6]])
      if(a==='led')for(const i of [-1,1]){l([[i,-2.4],[i+1.7,-4.1],[i+.8,-4.1]],lit?'#ffb078':color);l([[i+1.7,-4.1],[i+1.7,-3.2]],color)}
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
function package2D(c,part,s,selected,on,lit){
  const k=part.kind,col=selected?gold:'#b9d8ca'
  const d=part.pins.reduce((v,p)=>({x:Math.max(v.x,Math.abs(p.offset.x)),y:Math.max(v.y,Math.abs(p.offset.y))}),{x:0,y:0})
  const w=Math.max(4.8,d.x*2+2.5)*s,h=Math.max(4.5,d.y*2+3)*s
  c.lineWidth=1.25
  if(k==='led'||k==='capacitor'){
    const r=(k==='led'?2.95:3.65)*s
    if(lit)glow(c,{x:0,y:0},r*2.5,'#ff462a')
    circle(c,{x:0,y:0},r,lit?'#f55031b0':'#143740ba',col,1.4)
    if(k==='led')line(c,[{x:r*.81,y:-r*.55},{x:r*.81,y:r*.55}],col,1.8)
  }else if(k==='resistor'||k==='diode'||k==='inductor'){
    const size=Math.max(1.1,d.x*.7)
    rect(c,-size*s,-1.42*s,2*size*s,2.84*s,.6*s,'#173e41ce',col,1.2)
    for(const v of [-.5,-.25,.05,.55])rect(c,size*s*v,-1.3*s,.26*s,2.6*s,0,'#8bb6af',null)
  }else if(k==='switch'){
    rect(c,-4.6*s,-3.15*s,9.2*s,6.3*s,.55*s,'#133241ed',col,1.3)
    rect(c,-2.5*s,-1.3*s,5*s,2.6*s,.4*s,'#0c1e2a',col)
    rect(c,(on?.1:-2.4)*s,-1.2*s,2.3*s,2.4*s,.35*s,on?mint:'#e6e5db',null)
  }else if(k==='pin'||k==='ground'){circle(c,{x:0,y:0},s*1.7,null,col,1.3)}
  else{
    rect(c,-w/2,-h/2,w,h,.6*s,'#153443c9',col,1.4)
    if(k==='source'||k==='clock'||k==='sine')line(c,[{x:0,y:-h/2},{x:0,y:h/2}],col,1)
    else {circle(c,{x:-w*.26,y:-h*.31},s*.45,col);if(s>4&&part.pins.length>3)text(c,{x:0,y:0},k==='timer'?'555':k.toUpperCase().slice(0,4),ink,Math.min(s*1.3,14))}
  }
  return k==='switch'?{w:9.2,h:6.3}:k==='led'?{w:5.9,h:5.9}:k==='capacitor'?{w:7.3,h:7.3}:{w:w/s,h:h/s}
}

export class CircuitView{
  constructor(host,{onPick=()=>{},onMove=()=>{},onPoint=()=>{},onHover=()=>{},onZoom=()=>{}}={}){
    this.host=host
    this.events={onPick,onMove,onPoint,onHover,onZoom}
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
    this.p=project;Object.assign(this.state,options);this.mesh=null;this.draw()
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
    if(!this.p||e.target!==this.host)return
    e.preventDefault();this.host.setPointerCapture(e.pointerId)
    const q=this.location(e)
    this.drag={start:q,last:q,target:this.hit(q),forcePan:e.button!==0||e.shiftKey,moved:false,id:e.pointerId}
  }
  move(e){
    if(!this.p)return
    const pos=this.location(e),s=this.state,d=this.drag
    if(!d){
      const hit=this.hit(pos)
      this.host.style.cursor=hit?'pointer':s.tool?'crosshair':'grab'
      this.events.onHover(hit,this.world(pos))
      return
    }
    if(e.pointerId!==d.id)return
    if(dist(pos,d.start)>4)d.moved=true
    if(!d.moved)return
    const dx=pos.x-d.last.x,dy=pos.y-d.last.y
    if(!d.forcePan&&d.target?.type==='part'&&s.editable&&!s.tool){
      d.preview=true;this.paintOverlay()
    }else if(s.mode==='3d'&&!d.forcePan){
      s.yaw+=dx*.009;s.pitch=Math.min(3.1,Math.max(.04,s.pitch+dy*.008));this.draw()
    }else{s.dx+=dx;s.dy+=dy;this.draw()}
    d.last=pos
  }
  cancelDrag(){this.drag=null;this.paintOverlay()}
  up(e){
    const d=this.drag;if(!d||e.pointerId!==d.id)return
    const pos=this.location(e);this.drag=null;this.paintOverlay()
    if(d.forcePan)return
    if(d.preview){
      const a=this.world(d.start),b=this.world(pos),part=this.p.parts.find(v=>v.id===d.target.id)
      if(a&&b&&part)this.events.onMove(part,offset(this.sch?part.sch:part.at,b.x-a.x,b.y-a.y))
    }else if(!d.moved){
      if(d.target)this.events.onPick(d.target,this.world(pos))
      else this.events.onPoint(this.world(pos))
    }
  }
  hit(p){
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
    const bounds=boxOf(this.sch&&p.parts.length?p.parts.flatMap(a=>[a.sch,...a.pins.map(b=>endpoint(a,b,true))]):p.outline)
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
    if(three)this.drawSolid()
    else{
      if(s.grid)this.drawGrid()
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
    if(!this.mesh){this.mesh=buildMesh(p,s);this.renderer.set(this.mesh)}
    this.renderer.draw(this.cam,this.w,this.h,this.ox,this.oy,s.clipX)
    if(s.parts!==false)for(const part of p.parts){
      if(part.dnp||part.at.x>s.clipX)continue
      const sign=part.bottom?-1:1,base=part.bottom?zs.at(-1):0
      const center=this.project(part.at,base+sign*({led:5,source:4,capacitor:5,switch:3.4}[part.kind]||2))
      this.targets.push({id:part.id,type:'part',at:center,radius:Math.max(10,scale*4.4)})
      if(part.kind==='led'&&s.solution?.current?.[part.id]>.0003)glow(c,center,Math.min(85,scale*6),'#ff6133')
      if(s.labels&&scale>2){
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
    for(const part of this.p.parts)for(const pin of part.pins){
      const ref=part.id+'.'+pin.num,at=this.project(endpoint(part,pin,sch))
      const d={part,pin,ref,at}
      refs.set(ref,d)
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
    for(const [net,pins] of nets){
      const explicit=(p.wires||[]).filter(w=>refs.get(w.from)?.pin.net===net)
      const sets=new Map(pins.map(a=>[a.ref,a.ref]))
      const connect=(a,b,points=[])=>{
        if(!a||!b)return
        const x=sets.get(a.ref),y=sets.get(b.ref)
        if(x===y)return
        for(const [i,v] of sets)if(v===y)sets.set(i,x)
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
      for(const w of explicit)connect(refs.get(w.from),refs.get(w.to),w.points)
      for(let i=1;i<pins.length;i++)connect(pins[i-1],pins[i])
    }
    for(const part of p.parts){
      const at=this.project(part.sch)
      const active=part.id===s.selected
      c.save();c.translate(at.x,at.y);c.rotate((part.schAngle||0)*Math.PI/180)
      sym(c,part,k,active,s.stimulus?.switches?.[part.id],s.solution?.current?.[part.id]>.0003)
      c.restore()
      if(s.labels){
        const tall=part.schAngle%180!==0
        const dy=part.pins.length>3?Math.max(...part.pins.map(pin=>Math.abs(pin.symbol.y)))+4.6:5.4
        const label=tall?offset(at,4.7*k,0):offset(at,0,-dy*k)
        text(c,label,part.id,active?gold:ink,Math.max(11,Math.min(16,k*2.25)),tall?'left':'center',true)
        if(k>2)text(c,tall?offset(label,0,16):offset(at,0,dy*k),part.label,'#a1bcca',Math.min(13,Math.max(10,k*1.8)),tall?'left':'center')
      }
      this.targets.push({id:part.id,type:'part',at,radius:Math.max(8,Math.min(9*k,k*(part.pins.length>3?8:4.5)))})
    }
    for(const d of refs.values()){
      const color=d.pin.nc?slate:!d.pin.net?'#ed887a':d.pin.net===s.net?gold:mint
      circle(c,d.at,Math.min(5,Math.max(2.1,k*.43)),color,'#102739',1)
      this.targets.push({type:'pin',id:d.part.id,ref:d.ref,net:d.pin.net,at:d.at,radius:8})
    }
    if(s.labels&&k>2.6)for(const [name,pins] of nets){
      const a=pins[0].at
      text(c,offset(a,-6,-10),name,name===s.net?gold:'#7bbcb5',10,'right')
    }
  }
  drawBoard(){
    const {ctx:c,p,state:s,scale:k}=this
    const points=arr=>arr.map(pt=>this.project(pt))
    const outline=points(p.outline)
    polygon(c,outline,'#68b5aa','#123a40c7',1.55)
    for(const cut of p.cutouts||[])polygon(c,points(cut),'#79a4a7','#0c2030',1)
    if(s.grid){
      const box=boxOf(outline),a=offset(box.mid,-box.w/2,box.h/2+16),b=offset(a,box.w,0)
      line(c,[offset(a,0,-4),offset(a,0,4),a,b,offset(b,0,-4),offset(b,0,4)],'#5c8798')
      text(c,offset(a,box.w/2,12),fmt(box.w/k)+' mm',slate,11)
    }
    const order=p.layers.map((_,i)=>i).reverse().filter(i=>i!==s.active)
    order.push(s.active)
    for(const i of order){
      if(s.hidden.has(i))continue
      c.globalAlpha=s.dim&&s.active!==i?.2:1
      const col=p.layers[i].color
      for(const z of p.zones||[])if(z.layer===i)polygon(c,points(z.points),z.keepout?'#ef8171':col,z.keepout?'#ce554339':col+'42',1.4)
      for(const t of p.tracks){
        if(t.layer!==i)continue
        const path=points(t.points),active=t.id===s.selected||t.net===s.net
        const width=Math.max(1.6,k*t.width)
        if(active)line(c,path,'#f8ed9042',width+9)
        line(c,path,'#081d27a8',width+2.4)
        line(c,path,active?'#ffe077':col,width)
        for(let j=1;j<path.length;j++)this.targets.push({type:'track',id:t.id,net:t.net,at:path[j-1],b:path[j],radius:width/2+4})
      }
      c.globalAlpha=1
    }
    const {nets,refs}=this.netPoints(false)
    if(s.air){
      const open=new Set(s.report?.issues?.filter(i=>i.code==='unrouted').map(i=>refs.get(i.object)?.pin.net))
      c.setLineDash([4,6])
      for(const [name,pins] of nets)if(open.has(name)||(!s.report&&!p.tracks.some(t=>t.net===name)))line(c,pins.map(d=>d.at),'#e7e0aec0',1)
      c.setLineDash([])
    }
    for(const v of p.vias){
      if(!p.layers.some((_,i)=>!s.hidden.has(i)&&i>=v.start&&i<=v.end))continue
      const pt=this.project(v.at)
      circle(c,pt,v.width*k/2,v.id===s.selected?mint:gold,'#151f28',1.2)
      circle(c,pt,v.hole*k/2,'#091824')
      this.targets.push({type:'via',id:v.id,net:v.net,at:pt,radius:Math.max(v.width*k/2,6)})
    }
    for(const part of p.parts){
      const center=this.project(part.at),active=part.id===s.selected
      const action=part.kind==='switch'&&s.stimulus?.switches?.[part.id]
      if(s.parts){
        c.save();c.translate(center.x,center.y)
        c.scale(s.flip?-1:1,1);c.rotate((part.angle||0)*Math.PI/180);if(part.bottom)c.scale(-1,1)
        if(part.dnp)c.globalAlpha=.42
        const bounds=package2D(c,part,k,active,action,s.solution?.current?.[part.id]>.0003);c.restore()
        if(active){
          const r=k*Math.hypot(bounds.w,bounds.h)*.55+4
          circle(c,center,r,null,gold,1.15)
        }
        this.targets.push({type:'part',id:part.id,at:center,radius:Math.max(10,k*Math.max(bounds.w,bounds.h)/2)})
        if(s.labels&&k>2.2){
          const r=(part.angle%180?bounds.w:bounds.h)*k/2
          const align=part.angle%180?'left':'center',t=align==='left'?offset(center,Math.min(k*5,44),-7):offset(center,0,-r-12)
          text(c,t,part.id+(part.locked?' · 锁定':''),active?gold:ink,Math.min(15,Math.max(11,k*1.5)),align,true)
          if(k>4)text(c,align==='left'?offset(t,0,16):offset(center,0,r+12),part.label,'#a5c8ca',12,align)
        }
      }
    }
    for(const pin of refs.values()){
      if(!pin.pin.hole&&s.hidden.has(pin.part.bottom?p.layers.length-1:0))continue
      const x=pin.pin,pt=pin.at,accent=x.net===s.net&&s.net
      const fill=accent?'#ffed89':x.net?gold:'#f59980'
      if(accent)circle(c,pt,k*x.width*.73,'#fde98338')
      if(x.shape==='rect'){
        c.save();c.translate(pt.x,pt.y);c.rotate(pin.part.angle*Math.PI/180);rect(c,-k*x.width/2,-k*x.height/2,k*x.width,k*x.height,1,fill,'#473d30');c.restore()
      }else circle(c,pt,Math.max(2,k*x.width/2),fill,'#5b4930',1)
      if(x.hole)circle(c,pt,k*x.hole/2,'#0b1d2a')
      this.targets.push({type:'pin',id:pin.part.id,ref:pin.ref,net:x.net,at:pt,radius:Math.max(5,k*x.width*.5)})
    }
    if(s.report)for(const i of s.report.issues.filter(i=>i.severity==='error'))circle(c,this.project(i.at),Math.max(9,k*1.3),null,'#ff8276',2)
  }
  animate(tape,n,signal){
    const step=tape.steps[n],effects=effectsFor(tape,n,this.sch)
    if(signal?.aborted||!effects.length||matchMedia('(prefers-reduced-motion: reduce)').matches)return Promise.resolve()
    const key=++this.serial
    return new Promise(done=>{
      const finish=()=>{
        this.jobs.delete(key);signal?.removeEventListener('abort',finish);done()
        if(!this.jobs.size)this.paintOverlay()
      }
      this.jobs.set(key,{start:performance.now(),effects,step,finish})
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
    if(this.drag?.preview){
      const {start,last}=this.drag
      line(c,[start,last],mint,1.5);circle(c,last,14,'#4dd9c839',mint,1.5)
    }
    for(const [key,job] of this.jobs){
      const elapsed=performance.now()-job.start
      if(elapsed>860){job.finish();continue}
      const k=1-(1-Math.min(1,elapsed/650))**3
      const col=job.step.status==='ok'?mint:'#ff836e'
      c.globalAlpha=Math.min(1,(860-elapsed)/180)
      for(const e of job.effects.slice(0,150)){
        const pts=e.points.map(q=>this.project(q,this.zs[e.layer]||0))
        if(!pts.length)continue
        if(pts.length===1||dist(pts[0],pts.at(-1))<.1)pts.unshift(offset(pts[0],-42,-30))
        const v=(pts.length-1)*k,a=Math.min(pts.length-2,Math.floor(v))
        const pos=offset(pts[a],(pts[a+1].x-pts[a].x)*(v-a),(pts[a+1].y-pts[a].y)*(v-a))
        line(c,[...pts.slice(0,a+1),pos],col+'aa',3.5);circle(c,pos,7+6*k,col+'28',col,1.5)
        if(key===this.serial&&e===job.effects[0]){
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
