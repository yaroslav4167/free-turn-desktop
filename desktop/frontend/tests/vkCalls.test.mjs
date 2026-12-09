import {test} from 'node:test'
import assert from 'node:assert/strict'
import {appendVKCall, createVKCalls} from '../src/vkCalls.ts'

test('append keeps source, inactive links, keys and routes; never overwrites existing links', () => {
  const profile = {provider:'vk', vkLinks:['https://vk.ru/call/join/Old', ''], otherRelayLinks:['workspace-synthetic'], key:'synthetic', routes:['LAN']}
  const result = appendVKCall(profile, 'https://vk.ru/call/join/New')
  assert.deepEqual(result.vkLinks, ['https://vk.ru/call/join/Old','https://vk.ru/call/join/New'])
  assert.equal(result.key, profile.key)
  assert.equal(result.routes, profile.routes)
  assert.equal(result.otherRelayLinks, profile.otherRelayLinks)
  assert.deepEqual(profile.vkLinks, ['https://vk.ru/call/join/Old',''])
  assert.equal(appendVKCall(result, result.vkLinks[0]).vkLinks.length, 2)
  for (const provider of ['workspace', 'direct']) assert.throws(() => appendVKCall({...profile,provider}, 'new'))
})

test('batch creates exactly 1–12 links sequentially', async () => {
  for (const count of [1,12]) {
    let calls = 0, outstanding = 0
    const accepted = [], progress = []
    assert.equal(await createVKCalls(count, async () => {
      assert.equal(outstanding++, 0)
      await Promise.resolve()
      outstanding--
      return `synthetic-${++calls}`
    }, async link => { accepted.push(link) }, () => false, n => progress.push(n)), count)
    assert.equal(calls, count)
    assert.equal(accepted.length, count)
    assert.equal(progress.at(-1), count)
  }
})

test('invalid count never reaches the API', async () => {
  for (const count of [0,13,-1,1.5,NaN]) {
    await assert.rejects(createVKCalls(count, () => { assert.fail('API called') }, async () => {}, () => false, () => {}))
  }
})

test('first error stops without retrying and preserves earlier results', async () => {
  let calls = 0
  const accepted = []
  await assert.rejects(createVKCalls(5, async () => {
    if (++calls === 3) throw new Error('rate limited')
    return `synthetic-${calls}`
  }, async link => { accepted.push(link) }, () => false, () => {}), /rate limited/)
  assert.equal(calls, 3)
  assert.deepEqual(accepted, ['synthetic-1','synthetic-2'])
})

test('cancel retains in-flight successful link but starts no further calls', async () => {
  let stop = false, calls = 0
  const accepted = []
  const done = await createVKCalls(12, async () => {
    calls++
    stop = true
    return 'synthetic-current'
  }, async link => { accepted.push(link) }, () => stop, () => {})
  assert.equal(done, 1)
  assert.equal(calls, 1)
  assert.deepEqual(accepted, ['synthetic-current'])
})

test('duplicate API response and persistence error stop the batch', async () => {
  let calls = 0
  await assert.rejects(createVKCalls(12, async () => { calls++; return 'same' },
    async () => {}, () => false, () => {}))
  assert.equal(calls, 2)
  calls = 0
  await assert.rejects(createVKCalls(12, async () => { calls++; return 'link' },
    async () => { throw new Error('disk full') }, () => false, () => {}), /disk full/)
  assert.equal(calls, 1)
})
