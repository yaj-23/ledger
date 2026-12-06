import {afterEach,describe,expect,it,vi} from 'vitest'
import {startUnlock} from './unlock'

class FakeWorker {
 static current:FakeWorker
 onmessage:((event:{data:unknown})=>void)|null=null
 onerror:(()=>void)|null=null
 terminate=vi.fn()
 postMessage=vi.fn()
 constructor(){FakeWorker.current=this}
}
afterEach(()=>{vi.unstubAllGlobals();vi.useRealTimers()})

describe('unlock worker lifetime',()=>{
 it('cancels pending work so a late result cannot unlock a locked viewer',async()=>{
  vi.stubGlobal('Worker',FakeWorker)
  const task=startUnlock('fictional ciphertext','fictional passphrase')
  const rejected=expect(task.result).rejects.toThrow('cancelled')
  task.cancel();FakeWorker.current.onmessage?.({data:{snapshot:{version:2,transactions:[]}}})
  await rejected
  expect(FakeWorker.current.terminate).toHaveBeenCalledOnce()
 })
 it('bounds resource use with a timeout',async()=>{
  vi.useFakeTimers();vi.stubGlobal('Worker',FakeWorker)
  const task=startUnlock('fictional ciphertext','fictional passphrase')
  const rejected=expect(task.result).rejects.toThrow('too long')
  vi.advanceTimersByTime(30_000)
  await rejected
  expect(FakeWorker.current.terminate).toHaveBeenCalledOnce()
 })
 it('terminates a completed worker instead of retaining its plaintext and keys',async()=>{
  vi.stubGlobal('Worker',FakeWorker)
  const task=startUnlock('fictional ciphertext','fictional passphrase')
  const snapshot={version:2,createdAt:'2026-01-01T00:00:00Z',transactions:[]}
  FakeWorker.current.onmessage?.({data:{snapshot}})
  expect(await task.result).toEqual(snapshot)
  expect(FakeWorker.current.terminate).toHaveBeenCalledOnce()
 })
})
