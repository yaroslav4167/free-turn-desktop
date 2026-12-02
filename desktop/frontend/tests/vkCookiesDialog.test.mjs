import {test} from 'node:test'
import assert from 'node:assert/strict'
import {mkdtempSync, rmSync} from 'node:fs'
import {fileURLToPath, pathToFileURL} from 'node:url'
import {join} from 'node:path'
import {build} from 'esbuild'
import {JSDOM} from 'jsdom'
import React, {act} from 'react'
import {createRoot} from 'react-dom/client'

test('manual cookies live only in the settings dialog and errors never leak to the account', async t => {
  const dir = mkdtempSync(fileURLToPath(new URL('./.vk-cookies-', import.meta.url)))
  t.after(() => rmSync(dir, {recursive:true, force:true}))
  const output = join(dir, 'settings.mjs')
  await build({
    stdin:{contents:`import React from 'react'; import Card from './components/VKAccount'; import {useVKAccount} from './useVKAccount'; export default function Settings(){return <Card vk={useVKAccount()} connected={false}/>}`,
      resolveDir:fileURLToPath(new URL('../src', import.meta.url)),loader:'tsx'},
    outfile:output,bundle:true,format:'esm',platform:'node',jsx:'automatic',
    external:['react','react/*','react-dom','react-dom/*'],
    plugins:[{name:'synthetic-vk',setup(builder) {
      builder.onResolve({filter:/\/desktop$/}, () => ({path:'desktop',namespace:'mock'}))
      builder.onLoad({filter:/.*/,namespace:'mock'}, () => ({contents:'export const desktop=()=>globalThis.vkCookiesBackend'}))
    }}],
  })
  const dom = new JSDOM('<div id="root"></div>', {url:'http://localhost'})
  for (const name of ['window','document','HTMLElement','HTMLDetailsElement','Node','localStorage']) globalThis[name] = dom.window[name]
  globalThis.requestAnimationFrame = cb => setTimeout(cb, 0)
  globalThis.cancelAnimationFrame = clearTimeout
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let reject = true, submitted = [], busyResolve
  let account = {active:true,busy:false,displayName:'Original User',screenName:'original',userId:1,avatar:'',error:''}
  globalThis.vkCookiesBackend = {
    VKAccount:async () => ({...account}),
    OpenVKLogin:async () => {},
    ClearVKSession:async () => {},
    ImportVKCookies:async raw => {
      submitted.push(raw)
      if (reject) throw Error('Synthetic verification failed')
      await new Promise(resolve => { busyResolve = resolve })
      account = {...account,displayName:'Verified User'}
    },
  }
  const {default:Settings} = await import(pathToFileURL(output))
  const root = createRoot(document.getElementById('root'))
  t.after(async () => {await act(async () => root.unmount());dom.window.close();delete globalThis.vkCookiesBackend})
  const button = text => [...document.querySelectorAll('button')].find(b => b.textContent === text)
  const click = async b => {assert.ok(b);await act(async () => b.dispatchEvent(new window.MouseEvent('click',{bubbles:true})))}
  const input = async text => {await act(async () => {
    const textarea = document.querySelector('textarea')
    Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, 'value').set.call(textarea, text)
    textarea.dispatchEvent(new window.Event('input', {bubbles:true}))
    textarea.dispatchEvent(new window.Event('change', {bubbles:true}))
  })}
  await act(async () => root.render(React.createElement(Settings)))
  await click(button('Ввести cookies вручную'))
  assert.ok(document.querySelector('[role="dialog"]'))
  await input('remixsid=synthetic-private')
  await click(button('Отмена'))
  assert.equal(document.querySelector('textarea'), null)
  assert.deepEqual(submitted, [])
  await click(button('Ввести cookies вручную'))
  assert.equal(document.querySelector('textarea').value, '')
  await input('remixsid=synthetic-private')
  await click(button('Проверить и сохранить'))
  assert.deepEqual(submitted, ['remixsid=synthetic-private'])
  assert.match(document.querySelector('[role="dialog"] [role="alert"]').textContent, /Synthetic verification failed/)
  assert.match(document.querySelector('.vk-account-heading').textContent, /Original User/)
  assert.equal(document.querySelector('.vk-account-card > [role="alert"]'), null)
  assert.equal(document.querySelector('textarea').value, 'remixsid=synthetic-private')
  reject = false
  await click(button('Проверить и сохранить'))
  assert.equal(button('Отмена').disabled, true)
  await act(async () => busyResolve())
  assert.equal(document.querySelector('[role="dialog"]'), null)
  assert.match(document.querySelector('.vk-account-heading').textContent, /Verified User/)
  assert.doesNotMatch(document.body.textContent, /synthetic-private/)
  await click(button('Ввести cookies вручную'))
  assert.equal(document.querySelector('textarea').value, '')
})
