<script setup lang="ts">
import {ref,computed,onMounted,onUnmounted} from 'vue'
import {Search,Environment,Submit,ExportSource,Status} from '../bindings/motion/studio'
import type {Template,Task} from '../bindings/motion/models'
import HistoryView from './HistoryView.vue'
import {isActive,stateLabel} from './renderState'
import './studio.css'
const items=ref<Template[]>([]), query=ref(''), category=ref('全部'), orientation=ref('landscape')
const active=ref<Template>(), text=ref(''), color=ref('#68f1d0'), format=ref('webm')
const output=ref(''), problem=ref(''), checks=ref<Record<string,string|undefined>>({}), page=ref('library')
const hovering=ref(''), zoom=ref(260), task=ref<Task>(), busy=ref(false)
const filtered=computed(()=>items.value.filter(x=>(category.value==='全部'||category.value===x.category)&&[x.name,x.category,x.description,x.id].join(' ').toLowerCase().includes(query.value.trim().toLowerCase())))
const categories=computed(()=>['全部',...new Set(items.value.map(x=>x.category))])
const drafts=new Map<string,{text:string,color:string}>()
function select(item:Template){
 if(active.value) drafts.set(active.value.id,{text:text.value,color:color.value})
 active.value=item;text.value=drafts.get(item.id)?.text??item.text;color.value=drafts.get(item.id)?.color??item.color;output.value=''
}
function preview(item:Template,play:boolean,editing=false){
 const q=new URLSearchParams(play?{play:'1'}:{poster:'1'})
 if(editing){q.set('text',text.value);q.set('color',color.value)}
 return '/motion/'+item.id+'/'+orientation.value+'/index.html?'+q
}
async function refresh(){try{checks.value=await Environment()??{}}catch(e){problem.value=String(e)}}
let timer:ReturnType<typeof setTimeout>
async function poll(id:string){try{task.value=await Status(id);if(isActive(task.value.state))timer=setTimeout(()=>poll(id),700)}catch(e){problem.value=String(e)}}
async function run(action:'source'|'render'){
 if(!active.value)return
 busy.value=true;problem.value=''
 const params={id:active.value.id,text:text.value,color:color.value,orientation:orientation.value,format:format.value}
 try{if(action==='source')output.value=await ExportSource(params);else{const job=await Submit(params);clearTimeout(timer);await poll(job.id)}}catch(e){problem.value=String(e)}finally{busy.value=false}
}
onMounted(async()=>{try{items.value=await Search('')??[];await refresh()}catch(e){problem.value=String(e)}})
onUnmounted(()=>clearTimeout(timer))
</script>
<template><div class="shell"><aside><header><img src="/motion/icon.png" alt=""><b>Motion</b></header>
<nav><button :class="{chosen:page==='library'}" @click="page='library'">素材库</button><button :class="{chosen:page==='history'}" @click="page='history'">生成记录</button><button :class="{chosen:page==='env'}" @click="page='env';refresh()">运行环境</button></nav>
<small>动效分类</small><button v-for="c in categories" :key="c" :class="{mark:c===category&&page==='library'}" @click="category=c;page='library'">{{c}} <i>{{items.filter(x=>c==='全部'||c===x.category).length}}</i></button>
<footer><span class="dot"></span>{{checks.MCP?'本机 MCP 已启动':'本机服务'}}</footer></aside>
<main><template v-if="page==='library'"><div class="heading"><h1>动效素材库</h1><input v-model="query" type="search" placeholder="搜索动效、分类…" aria-label="搜索动效"></div>
<div class="toolbar"><span>{{category}} · {{filtered.length}} 款</span><select v-model="orientation" aria-label="预览画幅"><option value="landscape">横屏 16:9</option><option value="portrait">竖屏 9:16</option></select><input v-model="zoom" type="range" min="190" max="360" aria-label="卡片缩放"></div>
<div class="grid" :style="{'--size':zoom+'px'}"><button class="card" v-for="item in filtered" :key="item.id" @mouseenter="hovering=item.id" @mouseleave="hovering=''" @click="select(item)">
<div class="frame" :class="orientation"><iframe sandbox="allow-scripts" tabindex="-1" :title="item.name" :src="preview(item,hovering===item.id)"></iframe></div><section><b>{{item.name}}</b><span>{{item.category}} · {{item.duration}} s</span></section></button></div>
<p v-if="!filtered.length">没有匹配的动效</p></template>
<HistoryView v-else-if="page==='history'" :templates="items" @removed="id => { if (task?.id === id) task = undefined }" />
<template v-else><div class="heading"><h1>运行环境</h1><button @click="refresh">重新检测</button></div><div class="env" v-for="(value,key) in checks" :key="key"><b>{{key}}</b><code>{{value||'未检测到'}}</code></div><p>手动安装缺失工具后重新检测。可用 MOTION_HYPERFRAMES_CLI 和 HYPERFRAMES_BROWSER_PATH 指定路径。</p></template>
<p role="alert" v-if="problem" class="error">{{problem}}</p>
</main><article v-if="active&&page==='library'"><div class="heading"><h2>{{active.name}}</h2><button aria-label="关闭详情" @click="drafts.set(active.id,{text,color});active=undefined">×</button></div>
<div class="frame" :class="orientation"><iframe sandbox="allow-scripts" :title="active.name" :src="preview(active,true,true)"></iframe></div><p>{{active.description}}</p>
<label v-if="active.text">文案<input v-model="text"></label><label>主题色<input v-model="color" type="color"></label><label>导出格式<select v-model="format"><option>webm</option><option>mov</option><option>mp4</option></select></label>
<button class="primary" :disabled="busy" @click="run('render')">渲染导出</button><button :disabled="busy" @click="run('source')">获取源码副本</button><p v-if="output">{{output}}</p>
<div v-if="task" aria-live="polite"><b>{{stateLabel[task.state]}}</b><p>{{task.output||task.detail}}</p></div></article></div></template>
