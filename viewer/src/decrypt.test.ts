import {describe,it,expect} from 'vitest'
import {decryptSnapshot,validateEnvelope} from './decrypt'
import {encryptPhoneSnapshot,makePhoneSnapshot} from '../../web/src/phoneSnapshot'
import fixture from '../tests/synthetic-encrypted.json'
import demo from '../tests/demo-encrypted.json'
import {incomingForScope} from '../../web/src/moneyIn'
import type {PhoneSnapshot} from '../../web/src/phoneSnapshot'

describe('private viewer snapshots',()=>{
 it('accepts legacy sender settings but never invents amount exclusions',async()=>{
  const t={date:'2026-01-01',name:'INTERAC e-Transfer From: OTHER PERSON',merchant:'',amount:-1200,category:'Transfers',pending:false,excluded:false,matched:false,isSpending:false,currency:'CAD',bank:'Bank',account:'Chequing'}
  const current=makePhoneSnapshot([t])
  const legacy={...current,version:2,ownTransferSender:'SAMPLE PERSON',eTransferExclusions:undefined} as unknown as PhoneSnapshot
  const envelope=await encryptPhoneSnapshot(legacy,'a test passphrase')
  const opened=await decryptSnapshot(JSON.stringify(envelope),'a test passphrase')
  expect(opened.eTransferExclusions).toEqual([{accountKey:opened.transactions[0].accountKey,currency:'CAD',amounts:[],senders:['SAMPLE PERSON']}])
  expect(incomingForScope(opened.transactions,{rules:opened.eTransferExclusions,bank:'',currency:'CAD',period:'all',now:new Date('2026-12-06T12:00:00Z')})).toHaveLength(1)
 })
 it('rejects snapshot rules referencing accounts outside the export',async()=>{
  const snapshot=makePhoneSnapshot([])
  snapshot.eTransferExclusions=[{accountKey:'foreign-account',currency:'CAD',amounts:[1200],senders:[]}]
  const envelope=await encryptPhoneSnapshot(snapshot,'a test passphrase')
  await expect(decryptSnapshot(JSON.stringify(envelope),'a test passphrase')).rejects.toThrow()
 })
 it('reproduces the public documentation demo using only fictional records',async()=>{
  const data=await decryptSnapshot(JSON.stringify(demo),'ledger demo only - not a real secret')
  expect(data.transactions).toHaveLength(16)
  expect(data.transactions.filter(t=>t.isSpending).reduce((sum,t)=>sum+t.amount,0)).toBeCloseTo(1210.30,2)
  const incoming=incomingForScope(data.transactions,{rules:data.eTransferExclusions,bank:'',currency:'CAD',period:'all',now:new Date('2026-12-06T12:00:00Z')})
  expect(incoming).toHaveLength(2)
  expect(incoming.reduce((sum,t)=>sum-t.amount,0)).toBe(185)
  expect(new Set(data.transactions.map(t=>t.bank))).toEqual(new Set(['Example Bank','Example Credit Union']))
  expect(data.eTransferExclusions[0].senders).toEqual(['Alex Example'])
  expect(Object.keys(data).sort()).toEqual(['createdAt','eTransferExclusions','transactions','version'])
 })
 it('opens an encrypted snapshot and rejects wrong passwords and changes',async()=>{
  const snapshot=makePhoneSnapshot([])
  const envelope=await encryptPhoneSnapshot(snapshot,'a test passphrase')
  expect(await decryptSnapshot(JSON.stringify(envelope),'a test passphrase')).toEqual(snapshot)
  await expect(decryptSnapshot(JSON.stringify(envelope),'wrong passphrase')).rejects.toThrow()
  await expect(decryptSnapshot(JSON.stringify({...envelope,iterations:1}),'a test passphrase')).rejects.toThrow()
  const changed=Uint8Array.from(atob(envelope.ciphertext),c=>c.charCodeAt(0));changed[0]^=1
  await expect(decryptSnapshot(JSON.stringify({...envelope,ciphertext:btoa(String.fromCharCode(...changed))}),'a test passphrase')).rejects.toThrow()
  expect(()=>validateEnvelope('{}')).toThrow()
 })
 it('rejects malformed, oversized and noncanonical envelopes',()=>{
  for(const text of ['null','[]','{','{}','x'.repeat(20_000_001)])expect(()=>validateEnvelope(text)).toThrow()
  expect(()=>validateEnvelope(JSON.stringify({...fixture,salt:' AQEBAQEBAQEBAQEBAQEBAQ=='}))).toThrow()
  expect(()=>validateEnvelope(JSON.stringify({...fixture,nonce:'AAAA'}))).toThrow()
  expect(()=>validateEnvelope(JSON.stringify({...fixture,unwantedPlaintext:'must not be saved'}))).toThrow()
 })
 it('reads the populated fictional fixture created outside the viewer',async()=>{
  const data=await decryptSnapshot(JSON.stringify(fixture),'a synthetic test passphrase')
  expect(data.transactions).toHaveLength(3)
  expect(data.transactions.filter(t=>t.isSpending).reduce((sum,t)=>sum+t.amount,0)).toBe(112.5)
  expect(data.version).toBe(3)
  expect(data).not.toHaveProperty('budgets')
  expect(data).not.toHaveProperty('dashboard')
  expect(data.transactions.every(t=>!!t.accountKey&&!('accountMask' in t))).toBe(true)
 })
 it('round-trips minimized transactions and keeps duplicate account labels separate',async()=>{
  const base={date:'2026-01-01',name:'INTERAC e-Transfer From: SAMPLE PERSON',merchant:'',amount:-50,category:'Transfers',pending:false,excluded:false,matched:false,isSpending:false,currency:'CAD',bank:'Bank',account:'Chequing',accountMask:'4321'}
  const snapshot=makePhoneSnapshot([{...base,accountId:'one'},{...base,accountId:'two'}],[{accountKey:'one',currency:'CAD',amounts:[1200],senders:['SAMPLE PERSON']}])
  const envelope=await encryptPhoneSnapshot(snapshot,'a test passphrase')
  const opened=await decryptSnapshot(JSON.stringify(envelope),'a test passphrase')
  expect(opened).toEqual(snapshot)
  expect(opened.transactions[0].accountKey).not.toBe(opened.transactions[1].accountKey)
  expect(JSON.stringify(opened)).not.toContain('accountMask')
 })
 it('rejects decrypted records that exceed display resource limits',async()=>{
  const base={date:'2026-01-01',name:'Example',merchant:'',amount:10,category:'Food',pending:false,excluded:false,matched:false,isSpending:true,currency:'CAD',bank:'Bank',account:'Chequing'}
  const snapshot=makePhoneSnapshot([base])
  snapshot.transactions[0].name='x'.repeat(2049)
  const envelope=await encryptPhoneSnapshot(snapshot,'a test passphrase')
  await expect(decryptSnapshot(JSON.stringify(envelope),'a test passphrase')).rejects.toThrow()
 })
 it('rejects too many chart categories and inconsistent account aliases',async()=>{
  const base={date:'2026-01-01',name:'Example',merchant:'',amount:10,category:'Food',pending:false,excluded:false,matched:false,isSpending:true,currency:'CAD',bank:'Bank',account:'Chequing'}
  const crowded=makePhoneSnapshot(Array.from({length:257},(_,i)=>({...base,category:`Category ${i}`})))
  const envelope=await encryptPhoneSnapshot(crowded,'a test passphrase')
  await expect(decryptSnapshot(JSON.stringify(envelope),'a test passphrase')).rejects.toThrow()
  const inconsistent=makePhoneSnapshot([base,base]);inconsistent.transactions[1].account='Different account'
  const other=await encryptPhoneSnapshot(inconsistent,'a test passphrase')
  await expect(decryptSnapshot(JSON.stringify(other),'a test passphrase')).rejects.toThrow()
 })
})
