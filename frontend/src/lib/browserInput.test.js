import test from 'node:test'
import assert from 'node:assert/strict'
import { browserInput } from './browserInput.js'

test('coalesces motion and wheel bursts, keeps drag order and delivers finish once', () => {
  const sent = []
  const input = browserInput(event => sent.push(event))
  input.received('a')
  const send = (kind, y) => input.send({ kind, origin: 'a', y })
  send('down', 0)
  for (let i = 0; i < 300; i++) send('move', i)
  send('up', 300)
  send('scroll', 70)
  send('scroll', -10)
  send('finish')
  send('finish')
  send('frame')
  assert.equal(sent.length, 1)
  for (let i = 0; i < 4; i++) assert.equal(input.received('a'), false)
  assert.deepEqual(sent.map(e => [e.kind, e.y]), [['down', 0], ['move', 299], ['up', 300], ['scroll', 60], ['finish', undefined]])
})

test('drops queued inputs after site changes and ignores overlapping frame polls', () => {
  const sent = []
  const input = browserInput(event => sent.push(event))
  input.received('a')
  for (const kind of ['frame', 'frame', 'text', 'key']) input.send({ kind, origin: 'a' })
  assert.equal(input.received('b'), true)
  assert.deepEqual(sent, [{ kind: 'frame', origin: 'a' }])
})

test('handoff resumes frame polling and keeps takeover across a redirect', () => {
  const sent = []
  const input = browserInput(event => sent.push(event.kind))
  input.received('a')
  input.send({ kind: 'finish', origin: 'a' })
  input.received('a', true)
  input.send({ kind: 'frame', origin: 'a' })
  input.send({ kind: 'takeover', origin: 'a' })
  input.received('b')
  input.received('b')
  input.send({ kind: 'down', origin: 'b' })
  assert.deepEqual(sent, ['finish', 'frame', 'takeover', 'down'])
})
