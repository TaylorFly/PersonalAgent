import test from 'node:test'
import assert from 'node:assert/strict'
import { resolveObjectURL } from 'node:buffer'
import { setImmediate } from 'node:timers/promises'
import { api } from '../api.js'
import { browserPreview } from './browserPreview.js'

function setup(t) {
  const frame = { job: '76', epoch: '1' }
  const requests = []
  t.mock.method(api, 'preview', (bot, job, epoch, signal) => new Promise((resolve) => {
    requests.push({ bot, job, epoch, signal, resolve })
  }))
  const images = []
  const preview = browserPreview('12', image => images.push(image))
  t.after(preview.close)
  return { requests, images, preview, frame }
}

test('preview only fetches after opening and releases the image on close', async (t) => {
  const { requests, images, preview, frame } = setup(t)
  assert.equal(requests.length, 0)
  preview.load(frame)
  const [{ bot, job, epoch, resolve }] = requests
  assert.deepEqual([bot, job, epoch], ['12', '76', '1'])
  resolve(new Blob(['first']))
  await setImmediate()
  const url = images.at(-1)
  assert.equal(await resolveObjectURL(url).text(), 'first')
  preview.close()
  assert.equal(images.length, 1)
  assert.equal(resolveObjectURL(url), undefined)
  assert.equal(requests.length, 1)
})

test('stale frames and late responses after close or unmount cannot restore the screen', async (t) => {
  const { requests, images, preview, frame } = setup(t)
  preview.load(frame)
  preview.load(frame)
  assert.ok(requests[0].signal.aborted)
  requests[1].resolve(new Blob(['new']))
  requests[0].resolve(new Blob(['old']))
  await setImmediate()
  const url = images.at(-1)
  assert.equal(await resolveObjectURL(url).text(), 'new')
  preview.load(frame)
  assert.equal(images.at(-1), url)
  preview.close()
  assert.ok(requests[2].signal.aborted)
  requests[2].resolve(new Blob(['late']))
  preview.load(frame)
  preview.close()
  assert.ok(requests[3].signal.aborted)
  requests[3].resolve(new Blob(['other session']))
  await setImmediate()
  assert.equal(images.length, 1)
  assert.equal(resolveObjectURL(url), undefined)
})

test('an expired preview can recover on the next frame', async (t) => {
  const { requests, images, preview, frame } = setup(t)
  preview.load(frame)
  requests[0].resolve(null)
  await setImmediate()
  assert.equal(images.at(-1), '')
  preview.load(frame)
  requests[1].resolve(new Blob(['ready']))
  await setImmediate()
  assert.equal(await resolveObjectURL(images.at(-1)).text(), 'ready')
})
