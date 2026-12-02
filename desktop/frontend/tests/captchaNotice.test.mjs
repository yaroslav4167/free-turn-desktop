import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'
import {connectionState} from '../src/connectionState.ts'

const read = file => readFileSync(new URL('../src/' + file, import.meta.url), 'utf8')

test('VK login is inline below the power button and blocks update interruptions', () => {
  const notice = read('components/VKAccount.tsx')
  assert.match(notice, /vk\.signIn\(\)/)
  assert.doesNotMatch(notice, /account\??\.cookies|access_token|localStorage/)
  const banner = notice.slice(notice.indexOf('export function VKAuthBanner'), notice.indexOf('export default function VKAccountCard'))
  assert.doesNotMatch(banner, /VKCookiesDialog|importCookies/)
  const app = read('App.tsx')
  assert.doesNotMatch(app, /<CaptchaNotice/)
  assert.match(app,/vk\.busy \|\| status\.state === 'auth_required'/)
  const connection = read('components/Connection.tsx')
  assert.ok(connection.indexOf('<VKAuthBanner') > connection.indexOf('className={\'power-button\''))
})

test('connected captcha warning keeps disconnect action and uses amber rather than a disconnected state', () => {
  const state = connectionState('connected', false, true)
  assert.equal(state.connected, true)
  assert.equal(state.action, 'Отключить')
  assert.equal(state.heading, 'VPN включён')
  const component = read('components/Connection.tsx')
  assert.match(component, /verificationRequired = connected && !!status\.captchaUrl/)
  assert.match(component, /verification-required/)
  const css = read('style.css')
  assert.match(css, /\.verification-required \.power-button\s*\{[^}]*--power-fill:\s*var\(--power-warn-fill\)/)
  assert.match(css, /--power-warn-fill: #493f26/)
  assert.match(css, /:root\[data-theme='light'\][^}]*--power-warn-fill: #fff0c7/)
})

test('verification opens automatically in an isolated child before normal desktop startup', () => {
  const main=readFileSync(new URL('../../main.go',import.meta.url),'utf8')
  assert.ok(main.indexOf('captchaview.RunChild(os.Stdin)')<main.indexOf('integration.HandleUpdateProcess()'))
  assert.ok(main.indexOf('captchaview.RunChild(os.Stdin)')<main.indexOf('NewApp()'))
  const engine=readFileSync(new URL('../../backend/engine.go',import.meta.url),'utf8')
  assert.match(engine,/presenter\(url\)/)
  assert.match(engine,/url != "" && presenter == nil/)
  const notice=read('components/CaptchaNotice.tsx')
  assert.match(notice,/onClick=\{\(\) => open\(\)\}/)
  assert.match(notice,/onClick=\{\(\) => open\(true\)\}/)
})

test('obsolete anonymous captcha setting is not offered with the v5 account authenticator', () => {
  const form=read('components/ServerForm.tsx')
  assert.doesNotMatch(form,/checked=\{s.manualCaptcha\}/)
  assert.doesNotMatch(form,/Пропускать авто-решение captcha/)
})
