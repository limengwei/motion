<script setup lang="ts">
import { ref, computed, nextTick, onMounted, onUnmounted, watch } from 'vue'
import {
  Search, Environment, Submit, ExportSource, Status, ToggleFavorite, UpdateTemplateMeta,
  PendingUpdates, RegisterPack, ReviewUpdate
} from '../bindings/motion/studio'
import type { Template, Task, PackReview } from '../bindings/motion/models'
import { Dialogs, Events } from '@wailsio/runtime'
import {
  PanelsTopLeft, History, Settings2, ClipboardCheck, Search as SearchIcon, Star, Plus,
  PanelLeft, ArrowLeft, Grid2x2, CodeXml, Download, RotateCcw, X, Check, SlidersHorizontal,
  FilePenLine, ChevronDown, ChevronRight, CircleAlert, LoaderCircle, ImageOff, FolderOpen
} from 'lucide-vue-next'
import HistoryView from './HistoryView.vue'
import SettingsView from './SettingsView.vue'
import MCPView from './MCPView.vue'
import DetailPlayer from './DetailPlayer.vue'
import PackFields from './PackFields.vue'
import PreviewControls from './PreviewControls.vue'
import { isActive, stateLabel } from './renderState'
import mark from './mark.svg'
import './studio.css'

const items = ref<Template[]>([])
const page = ref('library')
const query = ref(''), category = ref('全部'), favoriteOnly = ref(false)
const orientation = ref('landscape'), background = ref('checker'), zoom = ref(260)
const navCollapsed = ref(false), hovering = ref(''), active = ref<Template>()
const checks = ref<Record<string,string | undefined>>({})
const pending = ref<PackReview[]>([])
const problem = ref(''), loaded = ref(false), reviewing = ref(''), detecting = ref(false)
const list = ref<HTMLElement>(), backButton = ref<HTMLButtonElement>()
const broken = ref(new Set<string>())
// Native lazy loading keeps old iframes alive after scrolling. Only mount visible previews.
const visibleCards = ref(new Set<string>())
const cardObserver = new IntersectionObserver(entries => {
  for (const entry of entries) {
    const id = (entry.target as HTMLElement).dataset.id
    if (!id || !entry.target.isConnected) continue
    if (entry.isIntersecting) visibleCards.value.add(id)
    else visibleCards.value.delete(id)
  }
})
const vCardPreview = {
  mounted(el: HTMLElement) { cardObserver.observe(el) },
  beforeUnmount(el: HTMLElement) {
    cardObserver.unobserve(el)
    const id = el.dataset.id
    if (!id) return
    visibleCards.value.delete(id)
    if (hovering.value === id) hovering.value = ''
  }
}
const endpoint = computed(() => (checks.value.MCP ?? '').replace(/\/mcp$/, ''))
const navItems = computed(() => [
  { id:'library', label:'素材库', icon:PanelsTopLeft },
  { id:'history', label:'生成记录', icon:History },
  { id:'env', label:'运行设置', icon:Settings2 },
  ...(pending.value.length || page.value === 'review' ? [{ id:'review', label:'更新审批', icon:ClipboardCheck }] : [])
])
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  return items.value.filter(x => (category.value === '全部' || category.value === x.category)
    && (!favoriteOnly.value || x.favorite)
    && [x.name,x.category,x.description,x.id,x.catalogId,...(x.tags ?? [])].join(' ').toLowerCase().includes(term))
})
const categories = computed(() => {
  const counts = new Map([['全部', items.value.length]])
  for (const item of items.value) counts.set(item.category, (counts.get(item.category) ?? 0) + 1)
  return [...counts]
})
let loading = false
let refreshTimer: ReturnType<typeof setInterval>
let offHistory: (() => void) | undefined

