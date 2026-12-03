import {test} from 'node:test'
import assert from 'node:assert/strict'
import {mkdtempSync, rmSync} from 'node:fs'
import {fileURLToPath, pathToFileURL} from 'node:url'
import {join} from 'node:path'
import {build} from 'esbuild'
import {JSDOM} from 'jsdom'
import React, {act} from 'react'
import {createRoot} from 'react-dom/client'

test('update dialog shows every skipped version and retries history failure without blocking update', async t => {
  const dir = mkdtempSync(fileURLToPath(new URL('./.update-notes-', import.meta.url)))
  t.after(() => rmSync(dir, {recursive:true, force:true}))
  const output = join(dir, 'notes.mjs')
  await build({
    entryPoints:[fileURLToPath(new URL('../src/components/UpdateReleaseNotes.tsx', import.meta.url))],
    outfile:output,bundle:true,format:'esm',platform:'node',jsx:'automatic',
    external:['react','react/*','react-dom','react-dom/*'],
    logOverride:{'duplicate-object-key':'silent'},
    plugins:[{name:'synthetic-history',setup(builder) {
      builder.onResolve({filter:/\/desktop$/}, () => ({path:'desktop',namespace:'mock'}))
      builder.onLoad({filter:/.*/,namespace:'mock'}, () => ({contents:'export const desktop=()=>globalThis.updateHistoryBackend'}))
    }}],
  })
  const dom = new JSDOM('<div id="root"></div>', {url:'http://localhost'})
  for (const name of ['window','document','HTMLElement','Node','localStorage']) globalThis[name] = dom.window[name]
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let reject = false, calls = 0, oldResolve
  const entries = [
    {version:'v4.0.2',publishedAt:'2026-12-03T12:00:00Z',notes:'Latest change'},
    {version:'v4.0.1',publishedAt:'',notes:'Intermediate fix'},
    {version:'v4.0.0',publishedAt:'',notes:'Major change'},
  ]
  globalThis.updateHistoryBackend = {UpdateReleaseHistory:async () => {
    calls++
    if (reject) throw Error('synthetic unavailable')
    return entries
  }}
  const {default:Notes} = await import(pathToFileURL(output))
  const root = createRoot(document.getElementById('root'))
  t.after(async () => {await act(async () => root.unmount());dom.window.close();delete globalThis.updateHistoryBackend})
  const state = {repository:'example/repo',currentKnown:true,currentVersion:'v3.0.14',latestVersion:'v4.0.2',releaseNotes:'Latest fallback'}
  const render = async value => act(async () => root.render(React.createElement(Notes, {state:value})))
  await render(state)
  assert.deepEqual([...document.querySelectorAll('article header strong')].map(e => e.textContent), ['v4.0.2','v4.0.1','v4.0.0'])
  assert.match(document.body.textContent, /Intermediate fix/)
  assert.match(document.body.textContent, /v3.0.14/)
  assert.equal(document.querySelectorAll('time').length, 1)
  await render({...state,busy:'downloading',received:10})
  assert.equal(calls, 1, 'progress polling must not refetch history')

  reject = true
  await render({...state,latestVersion:'v4.0.3'})
  assert.match(document.body.textContent, /Не удалось загрузить все версии/)
  assert.match(document.body.textContent, /Latest fallback/)
  assert.equal(document.querySelectorAll('article').length, 1)
  reject = false
  await act(async () => document.querySelector('button').click())
  assert.match(document.body.textContent, /Intermediate fix/)
  assert.doesNotMatch(document.body.textContent, /Не удалось загрузить все версии/)

  updateHistoryBackend.UpdateReleaseHistory = () => new Promise(resolve => { oldResolve = resolve })
  await render({...state,latestVersion:'v4.0.4'})
  updateHistoryBackend.UpdateReleaseHistory = async () => [{version:'v4.0.5',publishedAt:'',notes:'New target'}]
  await render({...state,latestVersion:'v4.0.5'})
  await act(async () => oldResolve([{version:'v4.0.4',publishedAt:'',notes:'Obsolete response'}]))
  assert.match(document.body.textContent, /New target/)
  assert.doesNotMatch(document.body.textContent, /Obsolete response/)
})
