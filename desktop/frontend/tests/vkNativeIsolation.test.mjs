import {test} from 'node:test'
import assert from 'node:assert/strict'
import {readFileSync} from 'node:fs'

const read = path => readFileSync(new URL('../../'+path, import.meta.url), 'utf8')

test('VK login transports cookies through a private pipe, never URL arguments or a page bridge', () => {
  const controller = read('captchaview/controller.go')
  assert.match(controller, /exec.CommandContext\(ctx, executable, ChildFlag\)/)
  assert.match(controller, /cmd.Stderr = io.Discard/)
  assert.match(controller, /cfg.Auth && \(command == "accepted" \|\| command == "rejected"\)/)
  const account = read('vk_account.go')
  assert.match(account, /vk.VerifySession/)
  assert.match(account, /mobile.SetVKSession/)
  assert.doesNotMatch(account, /EventsEmit|BrowserOpenURL|document.cookie/)
  const engine = read('backend/vk_auth.go')
  assert.ok(engine.indexOf('e.forceStop()') < engine.indexOf('presenter(ctx)'))
  assert.match(engine, /e.planGeneration == generation/)
  assert.match(engine, /OnVKCookiesUpdated\(string\) \{\}/)
})

test('each native login uses HttpOnly-capable cookie APIs and keeps media capture denied', () => {
  const linux = read('captchaview/native_linux.c')
  assert.match(linux, /webkit_cookie_manager_get_cookies/)
  assert.match(linux, /webkit_permission_request_deny/)
  assert.match(linux, /webkit_settings_set_enable_media_stream\(settings,FALSE\)/)
  const mac = read('captchaview/native_darwin.m')
  assert.match(mac, /httpCookieStore getAllCookies/)
  assert.match(mac, /WKPermissionDecisionDeny/)
  const windows = read('captchaview/native_windows.go')
  assert.match(windows, /GetCookieManager/)
  assert.match(windows, /cookiesVTable/)
  assert.match(windows, /SetGlobalPermission\(edge.CoreWebView2PermissionStateDeny\)/)
  for (const source of [linux, mac, windows]) assert.doesNotMatch(source, /document\.cookie/)
})

test('Windows login keeps failed redirects recoverable instead of exiting through Chromium.Navigate', () => {
  const windows = read('captchaview/native_windows.go')
  assert.doesNotMatch(windows, /browser\.Navigate\(/)
  assert.match(windows, /if err := webview\.Navigate\(uri\); err != nil/)
  assert.match(windows, /completedNavigation\(cfg\.Auth,/)
  const retry = windows.slice(windows.indexOf('case navigationRetry:'), windows.indexOf('case navigationFailed:'))
  assert.match(retry, /showNavigationError/)
  assert.doesNotMatch(retry, /nativeCommand\(|winCall\("PostMessageW"/)
})