async function refresh() {
  if (detecting.value) return
  detecting.value = true
  try { checks.value = await Environment() ?? {} } catch (e) { problem.value = String(e) }
  finally { detecting.value = false }
}
async function reloadLibrary() {
  if (loading) return
  loading = true
  try {
    const [visible, updates] = await Promise.all([Search(''), PendingUpdates()])
    items.value = visible ?? []
    pending.value = updates ?? []
    const newer = items.value.find(x => x.id === active.value?.id)
    if (newer && newer.revision !== active.value?.revision) select(newer)
    if (!categories.value.some(([name]) => name === category.value)) category.value = '全部'
  } catch (e) { problem.value = String(e) }
  finally { loading = false; loaded.value = true }
}
async function toggleFav(item: Template) {
  try {
    await ToggleFavorite(item.id)
    const favorite = !item.favorite
    const current = items.value.find(x => x.id === item.id)
    if (current) current.favorite = favorite
    if (active.value?.id === item.id) active.value.favorite = favorite
  } catch (e) { problem.value = String(e) }
}
async function importPack() {
  try {
    const dir = await Dialogs.OpenFile({Title:'选择动效素材包', CanChooseDirectories:true, CanChooseFiles:false})
    if (dir) { await RegisterPack(dir); problem.value = ''; await reloadLibrary() }
  } catch (e) { problem.value = String(e) }
}
async function review(p: PackReview, approve: boolean) {
  reviewing.value = p.id
  try { await ReviewUpdate(p.id, p.pending, approve); problem.value = ''; await reloadLibrary() }
  catch (e) { problem.value = String(e) }
  finally { reviewing.value = '' }
}

function packURL(id: string, revision: string) {
  return endpoint.value + '/preview/' + id + '/' + revision + '/' + orientation.value + '/index.html'
}
function coverURL(item: Template) {
  return endpoint.value + '/stills/' + item.id + '/' + (item.revision || 'builtin') + '/' + orientation.value + '/cover.webp'
}

const drafts = new Map<string, ReturnType<typeof defaults>>()
function defaults(item: Template) {
  return {
    text: item.text, color: item.color, params: {} as Record<string,unknown>, preset: '',
    format: item.transparent ? 'webm' : 'mp4', resolution: '1080p',
    fps: 30 as number | '', duration: item.duration as number | '',
    policy: item.revision ? (item.durationPolicy?.default || (item.durationPolicy?.allowed?.includes('scale') ? 'scale' : '')) : 'scale',
    meta: { name: item.name, description:item.description ?? '', category:item.category, tags:(item.tags ?? []).join('，') }
  }
}
const draft = ref<ReturnType<typeof defaults>>()
const packValid = ref(false), savingMeta = ref(false)
const materialOpen = ref(true), exportOpen = ref(true)
const policyLabels: Record<string,string> = {scale:'等比拉伸',fixed:'固定节奏',loop:'循环填充',hold:'调整停留'}
const policies = computed(() => active.value?.revision ? active.value.durationPolicy?.allowed ?? [] : Object.keys(policyLabels))
const limits = computed(() => active.value?.durationPolicy?.range ?? [0.1,600])
const validDuration = computed(() => {
  const d = draft.value?.duration
  return typeof d === 'number' && Number.isFinite(d) && d >= limits.value[0] && d <= Math.min(600,limits.value[1])
})
const validFPS = computed(() => {
  const fps = draft.value?.fps
  return typeof fps === 'number' && Number.isInteger(fps) && fps >= 1 && fps <= 240
})
const submitting = ref(new Set<string>())
const busy = computed(() => submitting.value.has(resultKey.value))
const canExport = computed(() => !busy.value && validFPS.value && validDuration.value && (!active.value?.revision || packValid.value))
const previewDuration = computed(() => validDuration.value ? Number(draft.value?.duration) : active.value?.duration || 1)
const previewURL = computed(() => {
  const item = active.value, d = draft.value
  if (!item || !d || !endpoint.value) return ''
  const q = new URLSearchParams({player:'1',duration:String(previewDuration.value)})
  if (d.policy) q.set('policy',d.policy)
  if (item.revision) {
    q.set('params',JSON.stringify(d.params))
    if (d.preset) q.set('preset',d.preset)
  } else {
    q.set('text', d.text)
    q.set('color', d.color)
  }
  return packURL(item.id,item.revision || 'builtin') + '?' + q
})

