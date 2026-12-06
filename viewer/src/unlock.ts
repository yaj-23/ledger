import type {PhoneSnapshot} from '../../web/src/phoneSnapshot'

export type UnlockTask={result:Promise<PhoneSnapshot>,cancel:()=>void}

// Key derivation, JSON parsing and validation run off the UI thread. Terminating
// the worker cancels imports on lock/background and caps work on malformed files.
export function startUnlock(text:string,passphrase:string):UnlockTask{
 const worker=new Worker(new URL('./decrypt.worker.ts',import.meta.url),{type:'module'})
 let cancel=()=>{}
 const result=new Promise<PhoneSnapshot>((resolve,reject)=>{
  let finished=false
  const stop=()=>{finished=true;clearTimeout(timeout);worker.terminate()}
  const fail=(message:string)=>{if(finished)return;stop();reject(new Error(message))}
  const timeout=setTimeout(()=>fail('Unlock took too long. Try a smaller snapshot or retry on this device.'),30_000)
  cancel=()=>fail('Unlock cancelled.')
  worker.onmessage=(event:MessageEvent<{snapshot?:PhoneSnapshot,error?:string}>)=>{
   if(finished)return
   if(event.data.error||!event.data.snapshot){fail('The passphrase is incorrect, or the snapshot is damaged or unsupported.');return}
   stop();resolve(event.data.snapshot)
  }
  worker.onerror=()=>fail('Could not unlock the snapshot. Reload the viewer and try again.')
  try{worker.postMessage({text,passphrase})}catch{fail('Could not start unlocking this snapshot.')}
 })
 return {result,cancel:()=>cancel()}
}
