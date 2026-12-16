import {Playback,frame} from './playback.mjs'
import {CircuitView} from './view.mjs'

export function escapeHTML(s){return String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}
const esc=escapeHTML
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
export function waveChart(solution){
 const wave=solution?.wave
 if(!wave?.length)return ''
 const volt=wave.map(v=>v.v),lo=Math.min(0,...volt),hi=Math.max(.1,...volt),end=wave.at(-1).t
 const points=wave.map(v=>(8+v.t/(end||1)*264).toFixed(2)+','+(83-(v.v-lo)/(hi-lo)*68).toFixed(2)).join(' ')
 const label=esc(solution.probe)+' · '+display(hi)+' V'
 return `<div class="cw-chart"><div><strong>${label}</strong><span>${display(end*1000)} ms</span></div>
 <svg viewBox="0 0 280 96" role="img" aria-label="${label} 电压波形"><path d="M8 15h264M8 49h264M8 83h264M74 9v80m66-80v80m66-80v80" fill="none" stroke="#c8dede" stroke-dasharray="3 4"/>
 <polyline fill="none" stroke="#00857e" stroke-width="2.4" stroke-linejoin="round" points="${points}"/></svg></div>`
}
export function readout(solution) {
 if(!solution)return ''
 const currents=Object.entries(solution.current)
 const amp=currents.find(([k])=>k.startsWith('D'))||currents.find(([k])=>k.startsWith('R'))||currents[0]
 return `<div class="cw-meter">
 <div><span>${esc(solution.probe)} 电压</span><strong>${display(solution.volts[solution.probe])} <small>V</small></strong></div>
 ${amp?' <div><span>'+esc(amp[0])+' 电流</span><strong>'+display(amp[1]*1000)+' <small>mA</small></strong></div>':''}</div>${waveChart(solution)}`
}
export function review(host,cases,options={}){
 if(!cases?.length)throw new Error('没有可用的案例')
 const doc=new AbortController(),$=s=>host.querySelector(s),all=s=>host.querySelectorAll(s)
 host.classList.add('cw-review')
 host.innerHTML=`<div class="cw-top">
 <div class="cw-name"><span class="cw-logo">${glyph('signature')}</span><span><strong>${esc(options.brand||'Circuit Weave')}</strong><small>${esc(options.subtitle||'电路设计实验室')}</small></span></div>
 <nav class="cw-tabs" aria-label="实训案例">${cases.map(({lesson:l},i)=>`<button data-case="${i}">${esc(l.topic)}</button>`).join('')}</nav>
 <button class="cw-save" data-action="save">${glyph('save')}保存步骤</button></div>
 <div class="cw-head"><div><div class="cw-eyebrow"></div><h1></h1></div><div class="cw-goal"></div></div>
 <div class="cw-work">
 <aside class="cw-index"><div class="cw-bar"><b>${glyph('history')}操作步骤</b><span class="cw-counter"></span></div>
 <div class="cw-index-tools"><select aria-label="筛选步骤"><option value="">全部步骤</option><option value="errors">错误与回退</option><option value="simulate">仿真测量</option><option value="student">学生操作</option><option value="agent">Agent 操作</option></select></div>
 <div class="cw-steps"></div></aside>
 <main class="cw-main">
 <div class="cw-bar"><div class="cw-modes">${[['sch','原理图'],['pcb','PCB 2D'],['3d','3D']].map(([k,label])=>`<button data-mode="${k}">${glyph(k==='3d'?'box':k==='sch'?'sch':'board')}${label}</button>`).join('')}</div>
 <div class="cw-zoom"><button data-action="out" aria-label="缩小">${glyph('minus')}</button><span>100%</span><button data-action="in" aria-label="放大">${glyph('plus')}</button><button data-action="fit" aria-label="适应画布">${glyph('fit')}</button></div></div>
 <div class="cw-space"><div class="cw-screen" tabindex="0" role="img" aria-label="电路设计画布"></div>
 <div class="cw-flag"></div><div class="cw-caption"></div><div class="cw-scale"></div></div>
 <div class="cw-layers"></div>
 <div class="cw-footer"><div class="cw-transport"><button data-action="back">${glyph('prev')}上一步</button><button data-action="next" class="cw-primary">下一步${glyph('next')}</button><button data-action="replay">${glyph('repeat')}重播本步</button></div>
 <form class="cw-jump"><label>第 <input type="number" min="0" step="1" required aria-label="指定步骤"> 步</label><button>跳转</button></form></div>
 </main>
 <aside class="cw-right"><div class="cw-bar"><b>本步记录</b><span class="cw-state"></span></div><div class="cw-body"></div></aside>
 </div>
 <div class="cw-footnote"><span>${esc(options.footnote||'教学模型 · 结果来自已保存的设计步骤，不能作为生产验证。')}</span><span>方向键逐步查看 · 点击目录直接跳转</span></div>`
 let current=0,tape,lesson,player,state,mode=options.mode||'pcb',hidden=new Set(),picked=null,spread=0
 const view=new CircuitView($('.cw-screen'),{
   onPick:item=>{picked=item;paint()},
   onPoint:()=>{picked=null;paint()},
   onZoom:z=>$('.cw-zoom span').textContent=Math.round(z*100)+'%'
 })
 function list(){
  const filter=$('.cw-index-tools select').value
  $('.cw-steps').innerHTML=tape.steps.filter(s=>!filter||(filter==='errors'?(s.status!=='ok'||s.command.op==='undo'):s.command.op===filter||s.actor===filter)).map(s=>
    `<button data-step="${s.number}" class="cw-item${s.status!=='ok'?' is-error':''}" aria-current="${s.number===player?.target?'step':'false'}"><span>${short(s.number)}</span><span>${esc(s.text)}<small>${esc(actorName[s.actor]||s.actor)} · v${s.revision}</small></span></button>`).join('')||'<p class="cw-muted">没有符合条件的步骤</p>'
 }
 function showSelection(n){
  $('.cw-counter').textContent=n+' / '+(tape.steps.length-1)
  $('.cw-jump input').value=n
  $('[data-action="back"]').disabled=n===0
  $('[data-action="next"]').disabled=n===tape.steps.length-1
  $('[data-action="replay"]').disabled=n===0
  for(const b of all('[data-step]'))b.setAttribute('aria-current',Number(b.dataset.step)===n?'step':'false')
  const item=$('[aria-current="step"]'),box=$('.cw-steps')
  if(item){
    if(item.offsetTop<box.scrollTop||item.offsetTop+item.offsetHeight>box.scrollTop+box.clientHeight)box.scrollTop=item.offsetTop-box.clientHeight*.4
  }
  options.onStep?.(n,current)
 }
 function paint(){
  if(!state)return
  const {project:p,step,report,measurement}=state
  const cmd=step.command
  const solution=measurement?.solution
  const selected=picked?.id||cmd.id||cmd.part?.id
  const net=picked?.net||(!picked&&cmd.net)||''
  view.update(p,{mode,selected,net,hidden,explode:spread,solution,stimulus:measurement?.stimulus,report,labels:true})
  for(const b of all('[data-mode]'))b.setAttribute('aria-pressed',String(b.dataset.mode===mode))
  $('.cw-flag').innerHTML='<i></i>'+({sch:'原理图',pcb:'PCB', '3d':'3D 模型'})[mode]+'  /  '+p.parts.length+' 个器件'
  $('.cw-caption').textContent=mode==='3d'?'拖动旋转 · 滚轮缩放':'拖动画布 · 选择器件或网络'
  $('.cw-scale').textContent=net||'v'+step.revision
  $('.cw-layers').innerHTML=mode==='sch'?'<span>网络连接</span><span>点击端点追踪网络</span>':
   p.layers.map((l,i)=>`<button data-layer="${i}" aria-pressed="${!hidden.has(i)}"><i style="background:${/^#[\da-f]{6}$/i.test(l.color)?l.color:'#668899'}"></i>${esc(l.name)}</button>`).join('')+
   (mode==='3d'?`<label>分层 <input aria-label="层间距" type="range" min="0" max="10" step=".5" value="${spread}"></label>`:'')
  const status=step.status==='ok'
  $('.cw-state').textContent=status?step.number?'已记录':'起点':step.status==='rejected'?'未执行':'需修正'
  $('.cw-state').classList.toggle('is-error',!status)
  const part=p.parts.find(a=>a.id===selected)
  let panel=`<div class="cw-detail"><small>步骤 ${short(step.number)} · ${esc(actorName[step.actor]||step.actor)}</small><h2>${esc(step.text)}</h2>
    ${step.detail?'<p>'+esc(step.detail)+'</p>':''}${step.related?'<button class="cw-link" data-go="'+step.related+'">回看第 '+step.related+' 步</button>':''}</div>`
  if(picked&&part)panel+=`<section><h3>${esc(part.id)} · ${esc(part.label)}</h3><p>${esc(part.footprint)}</p><div class="cw-pinlist">${part.pins.map(q=>`<button data-net="${esc(q.net)}"><span>${esc(q.num)} · ${esc(q.name||'引脚')}</span><b>${esc(q.net||(q.nc?'不连接':'未连接'))}</b></button>`).join('')}</div></section>`
  if(solution)panel+=`<section><h3>仿真读数</h3>${readout(solution)}</section>`
  if(report)panel+=`<section><h3>设计检查</h3><div class="cw-facts"><p>网络 <b>${report.nets}</b></p><p>过孔 <b>${report.vias}</b></p><p>未布通 <b>${report.unrouted}</b></p><p>错误 <b>${report.errors}</b></p></div>
   ${report.issues.slice(0,6).map(i=>`<p class="cw-alert">${esc(i.object)} · ${esc(i.message)}</p>`).join('')}</section>`
  if(lesson.steps?.length)panel+=`<section><h3>观察与思考</h3><ol>${lesson.steps.map(s=>'<li>'+esc(s)+'</li>').join('')}</ol></section>`
  $('.cw-body').innerHTML=panel
  $('.cw-body').scrollTop=0
 }
 function choose(i,step){
  player?.dispose();current=i;({tape,lesson}=cases[i])
  hidden=new Set();spread=0;picked=null;view.fit()
  for(const b of all('[data-case]'))b.setAttribute('aria-pressed',String(Number(b.dataset.case)===i))
  $('.cw-eyebrow').textContent=cases.length>1?'实验 '+short(i+1)+' / '+short(cases.length):lesson.topic
  $('h1').textContent=lesson.title;$('.cw-goal').textContent=lesson.goal
  $('.cw-index-tools select').value=''
  $('.cw-jump input').max=tape.steps.length-1
  player=new Playback({
    length:tape.steps.length,load:n=>frame(tape,n),show:(n,v)=>{state=v;picked=null;paint()},
    clear:()=>view.clear(),select:showSelection,animate:(n,signal)=>view.animate(tape,n,signal),
    error:err=>{$('.cw-body').textContent=err.message}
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
  if(d.mode){view.clear();mode=d.mode;view.fit();paint()}
  if(d.layer!=null){const i=Number(d.layer);if(hidden.has(i))hidden.delete(i);else hidden.add(i);paint()}
  if(d.net!=null){picked={...picked,net:d.net};paint()}
  if(d.action)({next:()=>player.next(),back:()=>player.back(),replay:()=>player.replay(),save:()=>download(lesson.key+'-steps.json',JSON.stringify(tape)),in:()=>view.zoom(1.2),out:()=>view.zoom(1/1.2),fit:()=>view.fit()})[d.action]?.()
 })
 listen($('.cw-jump'),'submit',e=>{e.preventDefault();player.jump($('.cw-jump input').valueAsNumber)})
 listen($('.cw-index-tools select'),'change',list)
 listen($('.cw-layers'),'input',e=>{spread=e.target.valueAsNumber;view.update(state.project,{explode:spread})})
 listen(host,'keydown',e=>{
  if(e.target.matches('input,select,textarea')||e.altKey||e.ctrlKey||e.metaKey)return
  if(e.key==='ArrowRight')player.next()
  else if(e.key==='ArrowLeft')player.back()
  else return
  e.preventDefault()
 })
 choose(options.index||0,options.step)
 return {get step(){return player.target},jump:n=>player.jump(n),destroy(){doc.abort();player.dispose();view.destroy();host.replaceChildren()}}
}
