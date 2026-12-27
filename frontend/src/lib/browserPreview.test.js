import test from 'node:test'
import assert from 'node:assert/strict'
import { resolveObjectURL } from 'node:buffer'
import { setImmediate } from 'node:timers/promises'
import { effectScope, nextTick, reactive } from 'vue'
import { api } from '../api.js'
import { useBrowserPreview } from './browserPreview.js'

function setup(t) {
  const props = reactive({ botId: '12', frame: { job: '76', epoch: '1', seq: '1' } })
  const requests = []
  t.mock.method(api, 'preview', (bot, job, epoch, signal) => new Promise((resolve) => {
    requests.push({ bot, job, epoch, signal, resolve })
  }))
  const scope = effectScope()
  t.after(() => scope.stop())
  return { props, requests, scope, ...scope.run(() => useBrowserPreview(props)) }
}

test('preview only fetches after opening and releases the image on close', async (t) => {
  const { props, requests, opened, image } = setup(t)
  props.frame = { ...props.frame, seq: '2' }
  await nextTick()
  assert.equal(requests.length, 0)
  opened.value = true
  await nextTick()
  const [{ bot, job, epoch, resolve }] = requests
  assert.deepEqual([bot, job, epoch], ['12', '76', '1'])
  resolve(new Blob(['first']))
  await setImmediate()
  const url = image.value
  assert.equal(await resolveObjectURL(url).text(), 'first')
  opened.value = false
  await nextTick()
  assert.equal(image.value, '')
  assert.equal(resolveObjectURL(url), undefined)
  props.frame = { ...props.frame, seq: '3' }
  await nextTick()
  assert.equal(requests.length, 1)
})

test('stale frames and late responses after close or unmount cannot restore the screen', async (t) => {
  const { props, requests, opened, image, scope } = setup(t)
  opened.value = true
  await nextTick()
  props.frame = { ...props.frame, seq: '2' }
  await nextTick()
  assert.ok(requests[0].signal.aborted)
  requests[1].resolve(new Blob(['new']))
  requests[0].resolve(new Blob(['old']))
  await setImmediate()
  const url = image.value
  assert.equal(await resolveObjectURL(url).text(), 'new')
  props.frame = { ...props.frame, seq: '3' }
  await nextTick()
  assert.equal(image.value, url)
  opened.value = false
  await nextTick()
  assert.ok(requests[2].signal.aborted)
  requests[2].resolve(new Blob(['late']))
  opened.value = true
  await nextTick()
  scope.stop()
  assert.ok(requests[3].signal.aborted)
  requests[3].resolve(new Blob(['other session']))
  await setImmediate()
  assert.equal(image.value, '')
  assert.equal(resolveObjectURL(url), undefined)
})

test('an expired preview can recover on the next frame', async (t) => {
  const { props, requests, opened, image, failed } = setup(t)
  opened.value = true
  await nextTick()
  requests[0].resolve(null)
  await setImmediate()
  assert.equal(failed.value, true)
  props.frame = { ...props.frame, seq: '2' }
  await nextTick()
  requests[1].resolve(new Blob(['ready']))
  await setImmediate()
  assert.equal(failed.value, false)
  assert.equal(await resolveObjectURL(image.value).text(), 'ready')
})
