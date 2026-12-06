import { describe, expect, it } from 'vitest'
import { transactionCSV } from './csv'

describe('transaction export',()=>{
 it('includes all records, quotes text and neutralizes spreadsheet formulas',()=>{
  const base={date:'2026-01-01',bank:'Bank',account:'Checking',name:'=HYPERLINK("example")',merchant:'Store, Inc.',category:'Shopping',amount:-12.5,currency:'CAD',pending:false,matched:true,excluded:false}
  const result=transactionCSV([base,{...base,name:'second'}])
  expect(result.split('\r\n')).toHaveLength(3)
  expect(result).toContain('"\'=HYPERLINK(""example"")"')
  expect(result).toContain('"Store, Inc."')
  expect(result).toContain('"-12.5"')
 })
})
