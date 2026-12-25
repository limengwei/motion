<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RenderQueue, SetRenderConcurrency } from '../bindings/motion/studio'
import { Layers } from 'lucide-vue-next'
import type { QueueOverview } from '../bindings/motion/models'

const queue = ref<QueueOverview>()
const draft = ref<number | string>('')
const saving = ref(false)
const loadError = ref('')
const message = ref('')
const saveError = ref('')
const valid = computed(() => typeof draft.value === 'number' && Number.isSafeInteger(draft.value) && draft.value > 0)
let timer: ReturnType<typeof setTimeout>
let request = 0
let mounted = false

async function refresh() {
  if (!mounted) return
  clearTimeout(timer)
  const current = ++request
  try {
    const status = await RenderQueue()
    if (current !== request) return
    if (!queue.value) draft.value = status.concurrency
    queue.value = status
    loadError.value = ''
  } catch (error) {
    if (current === request) loadError.value = String(error)
  } finally {
    if (current === request) timer = setTimeout(refresh, 2500)
  }
}

async function save() {
  if (!valid.value || saving.value) return
  saving.value = true
  message.value = saveError.value = ''
  try {
    const limit = Number(draft.value)
    await SetRenderConcurrency(limit)
    await refresh()
    message.value = '已保存并发上限'
  } catch (error) {
    saveError.value = String(error)
  } finally {
    saving.value = false
  }
}

onMounted(() => { mounted = true; void refresh() })
onUnmounted(() => { mounted = false; ++request; clearTimeout(timer) })
</script>

<template>
  <section class="panel" aria-labelledby="queue-heading">
    <h2 id="queue-heading"><Layers/>渲染队列</h2>
    <p v-if="queue">当前占用 {{ queue.occupied }} 个名额，{{ queue.queued }} 个任务等待中。已设上限为 {{ queue.concurrency }}。</p>
    <form @submit.prevent="save">
      <label>最大并发任务数 <input v-model.number="draft" type="number" min="1" step="1" required :disabled="!queue || saving" @input="message = saveError = ''"></label>
      <button class="primary" :disabled="!valid || saving || !queue || draft === queue.concurrency">{{ saving ? '正在保存…' : '保存' }}</button>
    </form>
    <p>桌面和 MCP 共用此设置。调低上限后，已启动的任务会继续完成。</p>
    <p v-if="!valid && queue" class="error">并发任务数必须为正整数。</p>
    <span v-if="message" class="good" role="status">{{ message }}</span>
    <p v-if="loadError || saveError" class="error" role="alert">{{ saveError || loadError }}</p>
  </section>
</template>
<style scoped>
h2 { display: flex; gap: 10px; align-items: center }
h2 svg { color: var(--muted) }
form { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; }
input { width: 6em; margin-left: 6px; }
</style>
