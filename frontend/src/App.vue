<script setup lang="ts">
import {ref,computed,onMounted,onUnmounted} from 'vue'
import {Search,Environment,Submit,ExportSource,Status,ToggleFavorite,AutostartEnabled,SetAutostart,ProbeRender,GetScanRoot,SetScanRoot,UpdateTemplateMeta} from '../bindings/motion/studio'
import type {ScanReport,Template,Task} from '../bindings/motion/models'
import HistoryView from './HistoryView.vue'
import {isActive,stateLabel} from './renderState'
import PackFields from './PackFields.vue'
import QueueSettings from './QueueSettings.vue'
import PreviewControls from './PreviewControls.vue'
import { Dialogs,Events } from '@wailsio/runtime'
import { PendingUpdates, RegisterPack, ReviewUpdate } from '../bindings/motion/studio'
import type { PackReview } from '../bindings/motion/models'
import './studio.css'
const items=ref<Template[]>([]), query=ref(''), category=ref('全部'), orientation=ref('landscape')
const active=ref<Template>(), text=ref(''), color=ref('#68f1d0'), format=ref('webm')
const output=ref(''), problem=ref(''), checks=ref<Record<string,string|undefined>>({}), page=ref('library')
const background = ref('checker'), navCollapsed = ref(false)
const resolution = ref('1080p'), fps = ref<number | ''>(30)
const validFPS = computed(() => typeof fps.value === 'number' && Number.isInteger(fps.value) && fps.value >= 1 && fps.value <= 240)
const duration = ref<number | ''>(''), policy = ref('')
const durationRange = computed<[number, number] | null>(() => {
  const r = active.value?.durationPolicy?.range
  return r && r.length === 2 ? [r[0], r[1]] : null
})
const validDuration = computed(() => {
  if (duration.value === '') return true
  if (typeof duration.value !== 'number' || duration.value <= 0 || duration.value > 600) return false
  const r = durationRange.value
  return !r || (duration.value >= r[0] && duration.value <= r[1])
})
const policyLabels: Record<string, string> = { scale: '等比', fixed: '固定节奏', loop: '循环填充', hold: '调整停留' }
const policyOptions = computed(() => {
  const a = active.value
  if (!a) return [] as { value: string, label: string }[]
  if (!a.revision) return [{ value: '', label: '等比（默认）' }, { value: 'fixed', label: '固定节奏' }, { value: 'loop', label: '循环填充' }, { value: 'hold', label: '调整停留' }]
  const allowed = a.durationPolicy?.allowed ?? []
  if (!allowed.length) return []
  const fallback = a.durationPolicy?.default || 'scale'
  return [{ value: '', label: policyLabels[fallback] ?? fallback + '（默认）', }, ...allowed.map(p => ({ value: p, label: policyLabels[p] ?? p }))]
})
const hovering=ref(''), zoom=ref(260), task=ref<Task>(), busy=ref(false), favoriteOnly=ref(false)
const filtered=computed(()=>items.value.filter(x=>(category.value==='全部'||category.value===x.category)&&(!favoriteOnly.value||x.favorite)&&[x.name,x.category,x.description,x.id,x.catalogId,...(x.tags??[])].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
const categories=computed(()=>['全部',...new Set(items.value.map(x=>x.category))])
const pending=ref<PackReview[]>([]), packParams=ref<Record<string,unknown>>({}), packValid=ref(false)
const packDrafts=new Map<string,Record<string,unknown>>()
const packPreset=ref(''), presetDrafts=new Map<string,string>()
let refreshTimer:ReturnType<typeof setInterval>
let loading=false
async function toggleFav(item:Template){
 try{
  await ToggleFavorite(item.id)
  item.favorite=!item.favorite
  if(active.value?.id===item.id)active.value={...active.value,favorite:item.favorite}
 }catch(e){problem.value=String(e)}
}
const metaDrafts=new Map<string,{name:string,description:string,category:string,tags:string}>()
const meta=ref({name:'',description:'',category:'',tags:''})
function syncMeta(item:Template){meta.value=metaDrafts.get(item.revision??'')??{name:item.name,description:item.description??'',category:item.category,tags:(item.tags??[]).join('，')}}
async function saveMeta(){
 if(!active.value)return
 try{
  await UpdateTemplateMeta(active.value.id,meta.value.name.trim(),meta.value.description.trim(),meta.value.category,meta.value.tags.split(/[,，]/).map(t=>t.trim()).filter(Boolean))
  problem.value='';await reloadLibrary()
  const fresh=items.value.find(x=>x.id===active.value!.id)
  if(fresh){select(fresh);metaDrafts.delete(fresh.revision??'');syncMeta(fresh)}
 }catch(e){problem.value=String(e)}
}
async function reloadLibrary(){
 if(loading)return
 loading=true
 try{
  const [visible,updates]=await Promise.all([Search(''),PendingUpdates()])
  items.value=visible??[];pending.value=updates??[]
  const newer=items.value.find(x=>x.id===active.value?.id)
  if(newer && newer.revision!==active.value?.revision)select(newer)
 }catch(e){problem.value=String(e)}finally{loading=false}
}
async function importPack(){
 try{
  const dir=await Dialogs.OpenFile({Title:'选择动效素材包',CanChooseDirectories:true,CanChooseFiles:false})
  if(dir){await RegisterPack(dir);await reloadLibrary();problem.value=''}
 }catch(e){problem.value=String(e)}
}
async function review(p:PackReview,approve:boolean){
 try{await ReviewUpdate(p.id,p.pending,approve);problem.value='';await reloadLibrary()}catch(e){problem.value=String(e)}
}
function editPack(v:Record<string,unknown>){packParams.value=v;if(active.value?.revision)packDrafts.set(active.value.revision,v)}
function selectPreset(name:string){packPreset.value=name;if(active.value?.revision)presetDrafts.set(active.value.revision,name)}
const drafts=new Map<string,{text:string,color:string}>()
function select(item:Template){
 if(active.value?.id===item.id && active.value.revision===item.revision)return
 if(active.value) drafts.set(active.value.id,{text:text.value,color:color.value})
 packParams.value=packDrafts.get(item.revision??'')??{};packValid.value=false
 packPreset.value=presetDrafts.get(item.revision??'')??''
 format.value=item.transparent?'webm':'mp4'
 duration.value='';policy.value=''
 active.value=item;text.value=drafts.get(item.id)?.text??item.text;color.value=drafts.get(item.id)?.color??item.color;output.value=''
 syncMeta(item)
}
function openDetail(item:Template){
 select(item)
 page.value='detail'
}
function closePanel(){
 if(active.value) drafts.set(active.value.id,{text:text.value,color:color.value})
 active.value=undefined
 page.value='library'
}
function packURL(id:string,revision:string){return (checks.value.MCP??'').replace(/\/mcp$/,'')+'/preview/'+id+'/'+revision+'/'+orientation.value+'/index.html'}
function coverURL(item:Template){
 return (checks.value.MCP??'').replace(/\/mcp$/,'')+'/stills/'+item.id+'/'+(item.revision||'builtin')+'/'+orientation.value+'/cover.webp'
}
function preview(item:Template,play:boolean,editing=false){
 const q=new URLSearchParams(play?{play:'1'}:{poster:'1'})
 if(item.revision){
  if(editing){q.set('params',JSON.stringify(packParams.value));if(packPreset.value)q.set('preset',packPreset.value)}
  return packURL(item.id,item.revision)+'?'+q
 }
 if(editing){q.set('text',text.value);q.set('color',color.value)}
 return (checks.value.MCP??'').replace(/\/mcp$/,'')+'/preview/'+item.id+'/builtin/'+orientation.value+'/index.html?'+q
}
const detailFrame=ref<HTMLIFrameElement>()
function control(cmd:'pause'|'play'|'replay'){detailFrame.value?.contentWindow?.postMessage(cmd,'*')}
async function refresh(){try{checks.value=await Environment()??{}}catch(e){problem.value=String(e)}}
const installGuide=computed(()=>{
 const absent=(name:string)=>!checks.value[name]
 const guide:{name:string,url:string,command:string,note?:string}[]=[]
 if(absent('node'))guide.push({name:'Node.js',url:'https://nodejs.org/',command:'winget install OpenJS.NodeJS.LTS'})
 if(absent('ffmpeg')||absent('ffprobe'))guide.push({name:'FFmpeg 与 FFprobe',url:'https://ffmpeg.org/download.html',command:'winget install Gyan.FFmpeg'})
 if(absent('HyperFrames'))guide.push({name:'HyperFrames CLI',url:'https://github.com/heygen-com/hyperframes',command:'npm install --global hyperframes@0.10.69'})
 if(absent('Chromium'))guide.push({name:'Chrome',url:'https://www.google.com/chrome/',command:'winget install Google.Chrome',note:'或设置 HYPERFRAMES_BROWSER_PATH 指向已安装的浏览器'})
 return guide
})
async function copyCommand(text:string){try{await navigator.clipboard.writeText(text)}catch{problem.value='复制失败，请手动选择命令'}}
let timer:ReturnType<typeof setTimeout>
async function poll(id:string){try{task.value=await Status(id);if(isActive(task.value.state))timer=setTimeout(()=>poll(id),700)}catch(e){problem.value=String(e)}}
async function run(action:'source'|'render'){
 if(!active.value || !validFPS.value || typeof fps.value !== 'number' || !validDuration.value)return
 busy.value=true;problem.value=''
 const params={id:active.value.id,orientation:orientation.value,format:format.value,resolution:resolution.value,fps:fps.value,
  ...(duration.value!==''&&typeof duration.value==='number'?{duration:duration.value}:{}),
  ...((!active.value.revision || (active.value.durationPolicy?.allowed?.length ?? 0) > 0) && policy.value ? { durationPolicy: policy.value } : {}),
  ...(active.value.revision?{params:packParams.value,preset:packPreset.value}:{text:text.value,color:color.value})}
 try{if(action==='source')output.value=await ExportSource(params);else{const job=await Submit(params);clearTimeout(timer);await poll(job.id)}}catch(e){problem.value=String(e)}finally{busy.value=false}
}
const autostart=ref(false), probeTask=ref<Task>(), scanRoot=ref(''), scanReport=ref<ScanReport>()
async function toggleAutostart(){
 try{
  await SetAutostart(!autostart.value)
  autostart.value=!autostart.value
 }catch(e){problem.value=String(e)}
}
async function chooseScanRoot(){
 try{
  const dir=await Dialogs.OpenFile({Title:'选择素材扫描根目录',CanChooseDirectories:true,CanChooseFiles:false})
  if(!dir)return
  scanReport.value=await SetScanRoot(dir)
  scanRoot.value=scanReport.value.root
  void reloadLibrary()
 }catch(e){problem.value=String(e)}
}
async function clearScanRoot(){
 try{
  scanReport.value=await SetScanRoot('')
  scanRoot.value=''
  void reloadLibrary()
 }catch(e){problem.value=String(e)}
}
async function probeRender(){
 try{
  probeTask.value=await ProbeRender()
  const poll=async(id:string)=>{try{probeTask.value=await Status(id);if(isActive(probeTask.value.state))setTimeout(()=>poll(id),700)}catch{}}
  void poll(probeTask.value.id)
 }catch(e){problem.value=String(e)}
}
onMounted(()=>{void refresh();void reloadLibrary();refreshTimer=setInterval(()=>{if(!document.hidden)void reloadLibrary()},4000);window.addEventListener('focus',reloadLibrary);void AutostartEnabled().then(v=>{autostart.value=!!v}).catch(()=>{});void GetScanRoot().then(v=>{scanRoot.value=v??''}).catch(()=>{});offHistory=Events.On('openHistory',()=>{page.value='history'})})
let offHistory:(()=>void)|undefined
onUnmounted(()=>{clearTimeout(timer);clearInterval(refreshTimer);window.removeEventListener('focus',reloadLibrary);offHistory?.()})
</script>
<template><div class="shell" :class="'preview-'+background"><aside v-if="!navCollapsed" id="navigation"><header><img src="/motion/icon.png" alt=""><b>Motion</b></header>
<nav><button :class="{chosen:page==='library'}" @click="page='library'">素材库</button><button :class="{chosen:page==='history'}" @click="page='history'">生成记录</button><button :class="{chosen:page==='env'}" @click="page='env';refresh()">运行设置</button></nav>
<button v-if="pending.length || page==='review'" :class="{chosen:page==='review'}" @click="page='review'">更新审批 <i>{{pending.length}}</i></button><small>动效分类</small><button v-for="c in categories" :key="c" :class="{mark:c===category&&page==='library'}" @click="category=c;page='library'">{{c}} <i>{{items.filter(x=>c==='全部'||c===x.category).length}}</i></button>
<footer><span class="dot"></span>{{checks.MCP?'本机 MCP 已启动':'本机服务'}}</footer></aside>
<main><button class="nav-toggle" aria-controls="navigation" :aria-expanded="!navCollapsed" @click="navCollapsed=!navCollapsed">{{navCollapsed?'展开导航':'收起导航'}}</button><template v-if="page==='library'"><div class="heading"><h1>动效素材库</h1><input v-model="query" type="search" placeholder="搜索动效、分类…" aria-label="搜索动效"></div>
<div class="toolbar"><button @click="importPack">导入素材包</button><span>{{category}} · {{filtered.length}} 款</span><label class="fav-toggle"><input type="checkbox" v-model="favoriteOnly">只看收藏</label><PreviewControls v-model:orientation="orientation" v-model:background="background" /><input v-model="zoom" type="range" min="190" max="360" aria-label="卡片缩放"></div>
<div class="grid" :style="{'--size':zoom+'px'}"><button class="card" v-for="item in filtered" :key="item.id" @mouseenter="hovering=item.id" @mouseleave="hovering=''" @click="select(item)" @dblclick="openDetail(item)">
<div class="frame card-preview" :class="orientation"><iframe v-if="hovering===item.id" sandbox="allow-scripts" tabindex="-1" :title="item.name" :src="preview(item,true)"></iframe><img v-else-if="checks.MCP && item.previews?.[orientation]?.cover" :src="coverURL(item)" alt="" loading="lazy"><span v-else>悬停预览</span></div><section><b>{{item.name}}</b><span>{{item.category}} · {{item.duration}} s</span><span class="star" :class="{on:item.favorite}" role="button" tabindex="0" :aria-label="item.favorite?'取消收藏':'收藏'" @click.stop="toggleFav(item)" @keydown.enter.prevent="toggleFav(item)">★</span></section></button></div>
<p v-if="!filtered.length">没有匹配的动效</p></template>
<template v-else-if="page==='detail' && active">
  <div class="heading"><h1>{{active.name}}</h1><button @click="page='library'">返回素材库</button></div>
  <div class="toolbar"><span>{{ active.category }} · {{ active.duration }} s</span><span class="star" :class="{on:active.favorite}" role="button" tabindex="0" :aria-label="active.favorite?'取消收藏':'收藏'" @click="toggleFav(active)" @keydown.enter.prevent="toggleFav(active)">★</span><PreviewControls v-model:orientation="orientation" v-model:background="background" /><span class="spacer"></span><button @click="control('pause')">暂停</button><button @click="control('play')">播放</button><button @click="control('replay')">重播</button></div>
  <div class="frame detail-preview" :class="orientation"><iframe ref="detailFrame" sandbox="allow-scripts" :title="active.name" :src="preview(active,true,true)"></iframe></div>
  <p>{{active.description}}</p>
</template>
<template v-else-if="page==='review'"><div class="heading"><h1>更新审批</h1></div><p v-if="!pending.length">没有待审批的更新</p><section v-for="p in pending" :key="p.pending"><h2>{{p.name}}</h2><p>{{p.id}} · 当前 {{p.active.slice(0,8)}} → 待审 {{p.pending.slice(0,8)}}</p><div class="comparison"><figure v-for="version in [{label:'当前版本',rev:p.active},{label:'待审版本',rev:p.pending}]" :key="version.rev"><figcaption>{{version.label}}</figcaption><div class="frame" :class="orientation"><iframe sandbox="allow-scripts" :title="version.label" :src="packURL(p.id,version.rev)+'?play=1'"></iframe></div></figure></div><p style="overflow-wrap:anywhere">{{p.directory}}</p><button @click="review(p,false)">拒绝</button> <button @click="review(p,true)">批准使用此版本</button></section></template>
<HistoryView v-else-if="page==='history'" :templates="items" @removed="id => { if (task?.id === id) task = undefined }" />
<template v-else><div class="heading"><h1>运行设置</h1></div><QueueSettings/><div class="heading"><h2>本机应用</h2></div><div class="env"><b>开机自启</b><label class="fav-toggle"><input type="checkbox" :checked="autostart" @change="toggleAutostart">随 Windows 启动并常驻托盘</label></div><div class="heading"><h2>素材索引目录</h2></div><div class="env"><b>扫描根目录</b><code>{{scanRoot||'未设置'}}</code><button @click="chooseScanRoot">选择目录</button><button v-if="scanRoot" @click="clearScanRoot">清除</button></div>
<p v-if="scanReport" class="probe-status">上次扫描：索引 {{scanReport.indexed}} 款，新增 {{scanReport.added?.length??0}}、更新 {{scanReport.updated?.length??0}}、移除 {{scanReport.removed?.length??0}}、跳过 {{scanReport.skipped?.length??0}}<template v-if="scanReport.skipped?.length"><br>跳过明细：{{scanReport.skipped.join('；')}}</template></p>
<div class="heading"><h2>运行环境</h2><button @click="refresh">重新检测</button><button @click="probeRender">短片试渲染</button></div><div class="env" v-for="(value,key) in checks" :key="key"><b>{{key}}</b><code>{{value||'未检测到'}}</code></div>
<p v-if="probeTask" class="probe-status">试渲染：{{stateLabel[probeTask.state]}} · {{probeTask.output||probeTask.detail||''}}</p>
<section v-if="installGuide.length" class="install"><h3>缺少渲染依赖</h3><p>应用不会自动下载或安装依赖。按引导手动安装后点击「重新检测」。</p><div v-for="g in installGuide" :key="g.name" class="install-row"><a :href="g.url" target="_blank" rel="noreferrer">{{g.name}}</a><code>{{g.command}}</code><button @click="copyCommand(g.command)">复制</button><small v-if="g.note">{{g.note}}</small></div></section>
<p>可用 MOTION_HYPERFRAMES_CLI 和 HYPERFRAMES_BROWSER_PATH 指定已安装工具的路径。</p></template>
<p role="alert" v-if="problem" class="error">{{problem}}</p>
</main><article v-if="active && (page==='library'||page==='detail')"><div class="heading"><h2>{{page==='detail'?'素材参数':active.name}}</h2><button v-if="page==='library'" aria-label="关闭详情" @click="closePanel">×</button></div>
<template v-if="page==='library'"><div class="frame" :class="orientation"><iframe sandbox="allow-scripts" :title="active.name" :src="preview(active,true,true)"></iframe></div><p>{{active.description}}</p><button @click="openDetail(active)">打开详情页</button></template>
<PackFields v-if="active.revision" :key="active.revision" :id="active.id" :revision="active.revision" :values="packParams" :preset="packPreset" @preset="selectPreset" @edit="editPack" @valid="packValid=$event" /><label v-else-if="active.text">文案<input v-model="text"></label><label v-if="!active.revision">主题色<input v-model="color" type="color"></label>
<details v-if="active.revision" class="meta-edit"><summary>编辑信息</summary><label>名称<input v-model="meta.name"></label><label>描述<textarea v-model="meta.description" rows="3"></textarea></label><label>分类<select v-model="meta.category"><option v-for="c in ['文字','数据','标注','转场','背景','UI','包装','图形']" :key="c" :value="c">{{c}}</option></select></label><label>标签（逗号分隔）<input v-model="meta.tags"></label><button @click="saveMeta">保存信息</button><small>保存后作为新版本写回库内 motion.json，原版本保留为历史。</small></details><label>导出格式<select v-model="format"><option>webm</option><option>mov</option><option>mp4</option></select></label>
<label>分辨率<select v-model="resolution"><option value="1080p">1080p</option><option value="4k">4K</option></select></label>
<label>时长 (秒)<input type="number" v-model.number="duration" :min="durationRange?.[0] ?? 0.1" :max="durationRange?.[1] ?? 600" step="0.1" :placeholder="String(active.duration)" :aria-invalid="!validDuration"></label>
<label v-if="policyOptions.length">时长策略<select v-model="policy"><option v-for="opt in policyOptions" :key="opt.value" :value="opt.value">{{opt.label}}</option></select></label>
<label>帧率 (fps)<input type="number" v-model.number="fps" min="1" max="240" step="1" list="export-rates" :aria-invalid="!validFPS"></label>
<datalist id="export-rates"><option v-for="rate in [24,25,30,50,60]" :key="rate" :value="rate"/></datalist>
<p v-if="!validFPS" class="error">帧率须为 1 至 240 的整数。</p>
<p v-else-if="!validDuration" class="error">时长须在 {{ durationRange ? `${durationRange[0]} 至 ${durationRange[1]}` : '0.1 至 600' }} 秒之间。</p>
<button class="primary" :disabled="busy || !validFPS || !validDuration || (!!active.revision && !packValid)" @click="run('render')">渲染导出</button><button :disabled="busy || !validFPS || !validDuration || (!!active.revision && !packValid)" @click="run('source')">获取源码副本</button><p v-if="output">{{output}}</p>
<div v-if="task" aria-live="polite"><b>{{stateLabel[task.state]}}</b><p>{{task.output||task.detail}}</p></div></article></div></template>
<style scoped>
.card-preview { display: grid; place-items: center; }
.card-preview img { width: 100%; height: 100%; object-fit: contain; }
.nav-toggle { margin-bottom: 12px; font-size: 12px; }
.toolbar { flex-wrap: wrap; }
.preview-dark .frame { background: #14181d; }
.preview-light .frame { background: #f3f4f5; }
.preview-checker .frame { background: repeating-conic-gradient(#343b42 0% 25%, #282e34 0% 50%) 0 0 / 20px 20px; }
.detail-preview { width: min(100%, calc(72vh * 16 / 9)); margin-inline: auto; }
.toolbar .spacer { flex: 1 1 auto; }
.install-row { display: flex; align-items: center; gap: 8px; margin: 6px 0; flex-wrap: wrap; }
.install-row code { flex: 1 1 auto; }
.detail-preview.portrait { width: min(100%, calc(72vh * 9 / 16)); }
.comparison{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}.comparison figure{margin:0}.comparison figcaption{margin-bottom:6px;color:#aab7c0}
.star { color: #56626b; cursor: pointer; user-select: none; font-size: 14px; line-height: 1; }
.star.on { color: #ffd54a; }
.star:hover { color: #ffd54a; }
.card section span:not(.star) { margin-left: auto; }
.fav-toggle { display: inline-flex; align-items: center; gap: 4px; color: #aab7c0; font-size: 12px; }
.probe-status { color: #bac4cb; word-break: break-all; }
.meta-edit { border: 1px solid #343a42; border-radius: 7px; padding: 10px 12px; display: flex; flex-direction: column; gap: 8px; }
.meta-edit summary { cursor: pointer; color: #aab7c0; }
.meta-edit small { color: #839198; }
.meta-edit textarea { font: inherit; resize: vertical; }
</style>
