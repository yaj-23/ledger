import { describe,expect,it } from 'vitest'
import { encryptPhoneSnapshot,makePhoneSnapshot } from './phoneSnapshot'

describe('phone snapshots',()=>{
 it('allowlists fields and encrypts the data using an authenticated key',async()=>{
  const t={date:'2026-01-01',name:'Private merchant',merchant:'',amount:10,category:'Food',pending:false,excluded:false,matched:false,isSpending:true,currency:'CAD',bank:'Bank',account:'Checking',accountMask:'1234',accessToken:'must-not-be-exported',accountId:'internal-id'}
  const snapshot=makePhoneSnapshot([t],[{accountKey:'internal-id',currency:'CAD',amounts:[1200],senders:['EXAMPLE P PERSON']}])
  expect(snapshot.version).toBe(3)
  expect(snapshot.eTransferExclusions).toEqual([{accountKey:snapshot.transactions[0].accountKey,currency:'CAD',amounts:[1200],senders:['EXAMPLE P PERSON']}])
  expect(Object.keys(snapshot).sort()).toEqual(['version','createdAt','transactions','eTransferExclusions'].sort())
  expect(Object.keys(snapshot.transactions[0]).sort()).toEqual(['date','name','merchant','amount','category','pending','excluded','matched','isSpending','currency','bank','account','accountKey'].sort())
  expect(JSON.stringify(snapshot)).not.toContain('must-not-be-exported')
  expect(JSON.stringify(snapshot)).not.toContain('internal-id')
  expect(JSON.stringify(snapshot)).not.toContain('accountMask')
  const output=await encryptPhoneSnapshot(snapshot,'a long passphrase')
  expect(JSON.stringify(output)).not.toContain('Private merchant')
  const decode=(s:string)=>Uint8Array.from(atob(s),c=>c.charCodeAt(0))
  const material=await crypto.subtle.importKey('raw',new TextEncoder().encode('a long passphrase'),'PBKDF2',false,['deriveKey'])
  const key=await crypto.subtle.deriveKey({name:'PBKDF2',hash:'SHA-256',salt:decode(output.salt),iterations:output.iterations},material,{name:'AES-GCM',length:256},false,['decrypt'])
  const plain=await crypto.subtle.decrypt({name:'AES-GCM',iv:decode(output.nonce)},key,decode(output.ciphertext))
  expect(JSON.parse(new TextDecoder().decode(plain))).toEqual(snapshot)
  await expect(crypto.subtle.decrypt({name:'AES-GCM',iv:decode(output.nonce)},key,decode(output.ciphertext).slice(0,-1))).rejects.toThrow()
 })
 it('keeps identically named accounts separate without revealing source identifiers',()=>{
  const base={date:'2026-01-01',name:'Example',merchant:'Example',amount:10,category:'Food',pending:false,excluded:false,matched:false,isSpending:true,currency:'CAD',bank:'Bank',account:'Chequing',accountMask:'4321'}
  const source=[{...base,accountId:'private-id-one'},{...base,accountId:'private-id-one'},{...base,accountId:'private-id-two'}]
  const snapshot=makePhoneSnapshot(source)
  const keys=snapshot.transactions.map(t=>t.accountKey)
  expect(keys[0]).toBe(keys[1])
  expect(keys[0]).not.toBe(keys[2])
  expect(keys[0]).not.toBe(makePhoneSnapshot(source).transactions[0].accountKey)
  expect(JSON.stringify(snapshot)).not.toContain('private-id-')
  expect(JSON.stringify(snapshot)).not.toContain('4321')
 })
 it('maps rules to fresh aliases without merging identically named accounts',()=>{
  const t={date:'2026-01-01',name:'INTERAC e-Transfer received',merchant:'',amount:-1200,category:'Transfers',pending:false,excluded:false,matched:false,isSpending:false,currency:'CAD',bank:'Bank',account:'Chequing'}
  const data=makePhoneSnapshot([{...t,accountId:'one'},{...t,accountId:'two'}],[{accountKey:'one',currency:'CAD',amounts:[1200],senders:[]},{accountKey:'not-exported',currency:'CAD',amounts:[3000],senders:[]}])
  expect(data.eTransferExclusions).toEqual([{accountKey:data.transactions[0].accountKey,currency:'CAD',amounts:[1200],senders:[]}])
  expect(data.eTransferExclusions[0].accountKey).not.toBe(data.transactions[1].accountKey)
 })
})
