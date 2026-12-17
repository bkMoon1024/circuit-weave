import {endpoint,rotate,emission,lampColor,landings} from './playback.mjs'

const pi=Math.PI, TAU=pi*2
const brass='#efb95d', solder='#becbd0', plastic='#232c38'
const tone=(hex,scale=1)=>{
  const raw=parseInt(hex.slice(1),16)
  return [raw>>16,raw>>8&255,raw&255].map(x=>Math.min(1,x*scale/255))
}
const mix=(a,b,k)=>a.map((x,i)=>x*(1-k)+b[i]*k)
const mul=(v,k)=>v.map(x=>Math.min(1,x*k))
const at=(pt,z)=>[pt.x,pt.y,z]
const norm=v=>{const s=Math.hypot(...v)||1;return v.map(a=>a/s)}
const diff=(a,b)=>a.map((x,i)=>x-b[i])
const dot=(a,b)=>a.reduce((s,x,i)=>s+x*b[i],0)
const cross=([x,y,z],[a,b,c])=>[y*c-z*b,z*a-x*c,x*b-y*a]

export function camera(yaw,pitch,mid,zoom=1){
  const c=Math.cos(yaw),s=Math.sin(yaw),h=Math.sin(pitch),v=Math.cos(pitch)
  const axis=[[c,-s,0],[s*v,c*v,-h],[s*h,c*h,v]]
  const project=p=>{const q=diff(p,mid);return axis.map(a=>dot(a,q)*zoom)}
  return {axis,mid,zoom,project}
}

export function heights(p,explode=0) {
  let z=0
  return p.layers.map((layer,i)=>{
    const current=z
    if(i<p.layers.length-1)z-=layer.copper+layer.gap+explode
    return current
  })
}
const geometryLimit=Symbol('geometry limit')
function meshBuilder(packed){
  const triangles=[]
  let buffer=packed?new Float32Array(18432):null,offset=0
  function vertex(p,color,k){
    buffer[offset++]=p[0];buffer[offset++]=p[1];buffer[offset++]=p[2]
    for(let i=0;i<3;i++)buffer[offset++]=Math.min(1,color[i]*k)
  }
  const light=norm([-.45,-.6,1])
  function tri(a,b,c,color){
    const n=norm(cross(diff(b,a),diff(c,a)))
    const k=.65+.32*Math.max(0,dot(n,light))+.15*Math.abs(n[2])
    if(!packed){
      if(triangles.length>=140000)throw geometryLimit
      triangles.push([a,b,c,mul(color,k)])
      return
    }
    if(offset+18>buffer.length){
      if(buffer.length>=18*524288)throw geometryLimit
      const larger=new Float32Array(buffer.length*2)
      larger.set(buffer);buffer=larger
    }
    vertex(a,color,k);vertex(b,color,k);vertex(c,color,k)
  }
  function quad(a,b,c,d,color){tri(a,b,c,color);tri(a,c,d,color)}
  function box(center,w,d,h,rot,hex){
    const points=Array.from({length:8},(_,i)=>{
      const x=[-1,1,1,-1][i%4]*w/2,y=[-1,-1,1,1][i%4]*d/2
      const o=rotate({x,y},rot)
      return [center[0]+o.x,center[1]+o.y,center[2]+(i>=4?h/2:-h/2)]
    })
    const color=tone(hex)
    for(const face of [[4,5,6,7],[3,2,1,0],[0,1,5,4],[1,2,6,5],[2,3,7,6],[3,0,4,7]])quad(...face.map(i=>points[i]),color)
  }
  function tube(a,b,r,hex,steps=16,end=r,inner=0){
    const n=norm(diff(b,a)),u=norm(cross(n,Math.abs(n[2])>.95?[1,0,0]:[0,0,1])),v=cross(n,u)
    const pt=(p,i,rad)=>p.map((z,j)=>z+rad*(u[j]*Math.cos(i*TAU/steps)+v[j]*Math.sin(i*TAU/steps)))
    const color=tone(hex)
    for(let i=0;i<steps;i++){
      const a0=pt(a,i,r),a1=pt(a,i+1,r),b0=pt(b,i,end),b1=pt(b,i+1,end)
      quad(a0,a1,b1,b0,color)
      if(inner){
        const i0=pt(a,i,inner),i1=pt(a,i+1,inner),j0=pt(b,i,inner),j1=pt(b,i+1,inner)
        quad(b0,b1,j1,j0,color);quad(a1,a0,i0,i1,color);quad(i1,i0,j0,j1,mul(color,.6))
      }else{tri(b,b0,b1,color);tri(a,a1,a0,color)}
    }
  }
  function line(a,b,w,z,h,hex){
    const dx=b.x-a.x,dy=b.y-a.y
    box([(a.x+b.x)/2,(a.y+b.y)/2,z],Math.hypot(dx,dy)+.02,w,h,Math.atan2(dy,dx)*180/pi,hex)
  }
  return {box,tube,line,tri,quad,output:()=>packed?{vertices:buffer.subarray(0,offset)}:{triangles}}
}

