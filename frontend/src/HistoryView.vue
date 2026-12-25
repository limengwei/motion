<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { CancelTask, DeleteHistory, History, OpenOutputFolder, RetryTask } from '../bindings/motion/studio'
import type { HistoryEntry, Template } from '../bindings/motion/models'
import { isActive, stateLabel } from './renderState'

const props = defineProps<{ templates: Template[] }>()
const emit = defineEmits<{ removed: [id: string] }>()
const names = computed(() => new Map(props.templates.map(item => [item.id, item.name])))
const rows = ref<HistoryEntry[]>([])
const cursors = ref([0])
const hasMore = ref(false)
const loaded = ref(false)
const fetching = ref(false)
const busy = ref(false)
const problem = ref('')
const loadError = ref('')
const selected = ref<HistoryEntry>()
const recycle = ref(false)
const dialog = ref<HTMLDialogElement>()
const dates = new Intl.DateTimeFormat('zh-CN', { dateStyle: 'short', timeStyle: 'medium' })
let serial = 0
let mounted = false
let timer: ReturnType<typeof setTimeout>

async function refresh() {
  if (!mounted) return
  clearTimeout(timer)
  fetching.value = true
  const request = ++serial
  const before = cursors.value[cursors.value.length - 1]
  try {
    const page = await History(before)
    if (request !== serial) return
    rows.value = page.entries ?? []
    hasMore.value = page.hasMore
    loadError.value = ''
    loaded.value = true
    if (!rows.value.length && before) {
      cursors.value.pop()
      await refresh()
    }
  } catch (error) {
    if (request === serial) loadError.value = String(error)
  } finally {
    if (request === serial) {
      fetching.value = false
      timer = setTimeout(refresh, 2500)
    }
  }
}

function changePage(next: boolean) {
  if (next) cursors.value.push(rows.value[rows.value.length - 1].cursor)
  else cursors.value.pop()
  void refresh()
}

async function act(action: () => Promise<unknown>) {
  busy.value = true
  problem.value = ''
  try {
    await action()
    await refresh()
  } catch (error) {
    problem.value = String(error)
  } finally {
    busy.value = false
  }
}

async function askDelete(row: HistoryEntry) {
  selected.value = row
  recycle.value = false
  problem.value = ''
  await nextTick()
  dialog.value?.showModal()
}

function confirmDelete() {
  const row = selected.value
  if (!row) return
  void act(async () => {
    await DeleteHistory(row.id, recycle.value)
    emit('removed', row.id)
    dialog.value?.close()
  })
}

onMounted(() => { mounted = true; void refresh() })
onUnmounted(() => { mounted = false; ++serial; clearTimeout(timer) })
</script>

<template>
  <div class="heading"><h1>生成记录</h1><button @click="refresh">刷新</button></div>
  <p v-if="loadError" role="alert" class="error">{{ loadError }}</p>
  <p v-if="problem && !selected" role="alert" class="error">{{ problem }}</p>
  <p v-if="!loaded && !loadError">正在读取任务…</p>
  <p v-else-if="loaded && !rows.length">还没有生成记录。桌面端和 MCP 提交的渲染任务会显示在这里。</p>
  <ul v-else class="records">
    <li v-for="row in rows" :key="row.id">
      <div class="summary">
        <strong>{{ names.get(row.templateId) ?? row.templateId }}</strong>
        <span :class="['state', row.state]">{{ stateLabel[row.state] ?? row.state }}</span>
      </div>
      <div class="meta">
        {{ row.origin === 'desktop' ? '桌面端' : row.origin === 'mcp' ? 'MCP' : row.origin === 'preview' ? '预览' : '来源未知' }}
        · {{ row.createdAt ? dates.format(new Date(row.createdAt)) : '提交时间未知' }}
      </div>
      <div v-if="row.output && row.state === 'completed'" class="path">{{ row.output }}</div>
      <p v-if="row.detail">{{ row.detail }}</p>
      <div class="actions">
        <button v-if="row.output && row.state === 'completed'" :disabled="busy" @click="act(() => OpenOutputFolder(row.id))">打开所在目录</button>
        <button v-if="['queued', 'running'].includes(row.state)" :disabled="busy" @click="act(() => CancelTask(row.id))">取消任务</button>
        <button v-if="row.state === 'failed'" :disabled="busy" @click="act(() => RetryTask(row.id))">重试</button>
        <button v-if="!isActive(row.state)" :disabled="busy" @click="askDelete(row)">删除记录</button>
      </div>
    </li>
  </ul>
  <div v-if="hasMore || cursors.length > 1" class="pages">
    <button :disabled="fetching || cursors.length === 1" @click="changePage(false)">上一页</button>
    <span>第 {{ cursors.length }} 页</span>
    <button :disabled="fetching || !hasMore" @click="changePage(true)">下一页</button>
  </div>
  <dialog ref="dialog" aria-labelledby="delete-title" @cancel="busy && $event.preventDefault()" @close="selected=undefined; problem=''">
    <form v-if="selected" @submit.prevent="confirmDelete">
      <h2 id="delete-title">删除生成记录？</h2>
      <p>{{ names.get(selected.templateId) ?? selected.templateId }}</p>
      <template v-if="selected.output">
        <div class="path">{{ selected.output }}</div>
        <label><input v-model="recycle" type="checkbox" :disabled="busy">同时将成品移入回收站</label>
        <p v-if="recycle">引用此文件的剪辑工程可能需要重新关联素材。</p>
      </template>
      <p v-if="problem" class="error" role="alert">{{ problem }}</p>
      <div class="actions">
        <button type="button" autofocus :disabled="busy" @click="dialog?.close()">取消</button>
        <button type="submit" :disabled="busy">{{ recycle ? '删除记录并回收成品' : '仅删除记录' }}</button>
      </div>
    </form>
  </dialog>
</template>

<style scoped>
.records { list-style: none; padding: 0; margin: 0; }
.records li { padding: 18px 0; border-top: 1px solid #343a42; }
.summary, .actions, .pages { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.summary { justify-content: space-between; }
.summary strong { font-size: 16px; }
.meta, .state, .pages { color: #aab7c0; font-size: 13px; }
.meta, .path, .actions { margin-top: 8px; }
.path { overflow-wrap: anywhere; color: #c7d1d7; font-family: monospace; }
.state.completed { color: #86e6ce; }
.state.failed { color: #ffc3bd; }
.pages { justify-content: flex-end; }
dialog { max-width: min(480px, 90vw); background: #22282e; color: #e9edf0; border: 1px solid #465058; border-radius: 12px; padding: 24px; }
dialog::backdrop { background: #0009; }
dialog label { display: flex; gap: 6px; margin: 20px 0; }
dialog .actions { justify-content: flex-end; }
</style>
