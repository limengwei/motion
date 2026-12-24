export const stateLabel: Record<string, string> = {
  queued: '已排队',
  running: '渲染中',
  publishing: '正在保存',
  completed: '已完成',
  cancelled: '已取消',
  failed: '失败',
}

export function isActive(state: string) {
  return ['queued', 'running', 'publishing'].includes(state)
}