function component(mesh,c,z,side,sw,lit,quality,selected){
  const {box,tube}=mesh
  const place=(x,y,h)=>{
    const q=rotate({x:c.bottom?-x:x,y},c.angle)
    return [c.at.x+q.x,c.at.y+q.y,z+side*h]
  }
  const cube=(x,y,h,w,d,t,color)=>box(place(x,y,h),w,d,t,c.angle,color)
  const disk=(x,y,h,r,len,color,top=r)=>tube(place(x,y,h),place(x,y,h+len),r,color,quality,top)
  const pts=c.pins.map(p=>endpoint(c,p))
  const color=selected?'#00efd3':plastic
  const raise=(q,h)=>at(q,z+h*side)
  const plug=(h,r=.26)=>pts.forEach(q=>tube(raise(q,-.5),raise(q,h),r,solder,8))
  const span=Math.max(...c.pins.map(p=>Math.abs(p.offset.y)))
  const surface=c.pins.filter(p=>!p.mechanical)
  if(surface.length&&surface.every(p=>!p.hole)){
    const rx=Math.max(...surface.map(p=>Math.abs(p.offset.x)+p.width*.5)),ry=Math.max(...surface.map(p=>Math.abs(p.offset.y)+p.height*.5))
    if(surface.length===2&&['resistor','capacitor','diode','inductor','led'].includes(c.kind)){
      const a=surface[0].offset,b=surface[1].offset
      const l=Math.max(.15,Math.hypot(a.x-b.x,a.y-b.y)),w=Math.max(.2,Math.min(l*.75,2*Math.min(rx,ry)*.91))
      const h=Math.max(.2,Math.min(1.45,w*.72))
      const tint={resistor:'#232a32',capacitor:'#ce9f6f',inductor:'#433932',led:'#e2edb4',diode:'#33383e'}[c.kind]
      const rotation=Math.atan2(b.y-a.y,b.x-a.x)*180/pi
      const shell=selected?'#1ae6c5':tint
      box(place((a.x+b.x)/2,(a.y+b.y)/2,h/2+.07),l,w,h,c.angle+rotation,shell)
      for(const pin of surface)box(place(pin.offset.x,pin.offset.y,h/2+.065),l*.19,w*1.03,h*1.01,c.angle+rotation,solder)
      return
    }
    if(c.kind!=='buffer16'){
      const usb=/USB[_-]?C/i.test(c.footprint)
      const ic=/QFN|SON|LGA|BGA|SOT/i.test(c.footprint)
      const w=usb?8.8:Math.min(22,Math.max(.6,rx*(ic?1.8:2)))
      const d=usb?6.4:Math.min(28,Math.max(.6,ry*(ic?1.8:2)))
      const h=usb?3.1:ic?1.16:c.kind==='header'?2.1:surface.length===1?1.05:.82
      cube(0,0,h/2+.06,w,d,h,selected?'#1ae6c5':usb?'#a5bac6':c.kind==='header'?'#d2d5c7':plastic)
      if(usb){cube(0,-d/2-.03,h/2,w-.75,.2,h-.71,'#222a30');cube(0,-d/2-.15,h/2,w-2,.3,.36,'#645442')}
      if(ic){disk(-w*.3,-d*.3,h+.07,Math.min(.25,w/12),.05,'#bec6cd');cube(0,0,h+.08,w*.49,.09,.035,'#6b7480')}
      return
    }
  }
  if((c.kind==='resistor'||c.kind==='inductor'||c.kind==='diode')&&pts.length===2){
    const a=pts[0],b=pts[1],length=Math.hypot(b.x-a.x,b.y-a.y)
    const level=Math.min(1.6,length/3)
    plug(level)
    tube(raise(a,level),raise(b,level),.22,solder,8)
    const t=(k)=>mix(raise(a,level),raise(b,level),k)
    const stripe=(x,w,r,tint)=>tube(t(x),t(x+w),r,tint,quality)
    const body=c.kind==='resistor'?'#68bcda':c.kind==='diode'?'#393c45':'#735247'
    const r=Math.min(1.02,length*.22)
    stripe(.16,.68,r,selected?'#41e5ca':body)
    if(c.kind==='resistor'){
      const colors=['#221f22','#763825','#e83d3a','#ff8428','#ffd744','#218858','#255bbc','#8c4bc0','#8b8b8b','#f9f7f4']
      const [digits,pow]=Math.max(c.value,.001).toExponential(1).split('e')
      const n=Number(pow)-1
      ;[colors[+digits[0]],colors[+digits[2]],colors[n]||'#dfb557','#efc175'].forEach((col,i)=>stripe([.22,.33,.44,.70][i],.055,r+.025,col))
    }else if(c.kind==='diode')stripe(.68,.07,r+.02,'#eee4db')
    else for(let i=0;i<7;i++)stripe(.185+i*.09,.05,r+.12,'#bd6937')
  }else if(c.kind==='buffer16'){
    cube(0,0,1.16,16.5,16.5,1.9,selected?'#218b8e':'#1a2029')
    cube(0,0,2.12,15.9,15.9,.26,selected?'#31b1a7':'#30353d')
    for(const pin of c.pins){
      const {x,y}=pin.offset
      const dx=Math.abs(x)>Math.abs(y)?Math.sign(x):0,dy=dx?0:Math.sign(y)
      cube(x-dx*.98,y-dy*.98,.91,dx?2.18:.51,dx?.51:2.18,.28,solder)
      cube(x,y,.5,.55,.55,.84,'#b6c0c2')
      cube(x,y,.16,dx?1.3:.58,dx?.58:1.3,.16,'#e1e3dd')
    }
    disk(-6.55,6.55,2.26,.62,.05,'#bec6cb')
    for(const y of [-1.7,1.7])cube(0,y,2.28,8.1,.12,.03,'#737b87')
  }else if(c.kind==='led'){
    plug(2.2)
    const lens=lampColor(c,lit>.009)
    disk(0,0,1.2,2.85,.8,selected?'#ffe6a9':lens)
    disk(0,0,2,2.5,3.65,lens)
    for(let j=0;j<5;j++){
      const a=j*pi/10,b=(j+1)*pi/10
      disk(0,0,5.65+2.5*Math.sin(a),2.5*Math.cos(a),2.5*(Math.sin(b)-Math.sin(a)),lens,Math.max(.015,2.5*Math.cos(b)))
    }
  }else if(c.kind==='switch'){
    plug(1.3);cube(0,0,1.4,7.7,5.8,2.5,color);cube(0,0,2.75,7.9,5.9,.35,solder)
    cube(0,0,3.02,5.85,3.4,.27,'#141b25');cube(sw?1.28:-1.28,0,4.27,2.65,3,2.65,sw?'#1bd69c':'#e6ece9')
    for(const i of [-1,1])for(const j of [-1,1])disk(3.2*i,2.23*j,2.91,.29,.2,plastic)
  }else if(c.kind==='capacitor'){
    plug(1.2);disk(0,0,.45,3.2,7.5,selected?'#00bbad':'#175681')
    disk(0,0,7.95,3.04,.15,'#e1ddd1');cube(0,0,8.08,.18,5,.08,'#8b969f');cube(0,0,8.1,5,.18,.08,'#8b969f')
    cube(2.98,0,4,.18,1.6,6,'#a8bcc9')
  }else if(['source','sine','clock'].includes(c.kind)){
    plug(2);cube(0,0,3.25,10.1,7.4,6.35,selected?'#13cfb9':'#157f9d')
    for(const i of [-1,1]){
      cube(2.54*i,3.65,3.14,3.4,.2,3.5,'#192b35')
      disk(2.54*i,0,6.4,1.72,.2,plastic);disk(2.54*i,0,6.6,1.36,.3,solder)
      cube(2.54*i,0,6.91,.37,2.25,.12,'#526170')
    }
  }else if(c.kind==='pin'||c.kind==='ground'){
    plug(4,.66);disk(0,0,.22,1.42,.7,'#edb64b')
  }else if(c.kind==='pot'){
    plug(2);cube(0,0,2.45,8.6,7,4.5,'#216ca4');disk(0,0,4.7,2.35,1.6,'#f5c354');cube(0,0,6.35,3.6,.45,.12,plastic)
  }else{
    for(const q of pts){tube(raise(q,-.4),raise(q,1.7),.27,solder,6);tube(raise(q,1.7),mix(raise(q,1.7),place(0,0,2),.5),.3,solder,6)}
    const w=Math.max(4,Math.max(...c.pins.map(p=>Math.abs(p.offset.x)))*1.72)
    cube(0,0,2.25,w,span*2+3.5,2.85,color)
    disk(-w/2+.8,-span-.65,3.68,.4,.05,'#bdb59b')
    for(const y of [-.6,.6])cube(0,y,3.69,w*.54,.19,.04,'#9ba2aa')
  }
}

