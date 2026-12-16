// Import wasm_exec.js from the exact Go toolchain used for the build first.
export async function start(input){
  if(typeof globalThis.Go!=='function')throw new Error('Load the matching Go wasm_exec.js runtime')
  if(globalThis.circuitWeaveInvoke)throw new Error('Use one instance per Worker')
  const go=new globalThis.Go()
  const bytes=typeof input==='string'||input instanceof URL?await (await fetch(input)).arrayBuffer():input
  const result=await WebAssembly.instantiate(bytes,go.importObject)
  const running=go.run(result.instance)
  const invoke=globalThis.circuitWeaveInvoke
  if(!invoke)throw new Error('Circuit Weave did not start')
  let stopped=false
  function call(op,args={}){
    if(stopped)throw new Error('Engine is closed')
    const response=JSON.parse(invoke(JSON.stringify({...args,op})))
    if(response.error)throw new Error(response.error)
    return response.value
  }
  call.close=()=>{
    if(!stopped){
      stopped=true
      globalThis.circuitWeaveStop()
      for(const timer of go._scheduledTimeouts?.values()||[])clearTimeout(timer)
      go._scheduledTimeouts?.clear()
    }
    return running
  }
  return call
}