function select(item: Template) {
  if (active.value?.id === item.id && active.value.revision === item.revision) {
    active.value = item
    return
  }
  const key = item.id + '/' + (item.revision || 'builtin')
  const fields = drafts.get(key) ?? defaults(item)
  drafts.set(key,fields)
  draft.value = fields
  packValid.value = false
  active.value = item
  materialOpen.value = exportOpen.value = true
}
async function saveMeta() {
  const item = active.value, meta = draft.value?.meta
  if (!item || !meta) return
  savingMeta.value = true
  try {
    await UpdateTemplateMeta(item.id,meta.name.trim(),meta.description.trim(),meta.category,meta.tags.split(/[,，]/).map(t=>t.trim()).filter(Boolean))
    problem.value = ''
    await reloadLibrary()
  } catch (e) { problem.value = String(e) }
  finally { savingMeta.value = false }
}
function navigate(next: string) {
  hovering.value = problem.value = ''
  page.value = next
  if (next === 'env') void refresh()
}
let returnScroll = 0
let lastOpen: { x: number; y: number; time: number } | undefined
function openDetail(item: Template, event?: MouseEvent) {
  lastOpen = event?.detail ? { x:event.clientX, y:event.clientY, time:performance.now() } : undefined
  returnScroll = list.value?.scrollTop ?? 0
  select(item)
  navigate('detail')
  if (!event?.detail) void nextTick(() => backButton.value?.focus({preventScroll:true}))
}
function guardSecondClick(event: MouseEvent) {
  // A second click on a former card must not trigger the control now underneath it.
  const origin = lastOpen
  lastOpen = undefined
  if (origin && event.detail && performance.now() - origin.time < 450 &&
      Math.hypot(event.clientX - origin.x, event.clientY - origin.y) < 6) {
    event.preventDefault()
    event.stopPropagation()
  }
}
async function goBack() {
  navigate('library')
  await nextTick()
  if (!list.value) return
  list.value.scrollTop = returnScroll
  const selected = list.value.querySelector<HTMLButtonElement>('.selected .open-card')
  selected?.focus({preventScroll:true})
}
function resetFilters() {
  category.value = '全部'
  favoriteOnly.value = false
  query.value = ''
}
watch([query,category,favoriteOnly], () => { if (list.value) list.value.scrollTop = 0 })
watch([validDuration,validFPS], ([durationOK,fpsOK]) => {
  if (!durationOK || !fpsOK) exportOpen.value = true
})

type Result = { task?: Task; output?: string; error?: string }
const results = ref<Record<string,Result>>({})
const resultKey = computed(() => active.value?.id + '/' + (active.value?.revision || 'builtin'))
const result = computed(() => results.value[resultKey.value])
let pollTimer: ReturnType<typeof setTimeout>
let polling = false
let disposed = false
async function poll() {
  if (polling) return
  polling = true
  clearTimeout(pollTimer)
  try {
    for (const entry of Object.values(results.value)) {
      const job = entry.task
      if (!job || !isActive(job.state)) continue
      try { entry.task = await Status(job.id) }
      catch (e) { entry.error = String(e); entry.task = undefined }
    }
  } finally {
    polling = false
    if (!disposed && Object.values(results.value).some(r => r.task && isActive(r.task.state))) pollTimer = setTimeout(poll,700)
  }
}
function forget(id:string) {
  for (const [key,entry] of Object.entries(results.value)) if (entry.task?.id === id) delete results.value[key]
}
async function run(action:'source'|'render') {
  const item = active.value, d = draft.value
  if (!item || !d || !canExport.value) return
  const key = resultKey.value
  submitting.value.add(key)
  const params = { id:item.id, orientation:orientation.value, format:d.format, resolution:d.resolution,
    fps:Number(d.fps), duration:Number(d.duration), durationPolicy:d.policy || undefined,
    ...(item.revision ? {params:d.params,preset:d.preset} : {text:d.text,color:d.color}) }
  try {
    if (action === 'source') results.value[key] = {output:await ExportSource(params)}
    else { results.value[key] = {task:await Submit(params)}; void poll() }
  } catch (e) { results.value[key] = {error:String(e)} }
  finally { submitting.value.delete(key) }
}

