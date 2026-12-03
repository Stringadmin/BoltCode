import { t } from './i18n'

const messages: Record<string, { title: string; hint: string; settings?: boolean }> = {
  auth: { title: '模型认证失败', hint: '检查 API Key 和该模型的访问权限。', settings: true },
  endpoint: { title: '找不到模型或接口', hint: '检查 API 地址、供应商协议和模型 ID。', settings: true },
  request: { title: '模型拒绝了请求', hint: '检查模型 ID、接口协议和模型参数。', settings: true },
  rate_limit: { title: '模型请求受限', hint: '查看额度和并发限制，稍后再试。' },
  timeout: { title: '模型连接超时', hint: '检查网络和 API 地址，再试一次。' },
  network: { title: '无法连接模型服务', hint: '检查网络连接。自托管模型还需要服务正在运行。' },
  provider: { title: '模型服务暂时不可用', hint: '稍后再试，或在模型设置里切换渠道。' },
  incomplete: { title: '模型输出未完成', hint: '从当前工作区继续任务。' },
}

export function modelProblem(kind?: string) {
  const message = kind ? messages[kind] : undefined
  return message ? { title: t(message.title), hint: t(message.hint), settings: !!message.settings } : undefined
}
