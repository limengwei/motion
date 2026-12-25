<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Dialogs } from '@wailsio/runtime'
import { RefreshCw, FolderOpen, Copy, Play, Settings, FolderSearch, Monitor } from 'lucide-vue-next'
import { AutostartEnabled, SetAutostart, ProbeRender, GetScanRoot, SetScanRoot, Status } from '../bindings/motion/studio'
import type { Task, ScanReport } from '../bindings/motion/models'
import { isActive, stateLabel } from './renderState'
import QueueSettings from './QueueSettings.vue'

const props = defineProps<{ checks: Record<string,string | undefined>; detecting: boolean }>()
const emit = defineEmits<{ refresh: []; reload: [] }>()
const problem = ref(''), copied = ref('')
const scanning = ref(false), probing = ref(false)
const autostart = ref(false), probeTask = ref<Task>(), scanRoot = ref(''), scanReport = ref<ScanReport>()
let pollTimer: ReturnType<typeof setTimeout>
let mounted = true
const installGuide=computed(()=>{
 const absent=(name:string)=>!props.checks[name]
 const guide:{name:string,url:string,command:string,note?:string}[]=[]
 if(absent('node'))guide.push({name:'Node.js',url:'https://nodejs.org/',command:'winget install OpenJS.NodeJS.LTS'})
 if(absent('ffmpeg')||absent('ffprobe'))guide.push({name:'FFmpeg 与 FFprobe',url:'https://ffmpeg.org/download.html',command:'winget install Gyan.FFmpeg'})
 if(absent('HyperFrames'))guide.push({name:'HyperFrames CLI',url:'https://github.com/heygen-com/hyperframes',command:'npm install --global hyperframes@0.10.69'})
 if(absent('Chromium'))guide.push({name:'Chrome',url:'https://www.google.com/chrome/',command:'winget install Google.Chrome',note:'或设置 HYPERFRAMES_BROWSER_PATH 指向已安装的浏览器'})
 return guide
})

async function copyCommand(text: string) {
  try { await navigator.clipboard.writeText(text); copied.value = text }
  catch { problem.value = '复制失败，请手动选择命令' }
}
async function toggleAutostart() {
  try {
    await SetAutostart(!autostart.value)
    autostart.value = !autostart.value
  } catch (e) { problem.value = String(e) }
}
async function changeRoot(clear = false) {
  scanning.value = true
  problem.value = ''
  try {
    const dir = clear ? '' : await Dialogs.OpenFile({Title:'选择素材扫描根目录',CanChooseDirectories:true,CanChooseFiles:false})
    if (!clear && !dir) return
    scanReport.value = await SetScanRoot(dir)
    scanRoot.value = scanReport.value.root
    emit('reload')
  } catch (e) { problem.value = String(e) }
  finally { scanning.value = false }
}
async function probe(id?:string) {
  probing.value = true
  problem.value = ''
  try {
    const job = id ? await Status(id) : await ProbeRender()
    probeTask.value = job
    if (mounted && isActive(job.state)) {
      pollTimer = setTimeout(() => probe(job.id),700)
      return
    }
  } catch (e) { problem.value = String(e) }
  probing.value = false
}
onMounted(() => {
  void AutostartEnabled().then(v => autostart.value = v).catch(e => problem.value = String(e))
  void GetScanRoot().then(v => scanRoot.value = v).catch(e => problem.value = String(e))
})
onUnmounted(() => { mounted = false; clearTimeout(pollTimer) })
</script>
<template>
  <div class="settings">
    <p v-if="problem" class="error" role="alert">{{ problem }}</p>
    <QueueSettings/>
    <section class="panel">
      <h2><Settings/>本机应用</h2>
      <div class="setting">
        <b>开机自启</b>
        <label><input type="checkbox" :checked="autostart" @change="toggleAutostart">随 Windows 启动并常驻托盘</label>
      </div>
    </section>
    <section class="panel">
      <h2><FolderSearch/>素材索引目录</h2>
      <div class="setting">
        <b>扫描根目录</b><code>{{ scanRoot || '未设置' }}</code>
        <button :disabled="scanning" @click="changeRoot()"><FolderOpen/>{{ scanning?'正在处理…':'选择目录' }}</button>
        <button v-if="scanRoot" class="danger" :disabled="scanning" @click="changeRoot(true)">清除</button>
      </div>
      <p v-if="scanReport" role="status">上次扫描共索引 {{ scanReport.indexed }} 款，新增 {{ scanReport.added?.length ?? 0 }}、更新 {{ scanReport.updated?.length ?? 0 }}、移除 {{ scanReport.removed?.length ?? 0 }}、跳过 {{ scanReport.skipped?.length ?? 0 }}。</p>
      <details v-if="scanReport?.skipped?.length"><summary>跳过明细</summary><p v-for="item in scanReport.skipped" :key="item">{{ item }}</p></details>
    </section>
    <section class="panel">
      <div class="heading">
        <h2><Monitor/>运行环境</h2>
        <button :disabled="detecting" @click="emit('refresh')"><RefreshCw :class="{spin:detecting}"/>{{ detecting?'检测中…':'重新检测' }}</button>
        <button :disabled="probing" @click="probe()"><Play/>短片试渲染</button>
      </div>
      <div v-if="probeTask" role="status">
        <b class="state" :class="probeTask.state">试渲染 · {{ stateLabel[probeTask.state] }}</b>
        <p>{{ probeTask.output }}</p><p>{{ probeTask.detail }}</p>
      </div>
      <div v-for="(value,key) in checks" :key="key" class="setting">
        <b>{{ key }}</b><code :class="{error:!value}">{{ value || '未检测到' }}</code>
      </div>
      <template v-if="installGuide.length && Object.keys(checks).length">
        <h3 class="warning">缺少渲染依赖</h3>
        <p>请手动安装所需工具，完成后点击「重新检测」。</p>
        <div v-for="g in installGuide" :key="g.name" class="setting">
          <a :href="g.url" target="_blank" rel="noreferrer">{{ g.name }}</a>
          <code>{{ g.command }}</code>
          <button @click="copyCommand(g.command)"><Copy/>{{ copied===g.command?'已复制':'复制命令' }}</button>
          <small v-if="g.note">{{ g.note }}</small>
        </div>
      </template>
      <p>可用 MOTION_HYPERFRAMES_CLI 和 HYPERFRAMES_BROWSER_PATH 指定自定义程序路径。</p>
    </section>
  </div>
</template>
<style scoped>
.settings { max-width: 1050px; margin-inline: auto }
.settings > .error { margin-bottom: 14px }
h2, label, .setting { display: flex; align-items: center; gap: 10px }
h2 svg { color: var(--muted) }
.setting { border-top: 1px solid var(--line); padding-top: 14px; flex-wrap: wrap; font-size: 13px }
.setting b { min-width: 125px; max-width: 100%; overflow-wrap: anywhere }
.setting code { flex: 1 1 180px }
a { color: var(--orange) }
</style>
