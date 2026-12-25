// Only the detail player owns a transport. Cards and review frames play locally.
(() => {
  if (!new URLSearchParams(location.search).has('player')) return
  let timeline, duration, lastTick, frame, id
  let position = 0
  let playing = false

  function report(type) {
    parent.postMessage({ type, id, position, duration, playing }, '*')
  }

  function draw() {
    // GSAP seek() normally suppresses onUpdate, which would freeze canvas templates.
    timeline.time(position, false)
    report('motion:time')
  }

  function tick(now) {
    position = (position + Math.max(0, now - lastTick) / 1000) % duration
    lastTick = now
    draw()
    frame = requestAnimationFrame(tick)
  }

  addEventListener('message', event => {
    const message = event.data
    if (!timeline || event.source !== parent || message?.type !== 'motion:control') return
    if (!Number.isFinite(message.position) || typeof message.playing !== 'boolean') return
    cancelAnimationFrame(frame)
    id = message.id
    position = Math.max(0, Math.min(duration, message.position))
    playing = message.playing
    if (playing && position >= duration) position = 0
    draw()
    if (playing) {
      lastTick = performance.now()
      frame = requestAnimationFrame(tick)
    }
  })

  addEventListener('DOMContentLoaded', () => {
    timeline = window.__timelines?.motion
    duration = Number(document.querySelector('[data-composition-id="motion"]')?.dataset.duration)
    if (!timeline || !Number.isFinite(duration) || duration <= 0) {
      report('motion:error')
      return
    }
    timeline.pause().repeat(0)
    report('motion:ready')
  })
})()
