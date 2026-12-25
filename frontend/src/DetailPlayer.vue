<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { Pause, Play, RotateCcw, RefreshCw } from 'lucide-vue-next'

const props = defineProps<{ src: string; name: string; orientation: string; duration: number }>()
const frame = ref<HTMLIFrameElement>()
const url = ref('')
const ready = ref(false)
const error = ref(false)
const playing = ref(true)
const position = ref(0)
const total = ref(props.duration)
const percent = computed(() => 100 * position.value / total.value)
let dragging = false
let commandId = 0
const generation = ref(0)
let timeout: ReturnType<typeof setTimeout>
let reload: ReturnType<typeof setTimeout>

function load() {
  generation.value++
  url.value = props.src
  clearTimeout(timeout)
  timeout = setTimeout(() => { if (!ready.value) error.value = true }, 9000)
}

function retry() {
  error.value = ready.value = false
  url.value = ''
  reload = setTimeout(load, 0)
}

watch(() => props.src, () => {
  clearTimeout(reload)
  clearTimeout(timeout)
  ready.value = error.value = dragging = false
  reload = setTimeout(load, url.value ? 130 : 0)
}, { immediate: true })

function send() {
  if (!ready.value) return
  frame.value?.contentWindow?.postMessage({
    type: 'motion:control', id: ++commandId, position: position.value, playing: playing.value && !dragging
  }, '*')
}

function receive(e: MessageEvent) {
  if (!frame.value || e.source !== frame.value.contentWindow || url.value !== props.src) return
  const message = e.data
  if (message?.type === 'motion:error') {
    error.value = true
    return
  }
  if (message?.type === 'motion:ready' && Number.isFinite(message.duration) && message.duration > 0) {
    clearTimeout(timeout)
    position.value = position.value / total.value * message.duration
    total.value = message.duration
    ready.value = true
    error.value = false
    send()
  }
  if (message?.type !== 'motion:time' || !ready.value || dragging || !Number.isFinite(message.position)) return
  if (message.id !== commandId || message.playing !== playing.value) return
  position.value = Math.min(total.value, Math.max(0, message.position))
}

function toggle() {
  playing.value = !playing.value
  send()
}
function restart() {
  playing.value = true
  position.value = 0
  send()
}
function begin(e: PointerEvent) {
  if (e.button !== 0 || !e.isPrimary) return
  dragging = true
  const slider = e.currentTarget as HTMLInputElement
  slider.setPointerCapture(e.pointerId)
  send()
}
function seek(e: Event) {
  position.value = (e.target as HTMLInputElement).valueAsNumber
  send()
}
function release() {
  if (!dragging) return
  dragging = false
  send()
}
function clock(seconds: number) {
  const ticks = Math.round(seconds * 100)
  const pad = (v: number) => String(v).padStart(2, '0')
  return pad(Math.floor(ticks / 6000)) + ':' + pad(Math.floor(ticks / 100) % 60) + '.' + pad(ticks % 100)
}
onMounted(() => window.addEventListener('message', receive))
onUnmounted(() => {
  window.removeEventListener('message', receive)
  clearTimeout(reload)
  clearTimeout(timeout)
})
</script>

<template>
  <section class="player" aria-label="素材预览">
    <div class="stage">
      <div v-if="error" class="empty" role="alert">
        预览加载失败，请检查素材参数和本机服务
        <button @click="retry"><RefreshCw/>重新加载</button>
      </div>
      <div v-else class="frame canvas" :class="orientation">
        <iframe v-if="url" :key="generation" ref="frame" :title="name" :src="url" sandbox="allow-scripts" tabindex="-1"></iframe>
        <span v-if="!ready" class="loading">正在更新预览…</span>
      </div>
    </div>
    <div class="transport">
      <input type="range" class="seek" min="0" :max="total" step="any" :value="position" :disabled="!ready"
        aria-label="播放进度" :aria-valuetext="clock(position) + ' / ' + clock(total)"
        :style="{ '--progress': percent + '%' }" @pointerdown="begin" @input="seek"
        @pointerup="release" @pointercancel="release" @lostpointercapture="release">
      <div class="row">
        <button :disabled="!ready" @click="toggle"><Pause v-if="playing"/><Play v-else/>{{ playing ? '暂停' : '播放' }}</button>
        <button class="quiet" :disabled="!ready" @click="restart"><RotateCcw/>重播</button>
        <span class="spacer"></span>
        <time>{{ clock(position) }} <span>/ {{ clock(total) }}</span></time>
      </div>
    </div>
  </section>
</template>

<style scoped>
.player { min-width: 0; min-height: 0; display: flex; flex-direction: column; background: #101115 }
.stage { flex: 1; margin: clamp(12px, 2vw, 30px); display: grid; place-items: center; container-type: size }
.canvas { width: min(100cqw, 177.77778cqh); border-radius: 4px; box-shadow: 0 4px 22px #0003 }
.canvas.portrait { width: min(100cqw, 56.25cqh) }
.loading { position: absolute; background: #141519e6; color: var(--ink); padding: 6px 12px; border-radius: 6px }
.transport { background: var(--panel); padding: 8px 20px 15px; border-top: 1px solid var(--line) }
.seek { display: block; appearance: none; margin: 0 0 5px; width: 100%; height: 24px; padding: 0; border: 0; background: transparent; cursor: ew-resize; touch-action: none }
.seek::-webkit-slider-runnable-track { height: 4px; background: linear-gradient(to right, var(--orange) var(--progress), #41434e var(--progress)); border-radius: 4px }
.seek::-webkit-slider-thumb { appearance: none; background: var(--orange); margin-top: -5px; height: 14px; width: 14px; border-radius: 50% }
time { color: var(--ink); font: 13px Consolas, monospace; white-space: nowrap }
time span { color: var(--muted) }
</style>
