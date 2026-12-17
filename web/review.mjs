import {Playback,frame,IndexedFrames,taskProgress,checkConstruction} from './playback.mjs'
import {CircuitView} from './view.mjs'
import {copperColor,boardStyles} from './pcb.mjs'

export function escapeHTML(s){return String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}
const esc=escapeHTML
export function validReport(a){
 const strings=v=>Array.isArray(v)&&v.every(s=>typeof s==='string')
 return !!a&&typeof a.kind==='string'&&!!a.kind.trim()&&typeof a.title==='string'&&!!a.title.trim()&&
  strings(a.columns)&&a.columns.length>=2&&a.columns.length<=128&&Array.isArray(a.rows)&&
  a.rows.every(r=>r&&typeof r.ref==='string'&&strings(r.cells)&&r.cells.length===a.columns.length-1)&&
  (a.notes==null||strings(a.notes))
}
export function reportTable(report,interactive=false){
 if(!validReport(report))throw new Error('步骤报告的表格数据不完整')
 const heading=report.columns.map(label=>`<th scope="col">${esc(label)}</th>`).join('')
 const rows=report.rows.map(r=>{
  let ref=esc(r.ref)
  if(r.url&&/^https:\/\//i.test(r.url))ref=`<a href="${esc(r.url)}" target="_blank" rel="noreferrer noopener">${ref}</a>`
  else if(interactive)ref=`<button data-locate="${ref}">${ref}</button>`
  return `<tr data-level="${esc(r.status)}"><th scope="row">${ref}</th>${r.cells.map(cell=>`<td>${esc(cell)}</td>`).join('')}</tr>`
 }).join('')
 return `<div class="analysis-sheet"><p>${esc(report.summary)}</p>
 ${rows?`<div class="analysis-scroll"><table class="analysis-table"><thead><tr>${heading}</tr></thead><tbody>${rows}</tbody></table></div>`:''}
 ${(report.notes||[]).map(s=>`<p>${esc(s)}</p>`).join('')}</div>`
}
export function layerPicker(layers,hidden){
 const visible=layers.map((_,i)=>i).filter(i=>!hidden.has(i))
 const mixed=visible.length!==1&&visible.length!==layers.length
 const choice=mixed?'<option value="mixed" disabled selected>'+(visible.length?'已选 '+visible.length+' 层':'已隐藏全部')+'</option>':''
 return '<select data-isolate aria-label="单层或全部铜层" title="单独查看一层，或恢复全部铜层">'+choice+'<option value="">全部铜层</option>'+
  layers.map((layer,i)=>'<option value="'+i+'"'+(visible.length===1&&visible[0]===i?' selected':'')+'>仅 '+esc(layer.name)+'</option>').join('')+'</select>'
}
export function isolatedLayers(layers,value){
 if(value==='')return new Set()
 const n=Number(value)
 if(!Number.isInteger(n)||n<0||n>=layers.length)throw new RangeError('铜层不存在')
 return new Set(layers.map((_,i)=>i).filter(i=>i!==n))
}
export function sheetPicker(project,sheet){
 const names=[...new Set(project.parts.map(c=>c.sheet||'/'))]
 if(names.length<2)return ''
 return '<select data-sheet aria-label="原理图图页"><option value="">全部图页</option>'+names.map(n=>'<option value="'+esc(n)+'" '+(n===sheet?'selected':'')+'>'+esc(n==='/'?'根图页':n)+'</option>').join('')+'</select>'
}
const vectors={
 next:'M4 12h16m-7-7 7 7-7 7',prev:'M20 12H4m7-7-7 7 7 7',
 repeat:'M3 12a9 9 0 1 1 3 6.7M3 5v7h7',
 fit:'M8 4H4v4m12-4h4v4M4 16v4h4m8 0h4v-4',
 plus:'M4 12h16M12 4v16',minus:'M4 12h16',
 save:'M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4',
 stack:'m12 3 10 5-10 5L2 8l10-5ZM2 12l10 5 10-5M2 16l10 5 10-5',
 box:'m12 2 9 5v10l-9 5-9-5V7l9-5Zm0 20V12m9-5-9 5-9-5',
 board:'M4 4h16v16H4zM7 9h5v6h5M9 15H7m10-6h-2',
 sch:'M2 12h4l2-5 4 10 4-10 2 5h4',
 check:'M4 12l5 5L20 6',warn:'M12 3 2 21h20L12 3Zm0 6v5m0 3v.1',
 history:'M3 12a9 9 0 1 0 3-6.7M3 4v6h6m3-3v5l4 2',
 signature:'M2 12h4V6h5v12h5v-6h6'
}
function glyph(id){return '<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="'+vectors[id]+'"/></svg>'}
const actorName={system:'系统',example:'案例演示',agent:'Agent',student:'学生',engine:'检查器',teacher:'教师'}
const short=n=>String(n).padStart(2,'0')
const display=v=>Number.isFinite(v)?Number(v.toPrecision(4)).toString():'—'
export function download(name,data,type='application/json'){
 const a=document.createElement('a')
 a.href=URL.createObjectURL(new Blob([data],{type}));a.download=name;a.click()
 setTimeout(()=>URL.revokeObjectURL(a.href),1500)
}
export function readSample(solution,index) {
 const sample=solution.wave?.[index]
 if(!sample||!Number.isInteger(index))throw new RangeError('测量点不存在')
 const end=index===solution.wave.length-1
 const current=end?{...solution.current}:{},power=end?{...solution.power}:{}
 for(const [key,v] of Object.entries(solution.traces||{})){
   if(v[index]){current[key]=v[index].i;power[key]=v[index].p}
 }
 const volts=Object.fromEntries(Object.entries(solution.channels||{}).filter(([,v])=>Number.isFinite(v?.[index])).map(([k,v])=>[k,v[index]]))
 return {...solution,volts:{...volts,[solution.probe]:sample.v},current,power,wave:[],time:sample.t}
}
function waveSeries(sol){
 return [[sol.probe,sol.wave.map(s=>s.v)],...Object.entries(sol.channels||{}).filter(([name,values])=>name!==sol.probe&&values?.length===sol.wave.length).slice(0,3)]
}
export function waveCSV(sol){
 const series=waveSeries(sol)
 const currents=Object.entries(sol.traces||{}).filter(([,samples])=>samples?.length===sol.wave.length)
 const quote=s=>'"'+String(s).replaceAll('"','""')+'"'
 const header=['t (s)',...series.map(([n])=>quote('V('+n+')')), ...currents.map(([n])=>quote('I('+n+') (A)'))]
 const rows=sol.wave.map((v,i)=>[v.t,...series.map(([,values])=>values[i]),...currents.map(([,samples])=>samples[i].i)])
 return '\uFEFF'+[header,...rows].map(row=>row.join(',')).join('\r\n')
}
export function waveChart(solution){
 const wave=solution?.wave
 if(!wave?.length)return ''
 const series=waveSeries(solution)
 const volt=series.flatMap(([,v])=>v),lo=Math.min(0,...volt),hi=Math.max(.1,...volt),end=wave.at(-1).t
 const points=values=>wave.map((v,i)=>(8+v.t/(end||1)*264).toFixed(2)+','+(83-(values[i]-lo)/(hi-lo)*68).toFixed(2)).join(' ')
 const colors=['#00857e','#5764ca','#b35518','#803794']
 const label=series.map(([name],i)=>`<span style="color:${colors[i]}">${esc(name)}</span>`).join(' · ')
 const scale=display(lo)+' … '+display(hi)+' V'
 const stop=solution.stop?' · '+(solution.stop.edge==='rising'?'上升沿':'下降沿')+'已触发':''
 return `<div class="cw-chart"><div><strong>${label}</strong><span data-instant>${display(end*1000)} ms</span></div>
 <svg viewBox="0 0 280 96" role="img" aria-label="${esc(solution.probe)} 电压波形 · ${scale}"><path d="M8 15h264M8 49h264M8 83h264M74 9v80m66-80v80m66-80v80" fill="none" stroke="#c8dede" stroke-dasharray="3 4"/>
 ${series.map(([,values],i)=>`<polyline fill="none" stroke="${colors[i]}" stroke-width="2.25" stroke-linejoin="round" points="${points(values)}"/>`).reverse().join('')}
 <path data-marker d="M272 7v84" stroke="#c96c12" stroke-width="1.5"/></svg>
 <label>采样点 <input data-sample type="range" min="0" max="${wave.length-1}" value="${wave.length-1}" aria-label="仿真采样点"></label>
 <small>${scale}${esc(stop)}</small></div>`
}
export function selectSample(root,slider,solution,view) {
 const i=slider.valueAsNumber,v=readSample(solution,i)
 const chart=slider.closest('.cw-chart')
 const marker=chart.querySelector('[data-marker]')
 marker.setAttribute('d','M'+(8+264*i/Math.max(1,solution.wave.length-1))+' 7v84')
 chart.querySelector('[data-instant]').textContent=display(v.time*1000)+' ms'
 const meter=root.querySelector('.cw-meter')
 if(meter)meter.outerHTML=readout(v)
 if(view)view.update(view.p,{solution:v})
 return v
}
function readingLabel(solution){
 const amp=meterBranch(solution)
 const t=solution.time!=null?display(solution.time*1000)+' ms · ':''
 return t+solution.probe+'  '+display(solution.volts[solution.probe])+' V'+(amp?'   '+amp[0]+'  '+display(amp[1]*1000)+' mA':'')
}
function meterBranch(solution){
 const currents=Object.entries(solution.current)
 if(solution.focusCurrent&&Number.isFinite(solution.current[solution.focusCurrent]))return [solution.focusCurrent,solution.current[solution.focusCurrent]]
 return currents.find(([k])=>solution.probe==='LED'+k.slice(1)&&k.startsWith('D'))||currents.find(([k])=>k.startsWith('D'))||currents.find(([k])=>k.startsWith('R'))||currents[0]
}
export function readout(solution) {
 if(!solution)return ''
 const amp=meterBranch(solution)
 return `<div class="cw-meter">
 <div><span>${esc(solution.probe)} 电压</span><strong>${display(solution.volts[solution.probe])} <small>V</small></strong></div>
 ${Object.keys(solution.channels||{}).filter(name=>name!==solution.probe).slice(0,3).map(name=>`<div><span>${esc(name)} 电压</span><strong>${display(solution.volts[name])} <small>V</small></strong></div>`).join('')}
 ${amp?' <div><span>'+esc(amp[0])+' 电流</span><strong>'+display(amp[1]*1000)+' <small>mA</small></strong></div>':''}</div>${waveChart(solution)}`
}
export function review(host,cases,options={}){
 if(!cases?.length)throw new Error('没有可用的案例')
 for(const c of cases)checkConstruction(c.tape)
 const doc=new AbortController(),$=s=>host.querySelector(s),all=s=>host.querySelectorAll(s)
 host.classList.add('cw-review')
 host.innerHTML=`<div class="cw-top">
 <div class="cw-name"><span class="cw-logo">${glyph('signature')}</span><span><strong>${esc(options.brand||'Circuit Weave')}</strong><small>${esc(options.subtitle||'电路设计实验室')}</small></span></div>
 <nav class="cw-tabs" aria-label="实训案例">${cases.map(({lesson:l},i)=>`<button data-case="${i}">${esc(l.topic)}</button>`).join('')}</nav>
 <button class="cw-save" data-action="save">${glyph('save')}保存步骤</button></div>
 <div class="cw-head"><button data-panel="index" aria-pressed="true">${glyph('history')}步骤</button><h1></h1><span class="cw-eyebrow"></span><span class="cw-readings"></span><button data-panel="right" aria-pressed="true">${glyph('stack')}详情</button><button data-action="focus">${glyph('fit')}仅画布</button></div>
 <div class="cw-work">
 <aside class="cw-index"><div class="cw-bar"><b>${glyph('history')}操作步骤</b><span class="cw-counter"></span></div>
 <div class="cw-index-tools"><select aria-label="筛选步骤"><option value="">全部步骤</option><option value="errors">错误与回退</option><option value="simulate">仿真测量</option><option value="student">学生操作</option><option value="agent">Agent 操作</option></select></div>
 <div class="cw-chapters" hidden><select data-chapter aria-label="跳转章节"></select><div><button data-action="first">从头查看</button><button data-action="last">查看成品</button></div></div>
 <div class="cw-steps"></div></aside>
 <main class="cw-main">
 <div class="cw-bar"><div class="cw-modes">${[['sch','原理图'],['pcb','PCB 2D'],['3d','3D']].map(([k,label])=>`<button data-mode="${k}">${glyph(k==='3d'?'box':k==='sch'?'sch':'board')}${label}</button>`).join('')}</div>
 <div class="cw-zoom"><button data-action="out" aria-label="缩小">${glyph('minus')}</button><span>100%</span><button data-action="in" aria-label="放大">${glyph('plus')}</button><button data-action="fit" aria-label="适应画布">${glyph('fit')}</button></div></div>
 <div class="cw-space"><div class="cw-screen" tabindex="0" role="img" aria-label="电路设计画布"></div>
 <button class="cw-exit" data-action="exit">退出仅画布 · Esc</button></div>
 <div class="cw-layers"></div>
 <div class="cw-footer"><div class="cw-transport"><button data-action="back">${glyph('prev')}上一步</button><button data-action="next" class="cw-primary">下一步${glyph('next')}</button><button data-action="replay">${glyph('repeat')}重播本步</button></div>
 <form class="cw-jump"><label>第 <input type="number" min="0" step="1" required aria-label="指定步骤"> 步</label><button>跳转</button></form></div>
 </main>
 <aside class="cw-right"><div class="cw-bar"><b>本步记录</b><span class="cw-state"></span></div><div class="cw-body"></div></aside>
 </div>
 <div class="cw-footnote"><div class="cw-flag"></div><div class="cw-caption"></div><div class="cw-scale"></div><span>${esc(options.footnote||'教学模型 · 结果来自已保存的设计步骤，不能作为生产验证。')}</span><span>方向键逐步查看 · 点击目录直接跳转</span></div>`
 let current=0,tape,lesson,player,state,mode=options.mode||'pcb',hidden=new Set(),picked=null,spread=0,showSilk=true,grid=true,sheet='',sample=null
 let stages=[],manualMode=!!options.lockMode
 const view=new CircuitView($('.cw-screen'),{
   onPick:item=>{picked=item;paint()},
   onPoint:()=>{picked=null;paint()},
   onZoom:z=>$('.cw-zoom span').textContent=Math.round(z*100)+'%'
 })
 function list(){
  const filter=$('.cw-index-tools select').value
  $('.cw-steps').innerHTML=tape.steps.filter(s=>!filter||(filter==='errors'?(s.status!=='ok'||s.command.op==='undo'):s.command.op===filter||s.actor===filter)).map(s=>
    (s.stage&&s.stage!==tape.steps[s.number-1]?.stage?' <h3 class="cw-stage">'+esc(s.stage)+'</h3>':'')+
    `<button data-step="${s.number}" class="cw-item${s.status!=='ok'?' is-error':''}" aria-current="${s.number===player?.target?'step':'false'}"><span>${short(s.number)}</span><span>${esc(s.text)}${tape.build?'':'<small>'+esc(actorName[s.actor]||s.actor)+' · v'+s.revision+'</small>'}</span></button>`).join('')||'<p class="cw-muted">没有符合条件的步骤</p>'
 }
 function showSelection(n){
  if(stages.length)$('[data-chapter]').value=String(stages.findLast(s=>s.number<=n)?.number??0)
  $('.cw-counter').textContent=n+' / '+(tape.steps.length-1)
  $('.cw-jump input').value=n
  $('[data-action="back"]').disabled=n===0
  $('[data-action="next"]').disabled=n===tape.steps.length-1
  $('[data-action="replay"]').disabled=n===0
  $('.cw-steps [aria-current="step"]')?.setAttribute('aria-current','false')
  $('.cw-steps [data-step="'+n+'"]')?.setAttribute('aria-current','step')
  const item=$('[aria-current="step"]'),box=$('.cw-steps')
  if(item){
    if(item.offsetTop<box.scrollTop||item.offsetTop+item.offsetHeight>box.scrollTop+box.clientHeight)box.scrollTop=item.offsetTop-box.clientHeight*.4
  }
  options.onStep?.(n,current)
 }
 function paint(){
  if(!state)return
  const {project:p,step,report,measurement}=state
  const pure=host.classList.contains('is-focus')
  const cmd=step.command
  const solution=measurement?.solution
  const reading=sample!=null&&solution?.wave?.[sample]?readSample(solution,sample):solution
  const selected=picked?.id||cmd.id||cmd.part?.id
  const net=picked?.net||(!picked&&cmd.net)||''
  const blank=!!tape.build&&step.number===0
  const drawingWires=!!tape.build&&step.number<Math.max(0,...tape.build.wires)
  view.update(p,{mode,sheet,empty:blank,drawingWires,selected:pure&&!picked?null:selected,net,hidden,explode:spread,solution:reading,stimulus:measurement?.stimulus,report,labels:!(pure&&mode==='3d'),parts:showSilk,grid:!pure&&grid,air:!pure&&!tape.build})
  $('.cw-space').classList.toggle('cw-blank',blank)
  for(const b of all('[data-mode]'))b.setAttribute('aria-pressed',String(b.dataset.mode===mode))
  $('.cw-flag').innerHTML='<i></i>'+({sch:'原理图',pcb:'PCB', '3d':'3D 模型'})[mode]+'  /  '+p.parts.length+' 个器件'
  $('.cw-caption').textContent=mode==='3d'?'拖动旋转 · 滚轮缩放':'拖动画布 · 选择器件或网络'
  $('.cw-scale').textContent=net||'v'+step.revision
  $('.cw-readings').textContent=reading?readingLabel(reading):step.text
  $('.cw-layers').innerHTML=mode==='sch'?sheetPicker(p,sheet)+'<span>网络连接</span><span>点击端点追踪网络</span>':
   layerPicker(p.layers,hidden)+p.layers.map((l,i)=>`<button data-layer="${i}" aria-pressed="${!hidden.has(i)}"><i style="background:${/^#[\da-f]{6}$/i.test(l.color)?copperColor(p.layers,i):'#668899'}"></i>${esc(l.name)}</button>`).join('')+
   (mode==='pcb'?`<button data-option="silk" aria-pressed="${showSilk}"><i style="background:${boardStyles.silk}"></i>丝印</button><button data-option="grid" aria-pressed="${grid}">网格</button>`:'')+
   (mode==='3d'?`<label>分层 <input aria-label="层间距" type="range" min="0" max="10" step=".5" value="${spread}"></label>`:'')
  const status=step.status==='ok'
  $('.cw-state').textContent=status?step.number?'已记录':'起点':step.status==='rejected'?'未执行':'需修正'
  $('.cw-state').classList.toggle('is-error',!status)
  host.dataset.view=mode
  const part=p.parts.find(a=>a.id===selected)
  let panel=`<div class="cw-detail"><small>步骤 ${short(step.number)} · ${esc(actorName[step.actor]||step.actor)}</small><h2>${esc(step.text)}</h2>
    ${step.detail?'<p>'+(step.solution?.wave?.length?'末次采样 · ':'')+esc(step.detail)+'</p>':''}${step.related?'<button class="cw-link" data-go="'+step.related+'">回看第 '+step.related+' 步</button>':''}</div>`
  if((picked||tape.build)&&part)panel+=`<section><h3>${esc(part.id)} · ${esc(part.name||part.label)}</h3><p>${part.name?esc(part.label)+' · ':''}${esc(part.footprint)}</p><div class="cw-pinlist">${part.pins.map(q=>`<button data-net="${esc(q.net)}"><span>${esc(q.num)} · ${esc(q.name||'引脚')}</span><b>${esc(q.net||(q.nc?'不连接':'未连接'))}</b></button>`).join('')}</div></section>`
  if(tape.build&&net&&!part){
    const refs=p.parts.flatMap(c=>c.pins.filter(pin=>pin.net===net).map(pin=>[c,pin]))
    panel+=`<section><h3>${esc(net)}</h3><div class="cw-pinlist">${refs.map(([c,pin])=>`<button data-part-ref="${esc(c.id)}"><span>${esc(c.id)}.${esc(pin.num)}</span><b>${esc(c.name||c.label)}</b></button>`).join('')}</div></section>`
  }
  if(solution)panel+=`<section><h3>仿真读数</h3>${readout(solution)}${solution.wave?.length?'<button data-action="csv">导出波形 CSV</button>':''}</section>`
  if(report)panel+=`<section><h3>设计检查</h3><div class="cw-facts"><p>网络 <b>${report.nets}</b></p><p>过孔 <b>${report.vias}</b></p><p>未布通 <b>${report.unrouted}</b></p><p>错误 <b>${report.errors}</b></p></div>
   ${report.issues.slice(0,6).map(i=>`<p class="cw-alert">${esc(i.object)} · ${esc(i.message)}</p>`).join('')}</section>`
  if(step.analysis)panel+=`<section><h3>${esc(step.analysis.title)}</h3>${reportTable(step.analysis)}</section>`
  const plan=taskProgress(tape.steps,step.number)
  if(plan){
    const labels={ok:'已执行',failed:'未通过',pending:'待执行',rejected:'被拒绝',cancelled:'未执行'}
    const state={done:'已完成',review:'需复核',cancelled:'已停止',running:'执行中',paused:'已暂停'}
    const cursor=plan.items.filter(item=>item.step!=null).length
    panel+=`<section class="cw-task-history"><h3>任务清单 · ${cursor} / ${plan.items.length}</h3><p>${state[plan.state]}</p><ol>${plan.items.map(t=>`<li ${t.step===step.number?'aria-current="step"':''}><span>${esc(labels[t.state])}</span> ${t.step==null?esc(t.title):`<button data-go="${t.step}">${esc(t.title)}</button>`}</li>`).join('')}</ol></section>`
  }
  if(lesson.steps?.length)panel+=`<section><h3>观察与思考</h3><p>${esc(lesson.goal)}</p><ol>${lesson.steps.map(s=>'<li>'+esc(s)+'</li>').join('')}</ol></section>`
  $('.cw-body').innerHTML=panel
  if(sample!=null&&solution?.wave?.[sample]){
    const slider=$('.cw-body [data-sample]')
    slider.value=sample
    selectSample($('.cw-body'),slider,solution)
  }
  $('.cw-body').scrollTop=0
  const currentTask=$('.cw-task-history [aria-current]')
  if(currentTask)currentTask.parentElement.scrollTop=Math.max(0,currentTask.offsetTop-48)
 }
 function choose(i,step){
  player?.dispose();current=i;({tape,lesson}=cases[i])
  hidden=new Set();spread=0;picked=null;sheet='';view.fit()
  for(const b of all('[data-case]'))b.setAttribute('aria-pressed',String(Number(b.dataset.case)===i))
  $('.cw-eyebrow').textContent=cases.length>1?'实验 '+short(i+1)+' / '+short(cases.length):lesson.topic
  $('h1').textContent=lesson.title;$('h1').title=lesson.goal
  document.title=lesson.title+' · '+(options.brand||'Circuit Weave')
  $('.cw-index-tools select').value=''
  stages=tape.steps.filter((s,i)=>s.stage&&s.stage!==tape.steps[i-1]?.stage)
  $('.cw-index-tools').hidden=!!tape.build
  $('.cw-chapters').hidden=!stages.length
  $('[data-chapter]').innerHTML=stages.map((s,i)=>'<option value="'+s.number+'">'+short(i+1)+' · '+esc(s.stage)+'</option>').join('')
  $('.cw-jump input').max=tape.steps.length-1
  const reader=options.readStep?new IndexedFrames(tape,options.readStep):null
  player=new Playback({
    length:tape.steps.length,
    load:n=>{
      if(!reader)return frame(tape,n)
      const v=reader.load(n)
      if(typeof v.then==='function'){
        state=null
        $('.cw-screen').style.visibility='hidden'
        $('.cw-flag').textContent='正在读取第 '+n+' 步…'
        $('.cw-body').textContent=tape.steps[n].text
        $('.cw-state').textContent='读取中'
      }
      return v
    },
    show:(n,v)=>{
      if(view.p&&v.project.layers.length!==view.p.layers.length)hidden.clear()
      if(tape.build&&!manualMode){
        const next=v.step.command.view==='sch'?'sch':'pcb'
        if(next!==mode){view.clear();mode=next;view.fit()}
        const from=v.step.command.from?.split('.')[0]
        sheet=mode==='sch'&&from?v.project.parts.find(p=>p.id===from)?.sheet||'':''
      }
      state=v;picked=null;sample=null;$('.cw-screen').style.visibility='';paint()
    },
    clear:()=>{reader?.cancel();view.clear()},select:showSelection,
    animate:async(n,signal)=>{
      const pair=reader?(await reader.load(n)).tape:tape
      if(!signal.aborted)return view.animate(pair,n,signal,{replay:true})
    },
    error:err=>{if(err.name!=='AbortError'){$('.cw-body').textContent=err.message;$('.cw-flag').textContent='步骤加载失败，请重新选择'}}
  })
  list()
  if(!player.jump(step??tape.steps.length-1))player.jump(0)
 }
 const listen=(target,event,cb)=>target.addEventListener(event,cb,{signal:doc.signal})
 listen(host,'click',e=>{
  const b=e.target.closest('button');if(!b)return
  const d=b.dataset
  if(d.case!=null)choose(+d.case)
  if(d.step!=null||d.go!=null)player.jump(+(d.step??d.go))
  if(d.mode){manualMode=true;view.clear();mode=d.mode;view.fit();paint()}
  if(d.action==='first'||d.action==='last'){manualMode=!!options.lockMode;sheet='';hidden.clear();view.fit();player.jump(d.action==='first'?0:tape.steps.length-1)}
  if(d.partRef){picked={id:d.partRef};paint()}
  if(d.panel){
    const hiddenPanel=host.classList.toggle('hide-'+d.panel)
    b.setAttribute('aria-pressed',String(!hiddenPanel))
    if(!hiddenPanel&&d.panel==='index')showSelection(player.target)
  }
  if(d.option==='silk'){showSilk=!showSilk;paint()}
  if(d.option==='grid'){grid=!grid;paint()}
  if(d.action==='focus'||d.action==='exit'){
    host.classList.toggle('is-focus',d.action==='focus')
    $('.cw-screen').focus({preventScroll:true});paint()
  }
  if(d.layer!=null){const i=Number(d.layer);if(hidden.has(i))hidden.delete(i);else hidden.add(i);view.clear();paint()}
  if(d.net!=null){picked={...picked,net:d.net};paint()}
  if(d.action==='csv'&&state?.measurement?.solution?.wave?.length)download('trace-'+state.measurement.number+'.csv',waveCSV(state.measurement.solution),'text/csv')
  if(d.action)({next:()=>player.next(),back:()=>player.back(),replay:()=>player.replay(),save:()=>options.save?options.save():download(lesson.key+'-steps.json',JSON.stringify(tape)),in:()=>view.zoom(1.2),out:()=>view.zoom(1/1.2),fit:()=>view.fit()})[d.action]?.()
 })
 listen($('.cw-jump'),'submit',e=>{e.preventDefault();player.jump($('.cw-jump input').valueAsNumber)})
 listen($('.cw-index-tools select'),'change',list)
 listen($('[data-chapter]'),'change',e=>{sheet='';manualMode=false;hidden.clear();view.fit();player.jump(Number(e.target.value))})
 listen($('.cw-body'),'input',e=>{
  if(state?.measurement?.solution&&e.target.hasAttribute('data-sample')){
   sample=e.target.valueAsNumber
   const point=selectSample($('.cw-body'),e.target,state.measurement.solution,view)
   $('.cw-readings').textContent=readingLabel(point)
  }
 })
 listen($('.cw-layers'),'input',e=>{if(state&&e.target.type==='range'){spread=e.target.valueAsNumber;view.update(state.project,{explode:spread})}})
 listen($('.cw-layers'),'change',e=>{
   if(!state)return
   if(e.target.hasAttribute('data-isolate')){hidden=isolatedLayers(state.project.layers,e.target.value);view.clear();paint()}
   if(e.target.hasAttribute('data-sheet')){sheet=e.target.value;picked=null;view.clear();view.fit();paint()}
 })
 listen(host,'keydown',e=>{
  if(e.target.matches('input,select,textarea')||e.altKey||e.ctrlKey||e.metaKey)return
  if(e.key==='Escape'&&host.classList.contains('is-focus')){host.classList.remove('is-focus');paint();return}
  if(e.key==='ArrowRight')player.next()
  else if(e.key==='ArrowLeft')player.back()
  else return
  e.preventDefault()
 })
 choose(options.index??Math.max(0,cases.findIndex(c=>c.lesson.key==='bank')),options.step)
 return {get step(){return player.target},jump:n=>player.jump(n),destroy(){doc.abort();player.dispose();view.destroy();host.replaceChildren()}}
}
