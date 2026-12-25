<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { CancelTask, DeleteHistory, History, OpenOutputFolder, RetryTask } from '../bindings/motion/studio'
import type { HistoryEntry, Template } from '../bindings/motion/models'
import { RefreshCw, FolderOpen, RotateCcw, Trash2, History as HistoryIcon } from 'lucide-vue-next'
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
  <div class="heading"><h2>渲染任务</h2><button :disabled="fetching" @click="refresh"><RefreshCw/>刷新</button></div>
  <p v-if="loadError" role="alert" class="error">{{ loadError }}</p>
  <p v-if="problem && !selected" role="alert" class="error">{{ problem }}</p>
  <p v-if="!loaded && !loadError">正在读取任务…</p>
  <div v-else-if="loaded && !rows.length" class="empty"><HistoryIcon/><h2>还没有生成记录</h2><p>桌面端和 MCP 提交的渲染任务会显示在这里。</p></div>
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
        <button v-if="row.output && row.state === 'completed'" :disabled="busy" @click="act(() => OpenOutputFolder(row.id))"><FolderOpen/>打开所在目录</button>
        <button v-if="['queued', 'running'].includes(row.state)" :disabled="busy" @click="act(() => CancelTask(row.id))">取消任务</button>
        <button v-if="row.state === 'failed'" :disabled="busy" @click="act(() => RetryTask(row.id))"><RotateCcw/>重试</button>
        <button v-if="!isActive(row.state)" :disabled="busy" class="danger" @click="askDelete(row)"><Trash2/>删除记录</button>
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
        <button type="submit" class="danger" :disabled="busy">{{ recycle ? '删除记录并回收成品' : '仅删除记录' }}</button>
      </div>
    </form>
  </dialog>
</template>

<style scoped>
.heading { margin-bottom: 16px }
.records { list-style: none; padding: 0; margin: 0 0 18px; border: 1px solid var(--line); background: var(--panel); border-radius: 10px }
.records li { padding: 18px 20px; display: grid; gap: 7px }
.records li + li { border-top: 1px solid var(--line) }
.summary, .actions, .pages { display: flex; align-items: center; gap: 10px; flex-wrap: wrap }
.summary { justify-content: space-between }
.summary strong { font-size: 15px; overflow-wrap: anywhere }
.meta, .pages, .state.cancelled { color: var(--muted); font-size: 13px }
.actions { margin-top: 6px }
.state { display: inline-flex; align-items: center; gap: 7px; font-size: 13px }
.state::before { content: ""; background: currentColor; border-radius: 50%; width: 6px; height: 6px }
.pages, dialog .actions { justify-content: flex-end }
dialog { width: min(460px,90vw); background: var(--panel); border: 1px solid var(--line); color: var(--ink); border-radius: 12px; padding: 24px }
dialog::backdrop { background: #06070aa6 }
dialog label { display: flex; gap: 8px; align-items: center }
dialog form { display: grid; gap: 13px; grid-template-columns: minmax(0,1fr) }
</style>
