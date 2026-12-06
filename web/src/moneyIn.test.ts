import { describe,expect,it } from 'vitest'
import { possibleETransfer, isOwnETransfer, isVisibleIncomingETransfer, incomingForScope, periodBounds } from './moneyIn'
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
  const t={name:'E-TRANSFER received',merchant:'',amount:-50,pending:false,date:'2026-12-01',bank:'Bank A',currency:'CAD'}
  const rows=[t,{...t,date:'2026-11-30'},{...t,bank:'Bank B'},{...t,currency:'USD'},{...t,amount:-1200},{...t,date:'2026-12-05'}]
  expect(incomingForScope(rows,{sender:'',bank:'Bank A',currency:'CAD',period:'month',now})).toEqual([t])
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
 it('shows only posted incoming e-transfers except the saved sender',()=>{
  const t={name:'INTERAC e-Transfer From: OTHER PERSON',merchant:'',amount:-50,pending:false}
  expect(isVisibleIncomingETransfer(t,'EXAMPLE P PERSON')).toBe(true)
  expect(isVisibleIncomingETransfer({...t,name:'INTERAC e-Transfer From: EXAMPLE P PERSON'},'EXAMPLE P PERSON')).toBe(false)
  expect(isVisibleIncomingETransfer({...t,name:'Bank transfer'},'EXAMPLE P PERSON')).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:50},'EXAMPLE P PERSON')).toBe(false)
  expect(isVisibleIncomingETransfer({...t,pending:true},'EXAMPLE P PERSON')).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:-1200},'EXAMPLE P PERSON')).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:-3000},'EXAMPLE P PERSON')).toBe(false)
  expect(isVisibleIncomingETransfer({...t,amount:-1199.99},'EXAMPLE P PERSON')).toBe(true)
  expect(isVisibleIncomingETransfer({...t,amount:-3000.01},'EXAMPLE P PERSON')).toBe(true)
 })
})
