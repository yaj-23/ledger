import {decryptSnapshot} from './decrypt'

self.onmessage=async(event:MessageEvent<{text:string,passphrase:string}>)=>{
 try{self.postMessage({snapshot:await decryptSnapshot(event.data.text,event.data.passphrase)})}
 catch{self.postMessage({error:'The passphrase is incorrect, or the snapshot is damaged or unsupported.'})}
}
