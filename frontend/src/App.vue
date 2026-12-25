<script setup lang="ts">
import {ref,computed,onMounted,onUnmounted} from 'vue'
import {Search,Environment,Submit,ExportSource,Status} from '../bindings/motion/studio'
import type {Template,Task} from '../bindings/motion/models'
import HistoryView from './HistoryView.vue'
import {isActive,stateLabel} from './renderState'
import PackFields from './PackFields.vue'
import QueueSettings from './QueueSettings.vue'
import { Dialogs } from '@wailsio/runtime'
import { PendingUpdates, RegisterPack, ReviewUpdate } from '../bindings/motion/studio'
import type { PackReview } from '../bindings/motion/models'
import './studio.css'
const items=ref<Template[]>([]), query=ref(''), category=ref('全部'), orientation=ref('landscape')
const active=ref<Template>(), text=ref(''), color=ref('#68f1d0'), format=ref('webm')
const output=ref(''), problem=ref(''), checks=ref<Record<string,string|undefined>>({}), page=ref('library')
const hovering=ref(''), zoom=ref(260), task=ref<Task>(), busy=ref(false)
const filtered=computed(()=>items.value.filter(x=>(category.value==='全部'||category.value===x.category)&&[x.name,x.category,x.description,x.id,x.catalogId,...(x.tags??[])].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
const categories=computed(()=>['全部',...new Set(items.value.map(x=>x.category))])
const pending=ref<PackReview[]>([]), packParams=ref<Record<string,unknown>>({}), packValid=ref(false)
const packDrafts=new Map<string,Record<string,unknown>>()
const packPreset=ref(''), presetDrafts=new Map<string,string>()
let refreshTimer:ReturnType<typeof setInterval>
let loading=false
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
 active.value=item;text.value=drafts.get(item.id)?.text??item.text;color.value=drafts.get(item.id)?.color??item.color;output.value=''
}
function packURL(id:string,revision:string){return (checks.value.MCP??'').replace(/\/mcp$/,'')+'/preview/'+id+'/'+revision+'/'+orientation.value+'/index.html'}
function preview(item:Template,play:boolean,editing=false){
 const q=new URLSearchParams(play?{play:'1'}:{poster:'1'})
 if(item.revision){
  if(editing){q.set('params',JSON.stringify(packParams.value));if(packPreset.value)q.set('preset',packPreset.value)}
  return packURL(item.id,item.revision)+'?'+q
 }
 if(editing){q.set('text',text.value);q.set('color',color.value)}
 return '/motion/'+item.id+'/'+orientation.value+'/index.html?'+q
}
async function refresh(){try{checks.value=await Environment()??{}}catch(e){problem.value=String(e)}}
let timer:ReturnType<typeof setTimeout>
async function poll(id:string){try{task.value=await Status(id);if(isActive(task.value.state))timer=setTimeout(()=>poll(id),700)}catch(e){problem.value=String(e)}}
async function run(action:'source'|'render'){
 if(!active.value)return
 busy.value=true;problem.value=''
 const params={id:active.value.id,orientation:orientation.value,format:format.value,...(active.value.revision?{params:packParams.value,preset:packPreset.value}:{text:text.value,color:color.value})}
 try{if(action==='source')output.value=await ExportSource(params);else{const job=await Submit(params);clearTimeout(timer);await poll(job.id)}}catch(e){problem.value=String(e)}finally{busy.value=false}
}
onMounted(()=>{void refresh();void reloadLibrary();refreshTimer=setInterval(()=>{if(!document.hidden)void reloadLibrary()},4000);window.addEventListener('focus',reloadLibrary)})
onUnmounted(()=>{clearTimeout(timer);clearInterval(refreshTimer);window.removeEventListener('focus',reloadLibrary)})
</script>
<template><div class="shell"><aside><header><img src="/motion/icon.png" alt=""><b>Motion</b></header>
<nav><button :class="{chosen:page==='library'}" @click="page='library'">素材库</button><button :class="{chosen:page==='history'}" @click="page='history'">生成记录</button><button :class="{chosen:page==='env'}" @click="page='env';refresh()">运行设置</button></nav>
<button v-if="pending.length || page==='review'" :class="{chosen:page==='review'}" @click="page='review'">更新审批 <i>{{pending.length}}</i></button><small>动效分类</small><button v-for="c in categories" :key="c" :class="{mark:c===category&&page==='library'}" @click="category=c;page='library'">{{c}} <i>{{items.filter(x=>c==='全部'||c===x.category).length}}</i></button>
<footer><span class="dot"></span>{{checks.MCP?'本机 MCP 已启动':'本机服务'}}</footer></aside>
<main><template v-if="page==='library'"><div class="heading"><h1>动效素材库</h1><input v-model="query" type="search" placeholder="搜索动效、分类…" aria-label="搜索动效"></div>
<div class="toolbar"><button @click="importPack">导入素材包</button><span>{{category}} · {{filtered.length}} 款</span><select v-model="orientation" aria-label="预览画幅"><option value="landscape">横屏 16:9</option><option value="portrait">竖屏 9:16</option></select><input v-model="zoom" type="range" min="190" max="360" aria-label="卡片缩放"></div>
<div class="grid" :style="{'--size':zoom+'px'}"><button class="card" v-for="item in filtered" :key="item.id" @mouseenter="hovering=item.id" @mouseleave="hovering=''" @click="select(item)">
<div class="frame" :class="orientation"><iframe sandbox="allow-scripts" tabindex="-1" :title="item.name" :src="preview(item,hovering===item.id)"></iframe></div><section><b>{{item.name}}</b><span>{{item.category}} · {{item.duration}} s</span></section></button></div>
<p v-if="!filtered.length">没有匹配的动效</p></template>
<template v-else-if="page==='review'"><div class="heading"><h1>更新审批</h1></div><p v-if="!pending.length">没有待审批的更新</p><section v-for="p in pending" :key="p.pending"><h2>{{p.name}}</h2><p>{{p.id}} · 当前 {{p.active.slice(0,8)}} → 待审 {{p.pending.slice(0,8)}}</p><div class="comparison"><figure v-for="version in [{label:'当前版本',rev:p.active},{label:'待审版本',rev:p.pending}]" :key="version.rev"><figcaption>{{version.label}}</figcaption><div class="frame" :class="orientation"><iframe sandbox="allow-scripts" :title="version.label" :src="packURL(p.id,version.rev)+'?play=1'"></iframe></div></figure></div><p style="overflow-wrap:anywhere">{{p.directory}}</p><button @click="review(p,false)">拒绝</button> <button @click="review(p,true)">批准使用此版本</button></section></template>
<HistoryView v-else-if="page==='history'" :templates="items" @removed="id => { if (task?.id === id) task = undefined }" />
<template v-else><div class="heading"><h1>运行设置</h1></div><QueueSettings/><div class="heading"><h2>运行环境</h2><button @click="refresh">重新检测</button></div><div class="env" v-for="(value,key) in checks" :key="key"><b>{{key}}</b><code>{{value||'未检测到'}}</code></div><p>手动安装缺失工具后重新检测。可用 MOTION_HYPERFRAMES_CLI 和 HYPERFRAMES_BROWSER_PATH 指定路径。</p></template>
<p role="alert" v-if="problem" class="error">{{problem}}</p>
</main><article v-if="active&&page==='library'"><div class="heading"><h2>{{active.name}}</h2><button aria-label="关闭详情" @click="drafts.set(active.id,{text,color});active=undefined">×</button></div>
<div class="frame" :class="orientation"><iframe sandbox="allow-scripts" :title="active.name" :src="preview(active,true,true)"></iframe></div><p>{{active.description}}</p>
<PackFields v-if="active.revision" :key="active.revision" :id="active.id" :revision="active.revision" :values="packParams" :preset="packPreset" @preset="selectPreset" @edit="editPack" @valid="packValid=$event" /><label v-else-if="active.text">文案<input v-model="text"></label><label v-if="!active.revision">主题色<input v-model="color" type="color"></label><label>导出格式<select v-model="format"><option>webm</option><option>mov</option><option>mp4</option></select></label>
<button class="primary" :disabled="busy || (!!active.revision && !packValid)" @click="run('render')">渲染导出</button><button :disabled="busy || (!!active.revision && !packValid)" @click="run('source')">获取源码副本</button><p v-if="output">{{output}}</p>
<div v-if="task" aria-live="polite"><b>{{stateLabel[task.state]}}</b><p>{{task.output||task.detail}}</p></div></article></div></template>
<style scoped>
.comparison{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:16px}.comparison figure{margin:0}.comparison figcaption{margin-bottom:6px;color:#aab7c0}
</style>
