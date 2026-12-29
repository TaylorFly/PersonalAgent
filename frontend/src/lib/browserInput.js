// Each browser input produces a JPEG. Keep one request in flight and combine
// adjacent motion events so a fast wheel or drag cannot queue seconds of frames.
export function browserInput(write) {
  let waiting = true // first frame arrives after connecting
  let finishing = false
  const queue = []
  function flush() {
    if (waiting || !queue.length) return
    waiting = true
    write(queue.shift())
  }
  function send(event) {
    if (finishing) return
    if (event.kind === 'finish') finishing = true
    const last = queue.at(-1)
    if (event.kind === 'frame' && (waiting || queue.length)) return
    if (last?.kind === event.kind && last.origin === event.origin) {
      if (event.kind === 'move') queue.pop()
      if (event.kind === 'scroll') {
        last.y += event.y
        return
      }
    }
    queue.push(event)
    flush()
  }
  function received(origin, handedBack = false) {
    if (handedBack) finishing = false
    waiting = false
    // A redirect invalidates queued events from the previous site.
    while (queue.length && queue[0].origin !== origin && !['finish', 'takeover'].includes(queue[0].kind)) queue.shift()
    flush()
    return !waiting && !finishing
  }
  return { send, received }
}