onMounted(() => {
  void refresh()
  void reloadLibrary()
  refreshTimer = setInterval(() => { if (!document.hidden) void reloadLibrary() },4000)
  window.addEventListener('focus',reloadLibrary)
  offHistory = Events.On('openHistory',() => navigate('history'))
})
onUnmounted(() => {
  disposed = true
  cardObserver.disconnect()
  clearTimeout(pollTimer)
  clearInterval(refreshTimer)
  window.removeEventListener('focus',reloadLibrary)
  offHistory?.()
})
</script>
<template>
  <div class="shell" :class="'preview-' + background">
    <aside v-if="page !== 'detail' && !navCollapsed" id="navigation">
      <div class="brand"><img :src="mark" alt="">Motion</div>
      <nav>
        <button v-for="n in navItems" :key="n.id" :class="{chosen:page===n.id}" :aria-current="page===n.id ? 'page' : undefined" @click="navigate(n.id)">
          <component :is="n.icon"/>{{ n.label }}
          <span v-if="n.id==='review'" class="badge">{{ pending.length }}</span>
        </button>
      </nav>
      <div class="caption">动效分类</div>
      <div class="categories">
        <button v-for="[name,count] in categories" :key="name" :class="{current:category===name && page==='library'}" @click="category=name; navigate('library')">
          <span>{{ name }}</span><small>{{ count }}</small>
        </button>
      </div>
      <footer>
        <button :class="{chosen:page==='mcp'}" :aria-current="page==='mcp'?'page':undefined" title="查看 MCP 服务详情" @click="navigate('mcp')">
          <i :class="{online:endpoint}"></i>{{ endpoint ? '本机 MCP 已启动' : 'MCP 未连接' }}<ChevronRight/>
        </button>
      </footer>
    </aside>

    <main v-if="page !== 'detail'" class="browser">
      <header class="topbar">
        <button class="icon" aria-controls="navigation" :aria-expanded="!navCollapsed" :aria-label="navCollapsed?'展开导航':'收起导航'" @click="navCollapsed=!navCollapsed"><PanelLeft/></button>
        <template v-if="page==='library'">
          <h1>动效素材库</h1>
          <label class="search">
            <SearchIcon/><input v-model="query" type="search" placeholder="搜索动效、分类或标签" aria-label="搜索动效、分类或标签">
          </label>
          <button class="primary" @click="importPack"><Plus/>导入素材包</button>
        </template>
        <h1 v-else>{{ page==='mcp' ? 'MCP 服务详情' : navItems.find(n=>n.id===page)?.label }}</h1>
      </header>

      <template v-if="page==='library'">
        <div class="toolbar">
          <b>{{ category }}</b><span class="count">{{ filtered.length }}</span>
          <button class="favorite-filter" :aria-pressed="favoriteOnly" @click="favoriteOnly=!favoriteOnly">
            <Star :fill="favoriteOnly?'currentColor':'none'"/>只看收藏
          </button>
          <span class="spacer"></span>
          <PreviewControls v-model:orientation="orientation" v-model:background="background"/>
          <label class="zoom"><Grid2x2/><input v-model.number="zoom" type="range" min="190" max="360" aria-label="卡片缩放"></label>
        </div>
        <div ref="list" class="results">
          <div v-if="filtered.length" class="grid" :style="{ '--size': zoom+'px' }">
            <article v-for="item in filtered" :key="item.id" class="tile" :class="{selected:item.id===active?.id}"
              @mouseenter="hovering=item.id" @mouseleave="hovering=''">
              <button class="open-card" @click="openDetail(item,$event)" :aria-label="'查看详情 · '+item.name">
                <span v-card-preview class="frame" :class="orientation" :data-id="item.id">
                  <span v-if="!endpoint" class="placeholder"><ImageOff/>暂无预览</span>
                  <template v-else-if="visibleCards.has(item.id)">
                    <img v-if="hovering!==item.id && item.previews?.[orientation]?.cover && !broken.has(coverURL(item))"
                      :key="coverURL(item)" :src="coverURL(item)" alt="" @error="broken.add(coverURL(item))">
                    <iframe v-else sandbox="allow-scripts" tabindex="-1" :title="item.name"
                      :src="packURL(item.id,item.revision || 'builtin') + (hovering===item.id ? '?play=1' : '?poster=1')"></iframe>
                  </template>
                  <time>{{ item.duration }} s</time>
                </span>
                <span class="tile-info"><b :title="item.name">{{ item.name }}</b><small>{{ item.category }}<template v-if="item.catalogId"> · {{ item.catalogId }}</template></small></span>
              </button>
              <button class="icon star" :aria-pressed="!!item.favorite" :aria-label="(item.favorite?'取消收藏':'收藏')+' · '+item.name" @click="toggleFav(item)">
                <Star :fill="item.favorite?'currentColor':'none'"/>
              </button>
            </article>
          </div>
          <div v-else class="empty">
            <LoaderCircle v-if="!loaded" class="spin"/><SearchIcon v-else/>
            <h2>{{ !loaded?'正在读取素材…':items.length?'没有匹配的动效':'素材库为空' }}</h2>
            <button v-if="items.length" @click="resetFilters">清除筛选</button>
            <button v-else-if="loaded" @click="importPack"><FolderOpen/>导入素材包</button>
          </div>
        </div>
      </template>

      <div v-else :key="page" class="page-content">
        <HistoryView v-if="page==='history'" :templates="items" @removed="forget"/>
        <MCPView v-else-if="page==='mcp'" :url="checks.MCP || ''" @refresh="refresh"/>
        <SettingsView v-else-if="page==='env'" :checks="checks" :detecting="detecting" @refresh="refresh" @reload="reloadLibrary"/>
        <section v-else class="reviews">
          <div v-if="!pending.length" class="empty"><ClipboardCheck/>没有待审批的更新</div>
          <section v-for="p in pending" :key="p.pending" class="panel">
            <div class="row"><h2>{{ p.name }}</h2><small>{{ p.id }}</small></div>
            <div class="comparison">
              <figure v-for="version in [{label:'当前版本',rev:p.active},{label:'待审版本',rev:p.pending}]" :key="version.rev">
                <figcaption>{{ version.label }} <code>{{ version.rev.slice(0,8) }}</code></figcaption>
                <div class="frame" :class="orientation">
                  <iframe v-if="endpoint" sandbox="allow-scripts" :title="version.label" :src="packURL(p.id,version.rev)+'?play=1'"></iframe>
                </div>
              </figure>
            </div>
            <code>{{ p.directory }}</code>
            <div class="row end">
              <button class="danger" :disabled="!!reviewing" @click="review(p,false)"><X/>拒绝</button>
              <button class="primary" :disabled="!!reviewing" @click="review(p,true)"><Check/>批准使用此版本</button>
            </div>
          </section>
        </section>
      </div>
    </main>
    <main v-else-if="active && draft" class="workspace" @click.capture="guardSecondClick">
      <header class="topbar">
        <button ref="backButton" class="back" @click="goBack"><ArrowLeft/>素材库</button>
        <h1 :title="active.name">{{ active.name }}</h1>
        <button class="icon star" :aria-pressed="!!active.favorite" :aria-label="active.favorite?'取消收藏':'收藏'" @click="toggleFav(active)">
          <Star :fill="active.favorite?'currentColor':'none'"/>
        </button>
        <span class="spacer"></span>
        <PreviewControls v-model:orientation="orientation" v-model:background="background"/>
      </header>
      <DetailPlayer v-if="previewURL" :key="resultKey" :name="active.name" :src="previewURL" :orientation="orientation" :duration="previewDuration"/>
      <div v-else-if="detecting" class="empty"><LoaderCircle class="spin"/>正在连接预览服务…</div>
      <div v-else class="empty"><ImageOff/>无法连接预览服务<button @click="refresh">重新检测</button></div>
      <section class="inspector" :key="resultKey">
        <div class="config">
          <div class="group">
            <button class="fold" aria-controls="material" :aria-expanded="materialOpen" @click="materialOpen=!materialOpen">
              <SlidersHorizontal/>素材参数<ChevronDown class="chevron"/>
            </button>
            <button v-if="!active.revision" class="quiet reset" @click="draft.text=active.text;draft.color=active.color"><RotateCcw/>重置</button>
          </div>
          <div v-show="materialOpen" id="material" class="fields">
            <p v-if="active.description">{{ active.description }}</p>
            <PackFields v-if="active.revision" :id="active.id" :revision="active.revision" :values="draft.params" :preset="draft.preset"
              @preset="draft.preset=$event" @edit="draft.params=$event" @valid="packValid=$event; if (!$event) materialOpen=true"/>
            <template v-else>
              <label v-if="active.text">文案<input v-model="draft.text"></label>
              <label>主题色<span class="color-field"><input v-model="draft.color" type="color"><code>{{ draft.color.toUpperCase() }}</code></span></label>
            </template>
            <details v-if="active.revision" class="meta-edit">
              <summary><FilePenLine/>编辑素材信息</summary>
              <div class="fields">
                <label>名称<input v-model="draft.meta.name"></label>
                <label>描述<textarea v-model="draft.meta.description" rows="3"></textarea></label>
                <label>分类<select v-model="draft.meta.category"><option v-for="c in ['文字','数据','标注','转场','背景','UI','包装','图形','商品','服装','知识']" :key="c" :value="c">{{ c }}</option></select></label>
                <label>标签（逗号分隔）<input v-model="draft.meta.tags"></label>
                <small>保存后生成新版本，原版本保留为历史。</small>
                <button :disabled="savingMeta || !draft.meta.name.trim()" @click="saveMeta">{{ savingMeta?'正在保存…':'保存信息' }}</button>
              </div>
            </details>
          </div>
          <div class="group">
            <button class="fold" aria-controls="export" :aria-expanded="exportOpen" @click="exportOpen=!exportOpen">
              <Download/>导出设置<ChevronDown class="chevron"/>
            </button>
          </div>
          <div id="export" v-show="exportOpen" class="fields">
            <div class="pair">
              <label>时长（秒）<input type="number" v-model.number="draft.duration" :min="limits[0]" :max="limits[1]" step="any" :aria-invalid="!validDuration"></label>
              <label v-if="policies.length">时长策略<select v-model="draft.policy">
                <option v-if="!policies.includes('scale') && !active.durationPolicy?.default" value="">等比拉伸</option>
                <option v-for="value in policies" :key="value" :value="value">{{ policyLabels[value] || value }}</option>
              </select></label>
            </div>
            <p class="error" v-if="!validDuration">时长须在 {{ limits[0] }} 至 {{ limits[1] }} 秒之间。</p>
            <label>导出格式<select v-model="draft.format"><option v-for="f in ['webm','mov','mp4']" :key="f" :value="f">{{ f.toUpperCase() }}</option></select></label>
            <div class="pair">
              <label>分辨率<select v-model="draft.resolution"><option value="1080p">1080p</option><option value="4k">4K</option></select></label>
              <label>帧率（fps）<input type="number" v-model.number="draft.fps" min="1" max="240" step="1" list="export-rates" :aria-invalid="!validFPS"></label>
            </div>
            <datalist id="export-rates"><option v-for="rate in [24,25,30,50,60]" :key="rate" :value="rate"/></datalist>
            <p v-if="!validFPS" class="error">帧率须为 1 至 240 的整数。</p>
          </div>
        </div>
        <div class="export-footer">
          <div v-if="result" class="result" role="status">
            <p class="error" v-if="result.error">{{ result.error }}</p>
            <template v-if="result.task">
              <b class="state" :class="result.task.state">{{ stateLabel[result.task.state] || result.task.state }}</b>
              <code v-if="result.task.output">{{ result.task.output }}</code>
              <p v-if="result.task.detail" :class="{warning:result.task.output}">{{ result.task.detail }}</p>
            </template>
            <template v-if="result.output"><b class="good">源码已保存</b><code>{{ result.output }}</code></template>
          </div>
          <div class="row">
            <button :disabled="!canExport" @click="run('source')"><CodeXml/>获取源码</button>
            <button class="primary" :disabled="!canExport" @click="run('render')"><LoaderCircle v-if="busy" class="spin"/><Download v-else/>渲染导出</button>
          </div>
        </div>
      </section>
    </main>
    <div v-if="problem" role="alert" class="notice"><CircleAlert/><span>{{ problem }}</span><button class="icon" aria-label="关闭提示" @click="problem=''"><X/></button></div>
  </div>
</template>