function generateMesh(p,opt,dense){
  const mesh=meshBuilder(opt.packed)
  const {box,line,tube,quad}=mesh
  const zs=heights(p,opt.explode||0),n=p.layers.length
  const visible=i=>!opt.hidden?.has(i)
  const count=p.tracks.length+p.parts.length+p.vias.length
  const pads=p.parts.map(landings)
  const workload=pads.reduce((total,arr)=>total+arr.reduce((m,pin)=>m+(pin.hole?n:1),0),count)
  const simplified=dense||workload>(opt.packed?2800:850)||p.parts.length>120
  const quality=dense?5:simplified?8:workload>800?12:24
  const selected=opt.selected
  const body=!opt.transparent&&opt.body!==false&&(opt.explode>0||p.layers.every((_,i)=>visible(i)))
  const drills=[]
  const bore=(pt,r)=>{
    const poly=[]
    const steps=count>60?8:16
    for(let j=0;j<steps;j++)poly.push({x:pt.x+Math.cos(TAU*j/steps)*r,y:pt.y+Math.sin(TAU*j/steps)*r})
    drills.push(poly)
  }
  if(!dense&&body&&count<420&&(workload<900||opt.packed&&workload<1800&&!opt.explode)){
    for(const [index,c] of p.parts.entries())for(const pin of pads[index])if(pin.hole>0)bore(endpoint(c,pin),pin.hole/2)
    for(const v of p.vias)if(v.start===0&&v.end===n-1)bore(v.at,v.hole/2)
  }
  const plane=(poly,z,thick,tint)=>{
    const rgb=tone(tint),segments=[],levels=new Set()
    for(const ring of [poly,...p.cutouts||[],...drills]){
      for(let i=0;i<ring.length;i++){
        let a=ring[i],b=ring[(i+1)%ring.length]
        quad(at(a,z-thick),at(b,z-thick),at(b,z),at(a,z),mul(rgb,.82))
        if(a.y===b.y)continue
        if(a.y>b.y)[a,b]=[b,a]
        levels.add(a.y);levels.add(b.y)
        const slope=(b.x-a.x)/(b.y-a.y)
        segments.push({start:a.y,end:b.y,x:y=>a.x+(y-a.y)*slope})
      }
    }
    const rows=[...levels].sort((a,b)=>a-b)
    segments.sort((a,b)=>a.start-b.start)
    let next=0,edges=[]
    for(let i=1;i<rows.length;i++){
      const low=rows[i-1],high=rows[i],mid=(low+high)/2
      edges=edges.filter(e=>e.end>low)
      while(next<segments.length&&segments[next].start<=low)edges.push(segments[next++])
      edges.sort((a,b)=>a.x(mid)-b.x(mid))
      for(let k=1;k<edges.length;k+=2){
        const a=edges[k-1],b=edges[k]
        const x0=a.x(low),x1=b.x(low),x2=b.x(high),x3=a.x(high)
        quad([x0,low,z],[x1,low,z],[x2,high,z],[x3,high,z],rgb)
        const z0=z-thick
        quad([x0,low,z0],[x3,high,z0],[x2,high,z0],[x1,low,z0],rgb)
      }
    }
  }
  for(let i=0;i<n;i++){
    if(!visible(i))continue
    const z=zs[i],outer=i===0||i===n-1
    if(body){
      if(opt.explode>0)plane(p.outline,z-.06,.28,outer?'#09634f':i%2?'#2c5263':'#244653')
      else if(i===0)plane(p.outline,-.08,-zs.at(-1)-.16,'#09634f')
    }
    if(opt.explode>0||!body||i===0)for(const ring of [p.outline,...p.cutouts||[]])for(let k=0;k<ring.length;k++)line(ring[k],ring[(k+1)%ring.length],.12,z,.07,outer?'#6bc1a6':'#7191a8')
    for(const f of p.fills||[])if(f.layer===i){
      for(const span of f.spans)line({x:span.x1,y:span.y},{x:span.x2,y:span.y},f.width,z,.04,f.net===opt.net?'#f8c45e':outer?'#227e6a':p.layers[i].color)
    }
    for(const zone of p.zones||[])if(zone.layer===i){
      for(let k=0;k<zone.points.length;k++)line(zone.points[k],zone.points[(k+1)%zone.points.length],.2,z+.04,.06,zone.keepout?'#ff876b':p.layers[i].color)
    }
    for(const t of p.tracks){
      if(t.layer!==i)continue
      const col=t.net===opt.net||t.id===selected?'#ffdf76':opt.explode||!body?p.layers[i].color:'#37a382'
      for(let j=1;j<t.points.length;j++)line(t.points[j-1],t.points[j],t.width,z,.07,col)
    }
    if(opt.pads!==false)for(const [index,part] of p.parts.entries())for(const pin of pads[index]){
      if(pin.mechanical)continue
      if(!pin.hole&&(part.bottom?n-1:0)!==i)continue
      const q=endpoint(part,pin)
      const color=pin.net===opt.net?'#ffdf65':brass
      if(pin.shape==='rect'||pin.shape==='roundrect')box(at(q,z),pin.width,pin.height,.14,part.angle+(pin.angle||0),color)
      else tube(at(q,z-.06),at(q,z+.06),pin.width/2,color,quality,pin.width/2,pin.hole/2)
    }
  }
  if(opt.vias!==false)for(const v of p.vias){
    let first=v.start,last=v.end
    while(first<=last&&!visible(first))first++
    if(first>last)continue
    while(last>first&&!visible(last))last--
    tube(at(v.at,zs[last]-.12),at(v.at,zs[first]+.12),v.width/2,brass,quality,v.width/2,v.hole/2)
  }
  if(opt.parts!==false)for(const c of p.parts){
    if(c.dnp||!visible(c.bottom?n-1:0))continue
    const side=c.bottom?-1:1
    const z=c.bottom?zs.at(-1):0
    if(!simplified&&c.pins.length&&c.pins.length<180)component(mesh,c,z,side,opt.stimulus?.switches?.[c.id],emission(c,opt.solution),quality,c.id===selected)
    else {
      let x=.4,y=.5
      for(const pin of c.pins){x=Math.max(x,Math.abs(pin.offset.x));y=Math.max(y,Math.abs(pin.offset.y))}
      box(at(c.at,z+side*1.2),x*1.7,y*1.7+1,2.3,c.angle,c.id===selected?'#18bca3':plastic)
    }
  }
  return {...mesh.output(),zs,simplified}
}

