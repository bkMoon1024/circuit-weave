import {endpoint,emission,lampColor} from './playback.mjs'

export const boardStyles=Object.freeze({
  background:'#101113',grid:'#393b40',major:'#53565c',outline:'#d446bc',
  top:'#ff3c36',bottom:'#2676ff',through:'#ba69ff',via:'#b5bdcc',
  silk:'#f4de46',backSilk:'#49cbd9',hole:'#08090b',selected:'#fef8a7',air:'#55c5eb'
})
const classic=['#ed775e','#54a9ed']
export function copperColor(layers,i) {
  const color=layers[i]?.color
  if(i===0&&color===classic[0])return boardStyles.top
  if(i===layers.length-1&&color===classic[1])return boardStyles.bottom
  return color||boardStyles.top
}
export function silk(part){
  const xs=part.pins.map(pin=>pin.offset.x)
  const ys=part.pins.map(pin=>pin.offset.y)
  const rx=Math.max(0,...xs.map(Math.abs)),ry=Math.max(0,...ys.map(Math.abs))
  const lines=[],arcs=[]
  const box=(l,t,r,b)=>lines.push([[l,t],[r,t],[r,b],[l,b],[l,t]])
  const ring=(x,y,r,start=0,end=Math.PI*2)=>arcs.push({x,y,r,start,end})
  const plus=(x,y)=>lines.push([[x-.5,y],[x+.5,y]],[[x,y-.5],[x,y+.5]])
  let w=2*rx+2.55,h=2*ry+2.55
  const pin=part.pins[0]
  const gap=Math.max(.48,rx-(pin?.width||1.6)/2-.3)
  switch(part.kind){
    case 'led':{
      const r=Math.max(2.55,rx+1.1)
      const theta=.58
      ring(0,0,r,theta,Math.PI*2-theta)
      lines.push([[Math.cos(theta)*r,-Math.sin(theta)*r],[Math.cos(theta)*r,Math.sin(theta)*r]])
      plus(-r-.94,0)
      w=r*2+2;h=r*2;break
    }
    case 'capacitor':{
      const r=Math.max(2.1,rx+1.2)
      ring(0,0,r);plus(-r-.95,0)
      const left=r*.68
      lines.push([[left,-r*.73],[left,r*.73]])
      for(let y=-r*.62;y<=r*.62;y+=.42)lines.push([[left,y],[Math.sqrt(r*r-y*y),y]])
      w=r*2+2;h=r*2;break
    }
    case 'resistor':case 'inductor':case 'diode':{
      const a=Math.max(.35,Math.min(gap,3.15)),b=Math.max(1.15,ry+1)
      h=2*b
      if(pin?.hole){
        lines.push([[-a,-b],[a,-b]],[[a,-b],[a,b]],[[a,b],[-a,b]],[[-a,b],[-a,-b]])
        if(gap>a+.2)lines.push([[-gap,0],[-a,0]],[[a,0],[gap,0]])
      }else{
        lines.push([[-rx,-b],[rx,-b]],[[-rx,b],[rx,b]])
      }
      if(part.kind==='diode')lines.push([[a-.38,-b],[a-.38,b]],[[a-.55,-b],[a-.55,b]])
      break
    }
    case 'source':case 'clock':case 'sine':{
      w=Math.max(10.16,w);h=Math.max(7.4,h)
      box(-w/2,-h/2,w/2,h/2)
      lines.push([[-w/2,h/2-1.35],[w/2,h/2-1.35]],[[0,-h/2],[0,h/2-1.35]])
      plus(-rx,-2.2);lines.push([[rx-.5,-2.2],[rx+.5,-2.2]])
      break
    }
    case 'switch':{
      w=Math.max(w,8.7);h=Math.max(h,6.25)
      box(-w/2,-h/2,w/2,h/2)
      lines.push([[-w/2,-h/2+.75],[w/2,-h/2+.75]],[[-w/2,h/2-.75],[w/2,h/2-.75]])
      break
    }
    case 'pin':case 'ground':w=3;h=3;ring(0,0,1.5);break
    default:{
      if(ry>1&&part.pins.length>=4){
        const a=Math.max(1,rx-1.14),b=ry+1.55
        h=2*b
        lines.push([[-.9,-b],[-a,-b],[-a,b],[a,b],[a,-b],[.9,-b]])
        ring(0,-b,.9,0,Math.PI)
        ring(-a+.63,-b+.64,.24)
      }else{
        box(-w/2,-h/2,w/2,h/2)
        if(pin)lines.push([[-w/2-.34,-h/2+.85],[-w/2-.34,-h/2-.34],[-w/2+.85,-h/2-.34]])
      }
    }
  }
  return {bounds:{w,h},lines,arcs}
}
function paintMarks(c,marks,scale,view,offsetPoint,part){
  let outline=false,reference=false
  for(const s of marks||[]){
    const bottom=Boolean(s.bottom)!==Boolean(part?.bottom)
    if(bottom?view.backSilk===false:view.frontSilk===false)continue
    const color=bottom?boardStyles.backSilk:boardStyles.silk
    if(s.text){
      if(!view.labels||s.role==='value'&&!view.values)continue
      const pos=offsetPoint(s.points[0])
      c.save();c.translate(pos.x,pos.y);c.rotate((s.angle||0)*Math.PI/180)
      const rows=(s.role==='reference'?part?.id||s.text:s.role==='value'?part?.label||s.text:s.text).split('\n')
      const size=Math.max(4,s.size*scale*1.24)
      rows.forEach((t,i)=>mark(c,{x:0,y:(i-(rows.length-1)/2)*size*1.3},t,color,size));c.restore()
      if(s.role==='reference')reference=true
    }else{strokePath(c,s.points.map(offsetPoint),Math.max(.65,scale*s.width),color);outline=true}
  }
  return {outline,reference}
}
export function drawFootprint(c,part,scale,active=false,view={}){
  const g=silk(part)
  const {outline,reference}=paintMarks(c,part.silk,scale,view,pt=>({x:pt.x*scale,y:pt.y*scale}),part)
  if(outline)return {...g.bounds,reference}
  c.strokeStyle=active?boardStyles.selected:part.bottom?boardStyles.backSilk:boardStyles.silk
  c.lineWidth=Math.max(1,scale*.15)
  c.lineJoin='round';c.lineCap='round'
  c.beginPath()
  for(const pts of g.lines){
    c.moveTo(pts[0][0]*scale,pts[0][1]*scale)
    for(let i=1;i<pts.length;i++)c.lineTo(pts[i][0]*scale,pts[i][1]*scale)
  }
  for(const a of g.arcs){c.moveTo((a.x+a.r*Math.cos(a.start))*scale,(a.y+a.r*Math.sin(a.start))*scale);c.arc(a.x*scale,a.y*scale,a.r*scale,a.start,a.end)}
  c.stroke()
  return {...g.bounds,reference}
}
function strokePath(c,path,width,color,close=false){
  if(!path.length)return
  c.beginPath();c.moveTo(path[0].x,path[0].y)
  for(let i=1;i<path.length;i++)c.lineTo(path[i].x,path[i].y)
  if(close)c.closePath()
  c.strokeStyle=color;c.lineWidth=width;c.stroke()
}
function disk(c,pt,r,color){
  c.beginPath();c.arc(pt.x,pt.y,Math.max(.25,r),0,Math.PI*2)
  c.fillStyle=color;c.fill()
}
function mark(c,p,value,color,size){
  c.font='500 '+size+'px "Cascadia Mono","Consolas",monospace'
  c.textBaseline='middle';c.textAlign='center'
  c.fillStyle=color;c.fillText(value,p.x,p.y)
}
function cadRulers(v){
  const {ctx:c,scale:k,w,h}=v
  const origin=v.project({x:0,y:0})
  let unit=1
  while(k*unit<9)unit*=2
  while(k*unit>26)unit/=2
  const step=k*unit
  const windowOf=(a,size)=>[Math.floor(-a/step),Math.ceil((size-a)/step)]
  const [x0,x1]=windowOf(origin.x,w),[y0,y1]=windowOf(origin.y,h)
  for(let i=x0;i<=x1;i++)for(let j=y0;j<=y1;j++){
    c.fillStyle=i%5===0&&j%5===0?boardStyles.major:boardStyles.grid
    const r=i%5===0&&j%5===0?1.45:1
    c.fillRect(Math.round(origin.x+step*i),Math.round(origin.y+step*j),r,r)
  }
  if(v.state.rulers===false||w<440||h<260)return
  c.fillStyle='#1a1c20';c.fillRect(0,0,w,19);c.fillRect(0,0,24,h)
  c.fillStyle='#656970'
  for(let i=x0;i<=x1;i++){
    const x=Math.round(origin.x+step*i)
    if(x<28)continue
    c.fillRect(x,19,1,i%5===0?-7:-3)
    if(i%5===0)mark(c,{x,y:7},String(i*unit*(v.state.flip?-1:1)),'#a1a5a9',10)
  }
  for(let i=y0;i<=y1;i++){
    const y=Math.round(origin.y+step*i)
    if(y<24)continue
    c.fillStyle='#656970';c.fillRect(24,y,i%5===0?-6:-3,1)
    if(i%5===0)mark(c,{x:9,y},String(i*unit),'#a1a5a9',10)
  }
  mark(c,{x:12,y:9},'mm','#c9cbd0',10)
}
const sourceContours=new WeakMap()
function pouredPath(values){
 let path=sourceContours.get(values)
 if(path)return path
 if(!Array.isArray(values)||values.length<6||values.length%2||values.length>400000)throw new Error('铺铜轮廓无效')
 path=new Path2D()
 let x=0,y=0
 for(let i=0;i<values.length;i+=2){
   x+=values[i];y+=values[i+1]
   if(!Number.isSafeInteger(x)||!Number.isSafeInteger(y)||Math.abs(x)>1e11||Math.abs(y)>1e11)throw new Error('铺铜坐标超出范围')
   if(i)path.lineTo(x/1e6,y/1e6);else path.moveTo(x/1e6,y/1e6)
 }
 path.closePath()
 sourceContours.set(values,path)
 return path
}
function chamferedPad(c,w,h,pad){
 const radius=Math.min(w,h)*(pad.radiusRatio||0),cut=Math.min(w,h)*pad.chamferRatio
 const x=w/2,y=h/2
 c.moveTo(-x,0)
 for(const [i,[a,b,dx,dy,ex,ey]] of [[-x,-y,0,1,1,0],[x,-y,-1,0,0,1],[x,y,0,-1,-1,0],[-x,y,1,0,0,-1]].entries()){
   if(pad.chamfer&(1<<i)){
    c.lineTo(a+dx*cut,b+dy*cut)
    c.lineTo(a+ex*cut,b+ey*cut)
   }else c.arcTo(a,b,a+ex*x,b+ey*y,radius)
 }
 c.closePath()
}
export function drawPCB(v){
  const {ctx:c,p,state:s,scale:k,targets}=v,colors=boardStyles
  const project=q=>v.project(q),points=arr=>arr.map(project)
  const outline=points(p.outline)
  c.fillStyle=colors.background;c.fillRect(0,0,v.w,v.h)
  if(s.grid)cadRulers(v)
  if(s.edge!==false){
    strokePath(c,outline,Math.max(1.1,k*.125),colors.outline,true)
    for(const cut of p.cutouts||[]){
      strokePath(c,points(cut),Math.max(1.2,k*.125),colors.outline,true)
      c.fillStyle=colors.hole;c.fill()
    }
    if(s.grid){
      const origin=v.project({x:0,y:0})
      strokePath(c,[{x:origin.x-9,y:origin.y},{x:origin.x+9,y:origin.y}],1.15,'#d6d6d6')
      strokePath(c,[{x:origin.x,y:origin.y-9},{x:origin.x,y:origin.y+9}],1.15,'#d6d6d6')
    }
  }
  const isVisible=i=>!s.hidden.has(i)
  const anyCopper=p.layers.some((_,i)=>isVisible(i))
  const order=p.layers.map((_,i)=>i).reverse().filter(i=>i!==s.active);order.push(s.active)
  const {nets,refs}=v.netPoints(false)
  const onLayer=pin=>pin.part.bottom?p.layers.length-1:0
  const routed=new Set()
  for(const i of order){
    if(!isVisible(i)||!p.layers[i])continue
    const col=copperColor(p.layers,i)
    c.globalAlpha=s.dim&&s.active!==i?.19:1
    for(const fill of p.fills||[])if(fill.layer===i){
      c.beginPath();c.lineCap='round'
      for(const span of fill.spans){
        const a=project({x:span.x1,y:span.y}),b=project({x:span.x2,y:span.y})
        c.moveTo(a.x,a.y);c.lineTo(b.x,b.y)
      }
      c.lineWidth=fill.width*k;c.strokeStyle=(fill.net===s.net?colors.selected:col)+'a0';c.stroke()
    }
    for(const z of p.zones||[])if(z.layer===i){
      if(z.poured?.length){
        c.save()
        c.translate(v.ox,v.oy);c.scale(k*(s.flip?-1:1),k);c.translate(-v.mid.x,-v.mid.y)
        c.fillStyle=z.net===s.net?colors.selected+'6e':col+(s.hidden.size===p.layers.length-1?'65':'16')
        for(const ring of z.poured)c.fill(pouredPath(ring),'evenodd')
        c.restore()
      }
      const a=points(z.points)
      c.setLineDash([6,3]);strokePath(c,a,1.3,z.keepout?'#dc6bb9':col,true);c.setLineDash([])
      c.fillStyle=z.keepout?'#cf55982c':col+'18';if(!z.poured?.length&&!p.fills?.some(f=>f.zone===z.id))c.fill()
      targets.push({type:'zone',id:z.id,at:a[0],net:z.net,radius:6})
    }
    for(const t of p.tracks){
      routed.add(t.net)
      if(t.layer!==i)continue
      const path=points(t.points),active=t.id===s.selected||t.net===s.net
      const width=Math.max(.8,k*t.width)
      if(active)strokePath(c,path,width+3,colors.selected)
      strokePath(c,path,width,active?'#ff9843':col)
      for(let j=1;j<path.length;j++){
        const a=path[j-1],b=path[j],dx=b.x-a.x,dy=b.y-a.y
        const len=Math.hypot(dx,dy)
        if(s.netLabels!==false&&width>=6.2&&len>Math.max(45,t.net.length*6+32)){
          c.save();c.translate((a.x+b.x)/2,(a.y+b.y)/2)
          c.rotate(dx<0?Math.atan2(-dy,-dx):Math.atan2(dy,dx))
          mark(c,{x:0,y:0},t.net,'#fff9e9',Math.min(11,Math.max(7,width*.75)));c.restore()
        }
        targets.push({type:'track',id:t.id,net:t.net,at:a,b,radius:width/2+3})
      }
    }
    c.globalAlpha=1
  }
  if(s.air&&anyCopper){
    const open=new Set(s.report?.issues?.filter(i=>i.code==='unrouted').map(i=>refs.get(i.object)?.pin.net))
    for(const [name,pins] of nets)if(open.has(name)||(!s.report&&!routed.has(name)))strokePath(c,pins.map(d=>d.at),.85,colors.air)
  }
  if(s.vias!==false)for(const via of p.vias){
    if(!p.layers.some((_,i)=>isVisible(i)&&i>=via.start&&i<=via.end))continue
    const pt=project(via.at)
    disk(c,pt,k*via.width/2,via.id===s.selected||via.net===s.net?colors.selected:colors.via)
    if(s.holes!==false)disk(c,pt,via.hole*k/2,colors.hole)
    targets.push({type:'via',id:via.id,net:via.net,at:pt,radius:Math.max(via.width*k/2,6)})
  }
  const dense=p.tracks.length>450
  const silkOptions={...s,frontSilk:isVisible(0)&&s.frontSilk!==false,backSilk:isVisible(p.layers.length-1)&&(s.backSilk??(!dense||!isVisible(0)))}
  if(s.parts)paintMarks(c,p.silk,k,silkOptions,project)
  const labels=[],occupied=[],traces=[]
  const pushBox=(pos,hx,hy)=>occupied.push({x:pos.x,y:pos.y,hx,hy})
  const overlaps=(q,hx,hy,o)=>Math.abs(q.x-o.x)<hx+o.hx+2&&Math.abs(q.y-o.y)<hy+o.hy+2
  for(const pin of refs.values())pushBox(pin.at,pin.pin.width*k/2,pin.pin.height*k/2)
  for(const t of p.tracks)if(isVisible(t.layer))for(let i=1;i<t.points.length;i++){
    const a=project(t.points[i-1]),b=project(t.points[i])
    traces.push({x:(a.x+b.x)/2,y:(a.y+b.y)/2,hx:Math.abs(a.x-b.x)/2+t.width*k/2,hy:Math.abs(a.y-b.y)/2+t.width*k/2})
  }
  for(const part of p.parts){
    const center=project(part.at),active=part.id===s.selected
    const facing=part.bottom?silkOptions.backSilk:silkOptions.frontSilk
    if(s.parts&&facing){
      c.save();c.translate(center.x,center.y)
      c.scale(s.flip?-1:1,1);c.rotate((part.angle||0)*Math.PI/180);if(part.bottom)c.scale(-1,1)
      if(part.dnp)c.globalAlpha=.44
      const bounds=drawFootprint(c,part,k,active,silkOptions)
      if(s.solution&&!part.dnp){
        const light=emission(part,s.solution)
        if(light>.009){
          c.save()
          c.fillStyle=lampColor(part,true)
          c.shadowColor=c.fillStyle
          c.shadowBlur=Math.min(18,3*k)*light
          c.globalAlpha=.4+.6*light
          c.beginPath();c.arc(0,0,Math.max(1.6,Math.min(12,k*.92)),0,Math.PI*2);c.fill();c.restore()
        }
        if(part.kind==='switch'&&s.stimulus?.switches?.[part.id]&&k>1){
          c.fillStyle='#70e4bb'
          c.fillRect(-k*1.6,-k*.42,k*3.2,Math.max(1,k*.84))
        }
      }
      if(active){
        const w=bounds.w*k,h=bounds.h*k
        c.setLineDash([4,4]);c.strokeStyle='#f2f2ee';c.lineWidth=1;c.strokeRect(-w/2-4,-h/2-4,w+8,h+8)
      }
      c.restore()
      targets.push({type:'part',id:part.id,at:center,radius:Math.max(8,k*Math.max(bounds.w,bounds.h)/2)})
      const tall=Math.abs(Math.sin((part.angle||0)*Math.PI/180))>.7
      const x=(tall?bounds.h:bounds.w)*k/2,y=(tall?bounds.w:bounds.h)*k/2
      pushBox(center,x,y)
      if(s.labels&&k>1.45){
        const size=dense?Math.max(9,Math.min(13,.64*k)):Math.max(9,Math.min(23,1.34*k))
        if(!bounds.reference)labels.push({center,x,y,tall,txt:part.id,col:active?colors.selected:part.bottom?colors.backSilk:colors.silk,size})
        if(s.values)labels.push({center,x,y,tall,txt:part.label,col:'#b7bdc3',size:Math.min(13,size)})
      }
    }
  }
  if(anyCopper&&s.pads!==false)for(const pin of refs.values()){
    const pad=pin.pin,i=onLayer(pin)
    if(!pad.hole&&!isVisible(i))continue
    const pt=pin.at,accent=pad.net===s.net&&s.net
    const color=accent?colors.selected:pad.hole?colors.through:copperColor(p.layers,i)
    const w=k*pad.width,h=k*pad.height
    if(s.dim&&s.active!==i&&!pad.hole)c.globalAlpha=.19
    c.save();c.translate(pt.x,pt.y);if(s.flip)c.scale(-1,1);c.rotate(((pin.part.angle||0)+(pad.angle||0))*Math.PI/180)
    if(pad.copperOffset)c.translate(k*pad.copperOffset.x,k*pad.copperOffset.y)
    c.fillStyle=color;c.beginPath()
    if(pad.chamfer)chamferedPad(c,w,h,pad)
    else if(pad.shape==='rect')c.rect(-w/2,-h/2,w,h)
    else if(pad.shape==='roundrect')c.roundRect(-w/2,-h/2,w,h,Math.min(w,h)*(pad.radiusRatio||0))
    else if(pad.shape==='oval')c.roundRect(-w/2,-h/2,w,h,Math.min(w,h)/2)
    else c.ellipse(0,0,w/2,h/2,0,0,Math.PI*2)
    c.fill()
    for(const extra of pad.extensions||[]){
      const x=k*extra.center.x,y=k*extra.center.y
      if(extra.radius){c.beginPath();c.arc(x,y,k*extra.radius,0,Math.PI*2);c.fill()}
      else c.fillRect(x-k*extra.width/2,y-k*extra.height/2,k*extra.width,k*extra.height)
    }
    if(accent){c.lineWidth=1.25;c.strokeStyle='#fff';c.stroke()}
    c.restore()
    if(pad.hole&&s.holes!==false){
      c.save();c.translate(pt.x,pt.y);if(s.flip)c.scale(-1,1);c.rotate(((pin.part.angle||0)+(pad.angle||0))*Math.PI/180)
      const x=pad.hole*k,y=(pad.slot||pad.hole)*k
      c.fillStyle=colors.hole;c.beginPath();c.roundRect(-x/2,-y/2,x,y,Math.min(x,y)/2);c.fill();c.restore()
    }
    if(s.padNumbers!==false&&!pad.mechanical&&Math.min(w,h)>(dense?25:12)){
      const font=Math.min(13,Math.max(8,Math.min(w,h)*.49))
      mark(c,pt,pad.num,'#fff',font)
    }
    c.globalAlpha=1
    targets.push({type:'pin',id:pin.part.id,ref:pin.ref,net:pad.net,mechanical:pad.mechanical,side:i,through:!!pad.hole,at:pt,radius:Math.max(5,Math.min(w,h)*.5)})
  }
  for(const {center,x,y,tall,txt,col,size} of labels){
    const hx=.31*size*txt.length,hy=.5*size
    const dx=x+hx+4,dy=y+hy+4
    const list=tall?(txt.startsWith('SW')?[[0,dy],[dx,0],[-dx,0],[0,-dy]]:[[dx,0],[0,dy],[0,-dy],[-dx,0]]):[[0,-dy],[0,dy],[dx,0],[-dx,0]]
    list.push([dx,-y*.6],[-dx,-y*.6],[dx,y*.6],[-dx,y*.6],[0,0])
    let best,score=Infinity
    for(const [a,b] of list){
      const q={x:center.x+a,y:center.y+b}
      let cost=0
      if(p.parts.length<500&&occupied.length+traces.length<6000){
        if(occupied.some(o=>overlaps(q,hx,hy,o)))cost+=50
        if(traces.some(o=>overlaps(q,hx,hy,o)))cost+=3
      }
      if(cost<score){score=cost;best=q}
      if(!cost)break
    }
    if(score>=50&&size<=9&&p.parts.length>20)continue
    pushBox(best,hx,hy);mark(c,best,txt,col,size)
  }
  if(s.report)for(const i of s.report.issues.filter(i=>i.severity==='error')){
    const q=project(i.at),r=Math.max(8,k*1.2)
    c.strokeStyle='#ff973c';c.lineWidth=1.7;c.beginPath();c.arc(q.x,q.y,r,0,Math.PI*2);c.stroke()
    strokePath(c,[{x:q.x-r*.55,y:q.y-r*.55},{x:q.x+r*.55,y:q.y+r*.55}],1.6,'#ff973c')
  }
}
