<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { Check, Copy, RefreshCw, Search, Server, Wrench } from 'lucide-vue-next'
import { MCPTools } from '../bindings/motion/studio'
import type { MCPToolInfo } from '../bindings/motion/models'

const props = defineProps<{ url: string }>()
const emit = defineEmits<{ refresh: [] }>()
const client = ref('Codex')
const tools = ref<MCPToolInfo[]>([])
const query = ref(''), copied = ref(''), error = ref('')
const loading = ref(false), copyFailed = ref(false)
let timer: ReturnType<typeof setTimeout>
const config = computed(() => client.value === 'Codex'
  ? '[mcp_servers.motion]\nurl = ' + JSON.stringify(props.url)
  : JSON.stringify({ mcpServers: { motion: { type: 'http', url: props.url } } }, null, 2))
const filtered = computed(() => {
  const term = query.value.trim().toLowerCase()
  return tools.value.filter(t => (t.name + ' ' + t.description).toLowerCase().includes(term))
})

async function load() {
  if (loading.value || !props.url) return
  loading.value = true
  error.value = ''
  try { tools.value = await MCPTools() ?? [] }
  catch (e) { tools.value = []; error.value = String(e) }
  finally { loading.value = false }
}
watch(() => props.url, load, { immediate: true })
async function copy(text: string) {
  clearTimeout(timer)
  copyFailed.value = false
  copied.value = ''
  try {
    await navigator.clipboard.writeText(text)
    copied.value = text
    timer = setTimeout(() => { copied.value = '' }, 1800)
  } catch { copyFailed.value = true }
}
onUnmounted(() => clearTimeout(timer))
</script>

<template>
  <div class="mcp">
    <section class="panel">
      <div class="row">
        <Server/><h2>本机服务</h2>
        <span :class="{good:url && !loading && !error}">{{ !url ? '未连接' : loading ? '检测中…' : error ? '连接失败' : '已连接' }}</span>
        <small>Streamable HTTP</small><span class="spacer"></span>
        <button class="quiet" :disabled="loading" @click="url ? load() : emit('refresh')"><RefreshCw :class="{spin:loading}"/>重新检测</button>
      </div>
      <div v-if="url" class="address row">
        <code>{{ url }}</code><span class="spacer"></span>
        <button class="quiet" @click="copy(url)"><Check v-if="copied===url"/><Copy v-else/>{{ copied===url?'已复制':'复制地址' }}</button>
      </div>
      <p v-else>未获取到本机服务地址，请重新检测。</p>
      <p v-if="error" class="error" role="alert">无法读取工具列表。{{ error }}</p>
      <template v-if="url">
        <div class="row">
          <h2>配置模板</h2>
          <div class="clients" role="group" aria-label="客户端">
            <button v-for="name in ['Codex','Claude Code']" :key="name" :aria-pressed="client===name" @click="client=name">{{ name }}</button>
          </div>
          <span class="spacer"></span>
          <button class="primary" @click="copy(config)"><Check v-if="copied===config"/><Copy v-else/>{{ copied===config?'已复制':'复制配置' }}</button>
        </div>
        <pre><code>{{ config }}</code></pre>
        <p v-if="client==='Codex'">将这段 TOML 添加到 Codex 的 <code>config.toml</code>。如已配置 motion，请更新原条目。</p>
        <p v-else>将这段 JSON 保存到项目根目录的 <code>.mcp.json</code>。如已有配置，只需将 motion 条目合并到 mcpServers 中。</p>
      </template>
      <p v-if="copyFailed" class="error" role="alert">无法写入剪贴板，请选中文字手动复制。</p>
    </section>
    <section class="panel">
      <div class="row">
        <Wrench/><h2>工具列表</h2><small>{{ filtered.length }} / {{ tools.length }}</small>
        <span class="spacer"></span>
        <label class="filter"><Search/><input v-model="query" type="search" aria-label="搜索工具名称或描述" placeholder="搜索工具名称或描述"></label>
      </div>
      <p v-if="loading">正在读取工具…</p>
      <p v-else-if="!filtered.length">{{ tools.length ? '没有匹配的工具' : '暂无可用工具' }}</p>
      <dl v-else>
        <div v-for="tool in filtered" :key="tool.name">
          <dt><code>{{ tool.name }}</code></dt>
          <dd>{{ tool.description }}</dd>
        </div>
      </dl>
    </section>
  </div>
</template>

<style scoped>
.mcp { max-width: 1100px; margin: auto; font-size: 13px }
.address, pre, .clients { margin: 0; border-radius: 7px; background: var(--bg); border: 1px solid var(--line) }
.address { padding: 5px 10px 5px 15px; margin-bottom: 5px }
.address code, pre code { font-size: 13px; color: var(--ink) }
pre { white-space: pre-wrap; padding: 12px 15px; user-select: text }
.clients { display: flex; padding: 3px }
.clients button { padding: 5px 10px; color: var(--muted); border: none; background: transparent; border-radius: 4px }
.clients button[aria-pressed=true] { color: var(--orange); background: var(--highlight) }
.filter { display: flex; align-items: center; position: relative }
.filter svg { position: absolute; left: 10px; color: var(--muted) }
.filter input { padding-left: 34px; width: 235px }
dl, dd { margin: 0 }
dl { user-select: text }
dl div { display: grid; grid-template-columns: 220px 1fr; gap: 16px; padding: 13px 0; border-top: 1px solid var(--line) }
dt code { color: var(--mint); font-size: 13px }
dd { color: #c7cad4; line-height: 1.65; overflow-wrap: anywhere }
@media (max-width: 880px) { dl div { grid-template-columns: 1fr; gap: 4px } }
</style>