export function buildMesh(p,opt={}){
  const weight=p.tracks.length+p.vias.length*4+p.parts.reduce((n,c)=>n+(c.pins.length+(c.lands?.length||0))*p.layers.length,0)
  const dense=weight>(opt.packed?6000:1800)
  try{return generateMesh(p,opt,dense)}
  catch(err){
    if(err!==geometryLimit)throw err
    return {limited:true,zs:heights(p,opt.explode||0),...(opt.packed?{vertices:new Float32Array(0)}:{triangles:[]})}
  }
}

export class SolidRenderer {
  constructor(canvas){
    this.canvas=canvas
    this.gl=canvas.getContext('webgl2',{alpha:true,antialias:true,preserveDrawingBuffer:true})
    const g=this.gl
    if(!g)return
    const shader=(kind,source)=>{
      const s=g.createShader(kind);g.shaderSource(s,source);g.compileShader(s)
      if(!g.getShaderParameter(s,g.COMPILE_STATUS))throw new Error(g.getShaderInfoLog(s))
      return s
    }
    const program=g.createProgram()
    const vs=shader(g.VERTEX_SHADER,`#version 300 es
    layout(location=0) in vec3 point;
    layout(location=1) in vec3 color;
    uniform mat3 axes;
    uniform vec3 center;
    uniform vec3 scaling;
    uniform vec2 shift;
    out vec3 tint;
    out float sectionX;
    void main(){vec3 v=axes*(point-center);gl_Position=vec4(v*scaling+vec3(shift,0),1.0);tint=color;sectionX=point.x;}`)
    const fs=shader(g.FRAGMENT_SHADER,`#version 300 es
    precision highp float;
    in vec3 tint;
    in float sectionX;
    uniform float clipX;
    out vec4 result;
    void main(){if(sectionX>clipX)discard;result=vec4(tint,1.0);}`)
    g.attachShader(program,vs);g.attachShader(program,fs);g.linkProgram(program)
    if(!g.getProgramParameter(program,g.LINK_STATUS))throw new Error(g.getProgramInfoLog(program))
    g.deleteShader(vs);g.deleteShader(fs)
    this.program=program;this.buffer=g.createBuffer()
    g.useProgram(program);g.enable(g.DEPTH_TEST);g.depthFunc(g.LEQUAL)
  }
  set(mesh){
    this.mesh=mesh
    const g=this.gl
    if(!g)return
    const data=mesh.vertices||new Float32Array(mesh.triangles.length*18)
    if(!mesh.vertices){
      let i=0
      for(const tri of mesh.triangles)for(let j=0;j<3;j++){data.set(tri[j],i);data.set(tri[3],i+3);i+=6}
    }
    this.count=data.length/6
    g.bindBuffer(g.ARRAY_BUFFER,this.buffer);g.bufferData(g.ARRAY_BUFFER,data,g.STATIC_DRAW)
    for(let k=0;k<2;k++){g.enableVertexAttribArray(k);g.vertexAttribPointer(k,3,g.FLOAT,false,24,12*k)}
  }
  draw(cam,width,height,dx,dy,clip=1e6){
    const g=this.gl
    if(!g){
      const ctx=this.canvas.getContext('2d')
      ctx.setTransform(this.canvas.width/width,0,0,this.canvas.height/height,0,0)
      ctx.clearRect(0,0,width,height)
      const tr=this.mesh.triangles.filter(t=>t[0][0]<=clip).map(t=>{
        const a=t.slice(0,3).map(cam.project);return {a,c:t[3],d:a.reduce((s,v)=>s+v[2],0)}
      }).sort((a,b)=>a.d-b.d)
      for(const {a,c} of tr){
        ctx.beginPath();for(const v of a)ctx.lineTo(v[0]+dx,v[1]+dy);ctx.closePath()
        ctx.fillStyle=ctx.strokeStyle='rgb('+c.map(v=>Math.floor(v*255)).join(',')+')'
        ctx.lineWidth=.5;ctx.fill();ctx.stroke()
      }
      return
    }
    const u=name=>g.getUniformLocation(this.program,name)
    g.viewport(0,0,this.canvas.width,this.canvas.height);g.clear(g.COLOR_BUFFER_BIT|g.DEPTH_BUFFER_BIT)
    g.uniformMatrix3fv(u('axes'),false,[0,1,2].flatMap(i=>cam.axis.map(a=>a[i])))
    g.uniform3fv(u('center'),cam.mid)
    g.uniform3f(u('scaling'),cam.zoom*2/width,-cam.zoom*2/height,-1/(Math.max(width,height)*4/cam.zoom))
    g.uniform2f(u('shift'),dx*2/width-1,1-dy*2/height);g.uniform1f(u('clipX'),clip)
    g.drawArrays(g.TRIANGLES,0,this.count)
  }
  destroy(){if(this.gl){this.gl.deleteBuffer(this.buffer);this.gl.deleteProgram(this.program)}}
}
