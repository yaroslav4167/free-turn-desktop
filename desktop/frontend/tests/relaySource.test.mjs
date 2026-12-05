import {test} from 'node:test'
import assert from 'node:assert/strict'
import {relayProvider, workspaceInvite, selectRelaySource, requiresVKAccount, relayLinkError} from '../src/relaySource.ts'

const vk = 'https://vk.ru/call/join/SyntheticVK'
const ws = 'https://calls.myteam.mail.ru/join/Synthetic_Workspace-1'

test('Workspace is migrated by exact host and never requires a VK account', () => {
  const legacy = {provider:'vk',vkLinks:[ws]}
  assert.equal(relayProvider(legacy), 'workspace')
  assert.equal(requiresVKAccount(legacy), false)
  assert.equal(requiresVKAccount({provider:'direct',vkLinks:[vk]}), false)
  assert.equal(requiresVKAccount({provider:'vk',relaySource:'vk',vkLinks:[vk]}), true)
  for (const raw of [ws, ws+'?tracking=demo',ws+'#demo']) assert.equal(workspaceInvite(raw),true)
  for (const raw of [
    'https://calls.myteam.mail.ru.evil.test/join/demo',
    'https://user@calls.myteam.mail.ru/join/demo',
    'https://calls.myteam.mail.ru:443/join/demo',
    'http://calls.myteam.mail.ru/join/demo',
    'https://calls.myteam.mail.ru/join/',
    'https://calls.myteam.mail.ru/join/demo/extra',
  ]) assert.equal(workspaceInvite(raw),false,raw)
})

test('explicit source selection preserves both link sets and unrelated profile settings', () => {
  const original = {provider:'vk',vkLinks:[vk],peer:'198.51.100.1:56000',wgClientConf:'synthetic config',routingLists:[{id:'demo'}]}
  const guest = selectRelaySource(original,'workspace')
  assert.deepEqual(guest.vkLinks,[])
  assert.deepEqual(guest.otherRelayLinks,[vk])
  guest.vkLinks=[ws]
  const restored = selectRelaySource(guest,'vk')
  assert.deepEqual(restored.vkLinks,[vk])
  assert.deepEqual(restored.otherRelayLinks,[ws])
  assert.equal(restored.peer,original.peer)
  assert.equal(restored.wgClientConf,original.wgClientConf)
  assert.equal(restored.routingLists,original.routingLists)
  assert.deepEqual(selectRelaySource(restored,'workspace').vkLinks,[ws])
  restored.vkLinks.push('mutated')
  assert.deepEqual(original.vkLinks,[vk])
})

test('mixed sources and mismatched explicit selections are rejected', () => {
  assert.ok(relayLinkError({provider:'workspace',vkLinks:[ws,vk]}))
  assert.ok(relayLinkError({provider:'vk',relaySource:'vk',vkLinks:[ws]}))
  assert.ok(relayLinkError({provider:'workspace',vkLinks:['https://calls.myteam.mail.ru.evil.test/join/demo']}))
  assert.equal(relayLinkError({provider:'workspace',vkLinks:[ws]}),'')
  assert.equal(relayLinkError({provider:'direct',vkLinks:[ws,vk]}),'')
})
