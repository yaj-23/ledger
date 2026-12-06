import { describe,expect,it } from 'vitest'
import { possibleETransfer, isOwnETransfer, isVisibleIncomingETransfer, incomingForScope, periodBounds, rulesForLegacySender, validateTransferRules } from './moneyIn'
describe('possible e-transfer hints',()=>{
 it('recognizes common descriptions, but not ordinary Interac purchases',()=>{
  expect(possibleETransfer('INTERAC e-Transfer received','')).toBe(true)
  expect(possibleETransfer('E TRANSFER deposit','')).toBe(true)
  expect(possibleETransfer('Email money transfer','')).toBe(true)
  expect(possibleETransfer('INTERAC debit purchase','')).toBe(false)
  expect(possibleETransfer('Payroll','')).toBe(false)
 })
})

describe('overview incoming filters',()=>{
 it('matches bank, currency and inclusive period boundaries with the same exclusions',()=>{
  const now=new Date(2026,11,4,12)
  const t={name:'E-TRANSFER received',merchant:'',amount:-50,pending:false,date:'2026-12-01',bank:'Bank A',currency:'CAD',accountId:'receiving-one'}
  const rows=[t,{...t,date:'2026-11-30'},{...t,bank:'Bank B'},{...t,currency:'USD'},{...t,amount:-1200},{...t,date:'2026-12-05'}]
  expect(incomingForScope(rows,{rules:[{accountKey:'receiving-one',currency:'CAD',amounts:[1200],senders:[]}],bank:'Bank A',currency:'CAD',period:'month',now})).toEqual([t])
  expect(periodBounds('30d',now)).toEqual({start:'2026-11-05',end:'2026-12-04'})
  expect(periodBounds('year',now)).toEqual({start:'2026-01-01',end:'2026-12-04'})
  expect(periodBounds('all',now)).toEqual({start:'',end:'2026-12-04'})
 })
})

describe('own e-transfer sender',()=>{
 it('matches only the exact sender on an e-transfer',()=>{
  expect(isOwnETransfer('INTERAC e-Transfer From: EXAMPLE P PERSON','','example p person')).toBe(true)
  expect(isOwnETransfer('INTERAC e-Transfer From: EXAMPLE P PERSON JR','','example p person')).toBe(false)
  expect(isOwnETransfer('INTERAC e-Transfer From: SOMEONE ELSE','','example p person')).toBe(false)
  expect(isOwnETransfer('Deposit From: EXAMPLE P PERSON','','example p person')).toBe(false)
  expect(isOwnETransfer('INTERAC e-Transfer From: EXAMPLE P PERSON','','')).toBe(false)
 })
})

describe('incoming e-transfer view',()=>{
 it('migrates only an explicitly saved legacy sender, with no inherited amounts',()=>{
  const accounts=[{accountId:'one',currency:'CAD'},{accountId:'two',currency:'CAD'},{accountId:'one',currency:'USD'}]
  expect(rulesForLegacySender(accounts,'')).toEqual([])
  const rules=rulesForLegacySender(accounts,' SAMPLE PERSON ')
  expect(rules).toHaveLength(3)
  expect(rules.every(r=>r.amounts.length===0&&r.senders[0]==='SAMPLE PERSON')).toBe(true)
  expect(rules.some(r=>r.accountKey==='new-account')).toBe(false)
 })
 it('rejects invalid, duplicate and oversized account rules',()=>{
  const rule={accountKey:'one',currency:'CAD',amounts:[12.34],senders:['Sample']}
  expect(validateTransferRules([rule])).toEqual([rule])
  for(const invalid of [{...rule,amounts:[-1]},{...rule,amounts:[NaN]},{...rule,amounts:[1.234]},{...rule,senders:[' ']},{...rule,senders:['x'.repeat(301)]}])expect(()=>validateTransferRules([invalid])).toThrow()
  expect(()=>validateTransferRules([rule,rule])).toThrow()
  expect(()=>validateTransferRules([rule],new Set(['other']))).toThrow()
 })
 it('shows only posted incoming e-transfers except the saved sender',()=>{
  const t={name:'INTERAC e-Transfer From: OTHER PERSON',merchant:'',amount:-50,pending:false,accountId:'one',currency:'CAD'}
  const rules=[{accountKey:'one',currency:'CAD',amounts:[1200,3000],senders:['EXAMPLE P PERSON']}]
  expect(isVisibleIncomingETransfer(t,rules)).toBe(true)
  expect(isVisibleIncomingETransfer({...t,name:'INTERAC e-Transfer From: EXAMPLE P PERSON'},rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,name:'Bank transfer'},rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:50},rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,pending:true},rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:-1200},rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:-3000},rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:-1199.99},rules)).toBe(true)
  expect(isVisibleIncomingETransfer({...t,amount:-3000.01},rules)).toBe(true)
 })
 it('has no default exclusions and isolates both amounts and senders by account and currency',()=>{
  const t={name:'INTERAC e-Transfer From: SAMPLE PERSON',merchant:'',amount:-1200,pending:false,accountId:'one',currency:'CAD',bank:'Same Bank',account:'Chequing'}
  const rules=[{accountKey:'one',currency:'CAD',amounts:[1200,3000],senders:['SAMPLE PERSON']}]
  expect(isVisibleIncomingETransfer(t)).toBe(true)
  expect(isVisibleIncomingETransfer({...t,amount:-3000})).toBe(true)
  expect(isVisibleIncomingETransfer(t,rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,accountId:'two'},rules)).toBe(true)
  expect(isVisibleIncomingETransfer({...t,currency:'USD'},rules)).toBe(true)
  expect(isVisibleIncomingETransfer({...t,amount:-25},rules)).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:-25,accountId:'two'},rules)).toBe(true)
 })
})
