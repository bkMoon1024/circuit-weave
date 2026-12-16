async page => {
  const errors=[]
  page.on('pageerror',e=>errors.push(e.message))
  const assert=(ok,label)=>{if(!ok)throw new Error(label)}
  await page.setViewportSize({width:1440,height:900})
  await page.reload()
  await page.locator('.cw-state').waitFor()
  const cases=[]
  for(let i=0;i<7;i++){
    await page.locator('[data-case="'+i+'"]').click()
    const title=await page.locator('h1').innerText()
    const n=await page.locator('[data-step]').count()
    assert(n>=10,title+' missing steps')
    const reading=await page.locator('.cw-meter').innerText()
    assert(reading.includes('V'),title+' missing result')
    if(i===0)assert(reading.includes('9.091'),'LED current')
    const result=await page.evaluate(()=>{
      const [main,overlay,fx]=document.querySelectorAll('.cw-screen canvas')
      const pixels=()=>{
        const ctx=fx.getContext('2d')
        return ctx.getImageData(0,0,fx.width,fx.height).data.some((v,i)=>i%4===3&&v!==0)
      }
      const cursor=()=>Number(document.querySelector('.cw-jump input').value)
      const to=n=>document.querySelector('[data-step="'+n+'"]').click()
      const btn=document.querySelector('[data-action="next"]')
      to(0)
      for(let j=0;j<7;j++)btn.click()
      const after=cursor()
      to(2)
      const jump=cursor(),blank=!pixels()
      return {after,jump,blank,width:overlay.clientWidth,height:overlay.clientHeight}
    })
    assert(result.after===7&&result.jump===2&&result.blank,JSON.stringify(result))
    assert(result.width>100&&result.height>100,'canvas hidden')
    await page.locator('[data-step="'+(n-1)+'"]').click()
    for(const mode of ['pcb','sch','3d']){
      await page.locator('[data-mode="'+mode+'"]').click()
      const drawn=await page.evaluate(m=>{
        const canvas=document.querySelectorAll('.cw-screen canvas')[m==='3d'?0:1]
        if(!canvas.clientWidth||!canvas.clientHeight)return false
        const g=canvas.getContext('webgl2')
        if(g){const bytes=new Uint8Array(canvas.width*canvas.height*4);g.readPixels(0,0,canvas.width,canvas.height,g.RGBA,g.UNSIGNED_BYTE,bytes);return bytes.filter((n,i)=>i%4===3&&n>0).length>5000}
        const data=canvas.getContext('2d').getImageData(0,0,canvas.width,canvas.height).data
        return data.filter((n,i)=>i%4===3&&n>0).length>5000
      },mode)
      assert(drawn,'empty '+mode+' '+title)
    }
    if(i===1){
      await page.locator('.cw-layers input').fill('6')
      await page.locator('[data-layer="1"]').click()
      assert(await page.locator('[data-layer="1"]').getAttribute('aria-pressed')==='false','layer')
    }
    cases.push({title,steps:n-1,reading})
  }
  for(const width of [1280,960,820,640,390,320]){
    await page.setViewportSize({width,height:820})
    const overflow=await page.evaluate(()=>document.documentElement.scrollWidth-innerWidth)
    assert(overflow<=1,'overflow '+width+' '+overflow)
  }
  assert(errors.length===0,errors.join(','))
  return cases
}
