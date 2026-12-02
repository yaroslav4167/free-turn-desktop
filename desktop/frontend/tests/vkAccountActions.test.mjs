import {test} from 'node:test'
import assert from 'node:assert/strict'
import {mkdtempSync, rmSync} from 'node:fs'
import {fileURLToPath, pathToFileURL} from 'node:url'
import {join} from 'node:path'
import {build} from 'esbuild'
import {JSDOM} from 'jsdom'
import React, {act} from 'react'
import {createRoot} from 'react-dom/client'

test('cancelled VK relogin retains identity; actual failures can be dismissed or expire', async t => {
  const dir = mkdtempSync(fileURLToPath(new URL('./.vk-actions-', import.meta.url)))
  t.after(() => rmSync(dir, {recursive:true, force:true}))
  const output = join(dir, 'hook.mjs')
  await build({
    entryPoints:[fileURLToPath(new URL('../src/useVKAccount.ts', import.meta.url))],
    outfile:output, bundle:true, format:'esm', platform:'node',
    external:['react', 'react/*'],
    plugins:[{name:'synthetic-vk', setup(builder) {
      builder.onResolve({filter:/\/desktop$/}, () => ({path:'desktop',namespace:'mock'}))
      builder.onLoad({filter:/.*/,namespace:'mock'}, () => ({
        contents:'export const desktop=()=>globalThis.vkTestBackend',
      }))
    }}],
  })
  const dom = new JSDOM('<div id="root"></div>', {url:'http://localhost'})
  for (const name of ['window','document','HTMLElement','Node']) globalThis[name] = dom.window[name]
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  const account = {active:true,busy:false,displayName:'Synthetic User',screenName:'synthetic',userId:42,avatar:'',error:''}
  let failure = false
  globalThis.vkTestBackend = {
    VKAccount:async () => ({...account}),
    // A native user cancellation is a successful no-op at the Wails boundary.
    OpenVKLogin:async () => { if (failure) throw Error('Synthetic sign-in failure') },
    ClearVKSession:async () => {},
  }
  const {useVKAccount} = await import(pathToFileURL(output))
  let controller
  function Harness() { controller = useVKAccount(); return null }
  const root = createRoot(document.getElementById('root'))
  t.after(async () => {
    await act(async () => root.unmount())
    dom.window.close()
    delete globalThis.vkTestBackend
  })
  await act(async () => root.render(React.createElement(Harness)))
  await act(async () => controller.signIn())
  assert.equal(controller.error, '')
  assert.equal(controller.account.displayName, account.displayName)
  assert.equal(controller.account.active, true)
  assert.equal(controller.busy, false)

  failure = true
  await act(async () => controller.signIn())
  assert.equal(controller.error, 'Synthetic sign-in failure')
  await act(async () => controller.dismissError())
  assert.equal(controller.error, '')
  assert.equal(controller.account.active, true)

  // Capture the error-expiry callback without waiting eight real seconds.
  const realSetTimeout = globalThis.setTimeout
  let expire
  globalThis.setTimeout = (callback, ms, ...args) => {
    if (ms === 8000) { expire = callback; return realSetTimeout(() => {}, 60000) }
    return realSetTimeout(callback, ms, ...args)
  }
  try {
    await act(async () => controller.signIn())
    assert.ok(expire)
    await act(async () => expire())
    assert.equal(controller.error, '')
  } finally { globalThis.setTimeout = realSetTimeout }

  failure = false
  account.error = 'Synthetic verification warning'
  await act(async () => controller.signIn())
  assert.equal(controller.error, account.error)
  await act(async () => controller.dismissError())
  assert.equal(controller.error, '')
  account.error = ''
  await act(async () => controller.signIn())
  assert.equal(controller.error, '')
})
