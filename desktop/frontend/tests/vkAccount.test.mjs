import {test} from 'node:test'
import assert from 'node:assert/strict'
import {mkdtempSync, rmSync} from 'node:fs'
import {fileURLToPath, pathToFileURL} from 'node:url'
import {join} from 'node:path'
import {build} from 'esbuild'
import React from 'react'
import {renderToStaticMarkup} from 'react-dom/server'

test('VK banner and settings account follow the Android signed-out, signed-in and expired flow', async t => {
  const dir = mkdtempSync(fileURLToPath(new URL('./.vk-account-', import.meta.url)))
  t.after(() => rmSync(dir, {recursive: true, force: true}))
  const output = join(dir, 'account.mjs')
  await build({entryPoints: [fileURLToPath(new URL('../src/components/VKAccount.tsx', import.meta.url))],
    outfile: output, bundle: true, format: 'esm', platform: 'node', jsx: 'automatic',
    external: ['react', 'react/jsx-runtime', 'react-dom']})
  const {default: Card, VKAuthBanner: Banner} = await import(pathToFileURL(output))
  const empty = {active:false, busy:false, displayName:'', screenName:'', userId:0, avatar:'', error:''}
  const controller = account => ({account, busy:account.busy, error:'', signIn:async()=>{}, signOut:async()=>{}})
  const render = (Component, props) => renderToStaticMarkup(React.createElement(Component, props))
  assert.match(render(Banner, {vk:controller(empty)}), /Войдите в VK/)
  assert.equal(render(Banner, {vk:controller({...empty,active:true})}), '')
  assert.match(render(Banner, {vk:controller({...empty,active:true}), expired:true}), /Сессия VK истекла/)
  const logged = {...empty,active:true,displayName:'Synthetic User',screenName:'synthetic',userId:42,avatar:'data:image/png;base64,iVBORw0KGgo='}
  const card = render(Card, {vk:controller(logged),connected:false})
  assert.match(card, /Synthetic User/)
  assert.match(card, /@synthetic/)
  assert.match(card, /<img[^>]+data:image\/png;base64,/)
  assert.match(card, /Войти заново/)
  assert.match(card, /Выйти из VK/)
  const pending = render(Card, {vk:controller({...empty,active:true,displayName:'id42',userId:42}),connected:true})
  assert.equal((pending.match(/id42/g) || []).length, 1)
  assert.match(pending, /Аккаунт подключён/)
  const inactive = render(Card, {vk:controller({...logged,active:false}),connected:false})
  assert.doesNotMatch(inactive, /Synthetic User|@synthetic|<img/)
  assert.doesNotMatch(render(Card, {vk:controller({...logged,avatar:'https://untrusted.test/track'}),connected:false}), /untrusted\.test/)
  assert.match(render(Banner, {vk:{...controller(empty),busy:true}}), /Продолжить вход/)
  assert.match(card, /Ввести cookies вручную/)
  assert.doesNotMatch(render(Banner, {vk:controller(empty)}), /cookies вручную/)
  const failed = render(Card, {vk:{...controller(logged),error:'Synthetic failure',dismissError:()=>{}},connected:false})
  assert.match(failed, /Synthetic failure/)
  assert.match(failed, /aria-label="Закрыть"/)
})
