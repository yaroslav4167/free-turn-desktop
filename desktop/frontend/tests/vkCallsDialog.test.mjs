import {test} from 'node:test'
import assert from 'node:assert/strict'
import {mkdtempSync, rmSync} from 'node:fs'
import {fileURLToPath, pathToFileURL} from 'node:url'
import {join} from 'node:path'
import {build} from 'esbuild'
import {JSDOM} from 'jsdom'
import React, {act} from 'react'
import {createRoot} from 'react-dom/client'

test('creation dialog closes only after complete saved success, never after error or cancellation', async t => {
  const dir = mkdtempSync(fileURLToPath(new URL('./.vk-create-', import.meta.url)))
  t.after(() => rmSync(dir, {recursive:true, force:true}))
  const output = join(dir, 'dialog.mjs')
  await build({entryPoints:[fileURLToPath(new URL('../src/components/VKCallsDialog.tsx', import.meta.url))],
    outfile:output, bundle:true, format:'esm', platform:'node', jsx:'automatic',
    external:['react','react-dom','react-dom/*'], logOverride:{'duplicate-object-key':'silent'}})
  const dom = new JSDOM('<div id="root"></div>', {url:'http://localhost'})
  for (const name of ['window','document','HTMLElement','HTMLDetailsElement','Node']) globalThis[name] = dom.window[name]
  globalThis.requestAnimationFrame = cb => setTimeout(cb,0)
  globalThis.cancelAnimationFrame = clearTimeout
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  dom.window.HTMLElement.prototype.attachEvent = () => {}
  dom.window.HTMLElement.prototype.detachEvent = () => {}
  const {default:Dialog} = await import(pathToFileURL(output))
  const root = createRoot(document.getElementById('root'))
  t.after(async () => { await act(async () => root.unmount()); dom.window.close() })
  const click = async text => {
    const button = [...document.querySelectorAll('button')].find(b => b.textContent === text)
    assert.ok(button, text)
    await act(async () => button.click())
  }
  for (const scenario of ['editor success','connect success','API error','save error','cancel']) {
    let closed = 0, success = 0, calls = 0, finish
    const accepted = []
    window.go = {main:{App:{CreateVKCall: async () => {
      calls++
      if (scenario === 'API error') throw new Error('synthetic API failure')
      if (scenario === 'cancel') return new Promise(resolve => { finish = resolve })
      return 'https://vk.ru/call/join/Synthetic'
    }}}}
    await act(async () => root.render(React.createElement(Dialog, {
      key:scenario, onClose:() => { closed++ },
      forConnection: scenario === 'connect success',
      onSuccess:scenario === 'editor success' ? undefined : () => { success++ },
      onLink:async link => {
        if (scenario === 'save error') throw new Error('synthetic save failure')
        accepted.push(link)
      },
    })))
    assert.doesNotMatch(document.body.textContent, /При ошибке или отмене уже добавленные ссылки сохраняются/)
    if (scenario === 'connect success') assert.match(document.body.textContent, /Для подключения нужен хотя бы один звонок.*подозрительной/)
    else assert.doesNotMatch(document.body.textContent, /Для подключения нужен хотя бы один звонок/)
    await click('Создать')
    if (scenario === 'cancel') {
      await click('Отменить оставшиеся')
      await act(async () => finish('https://vk.ru/call/join/Synthetic'))
    }
    assert.equal(calls, 1)
    assert.equal(closed, scenario === 'editor success' ? 1 : 0, scenario)
    assert.equal(success, scenario === 'connect success' ? 1 : 0, scenario)
    if (scenario === 'API error' || scenario === 'save error') assert.ok(document.querySelector('[role="alert"]'))
    if (scenario === 'save error') assert.equal(document.querySelector('textarea').value, 'https://vk.ru/call/join/Synthetic')
    else if (scenario !== 'API error') assert.equal(accepted.length, 1)
  }
})
