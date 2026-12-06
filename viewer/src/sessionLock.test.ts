import {afterEach,describe,expect,it,vi} from 'vitest'
import {IDLE_LOCK_MS,watchInactivity,watchVisibility} from './sessionLock'

afterEach(()=>{vi.unstubAllGlobals();vi.useRealTimers()})
describe('viewer auto-lock',()=>{
 it('locks on backgrounding and page exit, then removes listeners on cleanup',()=>{
  const document=Object.assign(new EventTarget(),{hidden:false}),window=new EventTarget(),lock=vi.fn()
  vi.stubGlobal('document',document);vi.stubGlobal('window',window)
  const dispose=watchVisibility(lock)
  document.dispatchEvent(new Event('visibilitychange'));expect(lock).not.toHaveBeenCalled()
  document.hidden=true;document.dispatchEvent(new Event('visibilitychange'));expect(lock).toHaveBeenCalledOnce()
  window.dispatchEvent(new Event('pagehide'));expect(lock).toHaveBeenCalledTimes(2)
  dispose();window.dispatchEvent(new Event('pagehide'));expect(lock).toHaveBeenCalledTimes(2)
 })
 it('locks after five idle minutes, with activity resetting the deadline',()=>{
  vi.useFakeTimers();const window=new EventTarget(),lock=vi.fn();vi.stubGlobal('window',window)
  const dispose=watchInactivity(lock)
  vi.advanceTimersByTime(IDLE_LOCK_MS-1);expect(lock).not.toHaveBeenCalled()
  window.dispatchEvent(new Event('pointerdown'))
  vi.advanceTimersByTime(IDLE_LOCK_MS-1);expect(lock).not.toHaveBeenCalled()
  vi.advanceTimersByTime(1);expect(lock).toHaveBeenCalledOnce()
  dispose()
 })
 it('cancels the idle timer when the unlocked session ends',()=>{
  vi.useFakeTimers();vi.stubGlobal('window',new EventTarget());const lock=vi.fn()
  const dispose=watchInactivity(lock);dispose()
  vi.advanceTimersByTime(IDLE_LOCK_MS*2);expect(lock).not.toHaveBeenCalled()
 })
})
