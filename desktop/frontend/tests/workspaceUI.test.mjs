import {test} from 'node:test'
import assert from 'node:assert/strict'
import {mkdtempSync, rmSync, readFileSync} from 'node:fs'
import {fileURLToPath, pathToFileURL} from 'node:url'
import {join} from 'node:path'
import {build} from 'esbuild'
import React from 'react'
import {renderToStaticMarkup} from 'react-dom/server'

test('Workspace main screen never requires VK; source selection is per profile and lockable', async t => {
  const dir=mkdtempSync(fileURLToPath(new URL('./.workspace-ui-',import.meta.url)))
  t.after(()=>rmSync(dir,{recursive:true,force:true}))
  const output=join(dir,'components.mjs')
  await build({
    stdin:{contents:`export {default as Connection} from './components/Connection'; export {default as Form} from './components/ServerForm';`,resolveDir:fileURLToPath(new URL('../src',import.meta.url)),loader:'tsx'},
    outfile:output,bundle:true,format:'esm',platform:'node',jsx:'automatic',
    external:['react','react/*','react-dom','react-dom/*'],logOverride:{'duplicate-object-key':'silent'},
  })
  const {Connection,Form}=await import(pathToFileURL(output))
  const server={id:'synthetic',name:'Synthetic',provider:'workspace',relaySource:'workspace',vkLinks:['https://calls.myteam.mail.ru/join/Synthetic'],otherRelayLinks:['https://vk.ru/call/join/SyntheticVK'],
    peer:'198.51.100.1:56000',connMode:'relay',mode:'udp',transport:'tcp',n:12,streamsPerCred:12,obfProfile:'none',obfKey:'',kcp:{},dnsServers:[]}
  const vk={account:{active:false,busy:false},busy:true,error:'Synthetic VK error',signIn:async()=>{},signOut:async()=>{},importCookies:async()=>{},dismissError:()=>{}}
  const props={servers:[server],selected:server,status:{state:'idle',serverId:'',provider:'',streams:0,total:0,txTotal:0,rxTotal:0},
    pending:false,vkAccount:vk,trafficHistory:{rx:[],tx:[]},onSelect:()=>{},onConnect:()=>{},onDisconnect:()=>{},onAdd:()=>{},onEdit:()=>{}}
  const render=p=>renderToStaticMarkup(React.createElement(Connection,p))
  const guest=render(props)
  assert.match(guest,/Гостевой вход через VK Workspace/)
  assert.doesNotMatch(guest,/vk-auth-banner|Synthetic VK error/)
  assert.doesNotMatch(guest,/<button[^>]*class="power-button[^"]*"[^>]*disabled/)
  const personal={...server,provider:'vk',relaySource:'vk',vkLinks:server.otherRelayLinks}
  assert.match(render({...props,selected:personal,servers:[personal]}),/vk-auth-banner/)
  const actualGuest=render({...props,selected:personal,servers:[personal],status:{...props.status,state:'connected',serverId:personal.id,provider:'workspace'}})
  assert.doesNotMatch(actualGuest,/vk-auth-banner|Synthetic VK error/)
  const empty=render({...props,selected:{...server,vkLinks:[]}})
  assert.match(empty,/Добавьте гостевую ссылку VK Workspace/)
  assert.match(empty,/<button[^>]*class="power-button[^"]*"[^>]*disabled/)
  const form=renderToStaticMarkup(React.createElement(Form,{value:server,onChange:()=>{},sourceLocked:true}))
  assert.match(form,/Источник TURN/)
  assert.match(form,/<button[^>]*aria-pressed="true"[^>]*disabled[^>]*>VK Workspace/)
  assert.match(form,/Гостевые ссылки VK Workspace/)
  assert.doesNotMatch(form,/Создать дополнительные звонки/)
  const personalForm=renderToStaticMarkup(React.createElement(Form,{value:personal,onChange:()=>{},sourceLocked:false}))
  assert.match(personalForm,/Ссылки на звонки VK Calls.*?<button[^>]*class="btn small vk-call-add"[^>]*aria-label="Создать дополнительные звонки"[^>]*>＋<\/button>/s)
  const lockedPersonalForm=renderToStaticMarkup(React.createElement(Form,{value:personal,onChange:()=>{},sourceLocked:true}))
  assert.match(lockedPersonalForm,/<button[^>]*disabled[^>]*aria-label="Создать дополнительные звонки"/)
  assert.match(form,/Потоков на аккаунт/)
  assert.equal((form.match(/type="range"/g)||[]).length,2)
  assert.match(form,/role="group"[^>]*>.*?VK Calls<\/button><button[^>]*>VK Workspace<\/button><\/div><span class="relay-source-caption guest"/s)
})

test('TURN source selector matches the mockup with one shared segmented frame', () => {
  const css=readFileSync(new URL('../src/style.css',import.meta.url),'utf8')
  const group=css.match(/\.relay-source-choice\s*\{([^}]+)\}/)?.[1]
  const button=css.match(/\.relay-source-choice > button\s*\{([^}]+)\}/)?.[1]
  assert.match(group,/display: inline-flex/)
  assert.match(group,/border: 1px solid var\(--border\)/)
  assert.match(group,/padding: 4px/)
  assert.doesNotMatch(group,/flex-wrap/)
  assert.match(button,/border: 0/)
  assert.match(button,/background: transparent/)
})
