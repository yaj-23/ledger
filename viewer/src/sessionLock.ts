export const IDLE_LOCK_MS=5*60*1000

export function watchVisibility(lock:()=>void):()=>void{
 const hidden=()=>{if(document.hidden)lock()}
 const restored=(event:PageTransitionEvent)=>{if(event.persisted)lock()}
 document.addEventListener('visibilitychange',hidden)
 window.addEventListener('pagehide',lock)
 window.addEventListener('pageshow',restored)
 return()=>{
  document.removeEventListener('visibilitychange',hidden)
  window.removeEventListener('pagehide',lock)
  window.removeEventListener('pageshow',restored)
 }
}

export function watchInactivity(lock:()=>void):()=>void{
 let timer:ReturnType<typeof setTimeout>
 const reset=()=>{clearTimeout(timer);timer=setTimeout(lock,IDLE_LOCK_MS)}
 const events=['pointerdown','keydown','scroll'] as const
 events.forEach(event=>window.addEventListener(event,reset,{passive:true}));reset()
 return()=>{clearTimeout(timer);events.forEach(event=>window.removeEventListener(event,reset))}
}
