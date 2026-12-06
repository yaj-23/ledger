import {useEffect,useState} from 'react'
import {rulesForLegacySender,transferAccountKey,validateTransferRules,type TransferAccount,type TransferRule} from './moneyIn'
import './transferExclusions.css'

type Account=TransferAccount&{bank:string,account:string,currency:string}
const storageKey='ledger-account-transfer-exclusions-v1'
export function useTransferExclusions(transactions:Account[]){
 const [rules,setRules]=useState<TransferRule[]>([]),[ready,setReady]=useState(false),[error,setError]=useState('')
 useEffect(()=>{
  try{
   const saved=localStorage.getItem(storageKey)
   if(saved!==null){setRules(validateTransferRules(JSON.parse(saved)));setReady(true);return}
   // Wait for loaded accounts so an existing explicit sender can be migrated once.
   const sender=localStorage.getItem('ledger-own-transfer-sender')||''
   if(sender&&!transactions.length)return
   const migrated=validateTransferRules(rulesForLegacySender(transactions,sender))
   localStorage.setItem(storageKey,JSON.stringify(migrated));setRules(migrated);setReady(true)
  }catch{setError('Could not load account exclusions. Browser storage must be available before changing settings.')}
 },[transactions])
 const save=(next:TransferRule[])=>{
  const validated=validateTransferRules(next)
  localStorage.setItem(storageKey,JSON.stringify(validated));setRules(validated);setError('');setReady(true)
 }
 return {rules,save,ready,error}
}

export function TransferExclusions({transactions,rules,onSave,ready,error}:{transactions:Account[],rules:TransferRule[],onSave:(rules:TransferRule[])=>void,ready:boolean,error:string}){
 const accounts=new Map<string,Account>();transactions.forEach(t=>accounts.set(transferAccountKey(t),t))
 const [selected,setSelected]=useState(''),[currency,setCurrency]=useState(''),[amounts,setAmounts]=useState(''),[senders,setSenders]=useState(''),[message,setMessage]=useState('')
 const key=selected&&accounts.has(selected)?selected:(accounts.keys().next().value||'')
 const currencies=[...new Set(transactions.filter(t=>transferAccountKey(t)===key).map(t=>t.currency))].sort()
 const code=currencies.includes(currency)?currency:(currencies.includes('CAD')?'CAD':currencies[0]||'')
 const rule=rules.find(r=>r.accountKey===key&&r.currency===code)
 useEffect(()=>{setAmounts(rule?.amounts.join(', ')||'');setSenders(rule?.senders.join('\n')||'')},[key,code,rules])
 useEffect(()=>setMessage(''),[key,code])
 const save=(e:React.FormEvent)=>{
  e.preventDefault()
  try{
   const parts=amounts.split(',').map(s=>s.trim()).filter(Boolean)
   if(parts.some(s=>!/^\d+(?:\.\d{1,2})?$/.test(s)))throw new Error('Enter positive amounts separated by commas, for example 1200, 3000. Use no thousands separators.')
   const next={accountKey:key,currency:code,amounts:parts.map(Number),senders:senders.split('\n').map(s=>s.trim()).filter(Boolean)}
   const others=rules.filter(r=>r.accountKey!==key||r.currency!==code)
   onSave(next.amounts.length||next.senders.length?[...others,next]:others)
   setMessage('Saved for this receiving account and currency. Export a fresh snapshot to update your phone.')
  }catch(e){setMessage(e instanceof Error?e.message:'Could not save exclusions.')}
 }
 return <article className="panel"><h2>E-transfer exclusions by account</h2><p>Choose the receiving account and currency. Only its matching incoming e-transfers are hidden from totals; every record remains in Transactions. New accounts have no exclusions.</p>{error&&<p role="alert">{error}</p>}{accounts.size?<form onSubmit={save}><div className="spend-filters"><label>Receiving account<select value={key} onChange={e=>{setSelected(e.target.value);setCurrency('')}}>{[...accounts].map(([id,t])=><option key={id} value={id}>{t.bank} · {t.account}{t.accountMask?` · ••••${t.accountMask}`:''}</option>)}</select></label><label>Exclusion currency<select value={code} onChange={e=>setCurrency(e.target.value)}>{currencies.map(c=><option key={c} value={c}>{c||'Unknown'}</option>)}</select></label></div><label>Exact amounts to exclude<input value={amounts} onChange={e=>setAmounts(e.target.value)} placeholder="None — e.g. 1200, 3000"/></label><label>Sender names to exclude<textarea value={senders} onChange={e=>setSenders(e.target.value)} placeholder="One exact name per line, as shown after From:" rows={3}/></label><p className="notice">Leave both fields blank and save to remove this account’s exclusions. Settings are saved in this browser on this Mac and included in encrypted snapshots.</p><button className="primary" disabled={!ready}>Save account exclusions</button></form>:<p className="notice">Connect a bank and sync transactions to configure its accounts.</p>}{message&&<p role="status" className="notice">{message}</p>}</article>
}
