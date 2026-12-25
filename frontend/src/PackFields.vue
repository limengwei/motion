<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Manifest, Presets } from '../bindings/motion/studio'

type Field = { title: string, type: string, default: unknown, 'x-group': string, enum?: unknown[], minimum?: number, maximum?: number }
const props = defineProps<{ id: string; revision: string; preset: string; values: Record<string, unknown> }>()
const emit = defineEmits<{ edit: [values: Record<string, unknown>], valid: [valid: boolean], preset: [name: string] }>()
const fields = ref<Record<string, Field>>({})
const presets = ref<Record<string, Record<string, unknown>>>({})
const presetError = ref('')
const resetCount = ref(0)
const errors = ref<Record<string, string>>({})
const problem = ref('')
const ready = ref(false)
let generation = 0
watch(() => [props.id, props.revision], async () => {
  const request = ++generation
  errors.value = {}; problem.value = ''; fields.value = {}; ready.value = false; emit('valid', false)
  try {
    const [manifest, styles] = await Promise.allSettled([Manifest(props.id), Presets(props.id)])
    if (request !== generation) return
    if (manifest.status === 'rejected') throw manifest.reason
    fields.value = manifest.value?.parameters ?? {}
    presets.value = Object.create(null)
    presetError.value = ''
    if (styles.status === 'fulfilled') {
      for (const [key, values] of Object.entries(styles.value ?? {})) {
        if (values) presets.value[key] = values
      }
    } else presetError.value = String(styles.reason)
    ready.value = true
    emit('valid', true)
  } catch (err) { if (request === generation) problem.value = String(err) }
}, { immediate: true })
const groups = computed(() => ['basic', 'advanced'].map(group => Object.entries(fields.value).filter(([, field]) => field['x-group'] === group)))
function value(key: string, field: Field) { return props.values[key] ?? presets.value[props.preset]?.[key] ?? field.default }
function reset() {
  errors.value = {}
  resetCount.value++
  emit('preset', '')
  emit('edit', {})
  emit('valid', true)
}
function edit(key: string, field: Field, raw: string | boolean) {
  try {
    let result: unknown = raw
    if (field.enum) result = JSON.parse(String(raw))
    else if (['object','array'].includes(field.type)) result = JSON.parse(String(raw))
    else if (['number','integer'].includes(field.type)) {
      if (!String(raw).trim() || !Number.isFinite(Number(raw))) throw Error('请输入数字')
      result = Number(raw)
      if (field.type === 'integer' && !Number.isInteger(result)) throw Error('请输入整数')
      if (field.minimum != null && Number(raw) < field.minimum) throw Error('最小值为 ' + field.minimum)
      if (field.maximum != null && Number(raw) > field.maximum) throw Error('最大值为 ' + field.maximum)
    }
    delete errors.value[key]
    emit('edit', { ...props.values, [key]: result })
  } catch (e) { errors.value[key] = e instanceof SyntaxError ? '请检查 JSON 格式' : (e as Error).message }
  emit('valid', Object.keys(errors.value).length === 0)
}
</script>
<template>
  <p v-if="problem" class="error">{{ problem }}</p>
  <p v-else-if="!ready">正在读取参数…</p>
  <p v-if="presetError" class="error">{{ presetError }}</p>
  <label v-if="Object.keys(presets).length">风格预设
    <select :value="preset" @change="emit('preset', ($event.target as HTMLSelectElement).value)">
      <option value="">模板默认</option>
      <option v-for="name in Object.keys(presets).sort()" :key="name" :value="name">{{ name }}</option>
    </select>
  </label>
  <button v-if="ready && (preset || Object.keys(values).length || Object.keys(errors).length)" @click="reset">恢复模板默认值</button>
  <template v-for="(entries, index) in groups" :key="resetCount + '-' + index">
    <details v-if="entries.length" :open="index === 0 || entries.some(([key]) => errors[key])">
      <summary>{{ index === 0 ? '基础参数' : '高级参数' }}</summary>
      <label v-for="[key, field] in entries" :key="key" class="parameter">
        <span>{{ field.title }}</span>
        <select v-if="field.enum" :value="JSON.stringify(value(key,field))" @change="edit(key, field, ($event.target as HTMLSelectElement).value)">
          <option v-for="option in field.enum" :key="JSON.stringify(option)" :value="JSON.stringify(option)">{{ option }}</option>
        </select>
        <textarea v-else-if="['object','array'].includes(field.type)" :value="JSON.stringify(value(key,field), null, 2)" @input="edit(key,field,($event.target as HTMLTextAreaElement).value)" />
        <input v-else-if="field.type === 'boolean'" type="checkbox" :checked="Boolean(value(key,field))" @change="edit(key,field,($event.target as HTMLInputElement).checked)">
        <input v-else :type="field.type === 'string' ? 'text' : 'number'" :value="String(value(key,field))" :step="field.type === 'integer' ? 1 : 'any'" :min="field.minimum" :max="field.maximum" @input="edit(key,field,($event.target as HTMLInputElement).value)">
        <small v-if="errors[key]" class="error">{{ errors[key] }}</small>
      </label>
    </details>
  </template>
</template>
<style scoped>
.parameter + .parameter { margin-top: 12px }
textarea { min-height: 72px }
</style>
