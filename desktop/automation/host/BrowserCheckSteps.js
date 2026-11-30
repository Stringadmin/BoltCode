(step) => {
  if (document.readyState === 'loading') return {status: 'retry', detail: '页面仍在加载'}
  let nodes
  try { nodes = document.querySelectorAll(step.selector) }
  catch { return {status: 'error', detail: 'CSS 选择器无效'} }
  if (nodes.length > 1) return {status: 'error', detail: '选择器匹配了多个元素'}
  const node = nodes[0]
  if (!node || !node.getClientRects().length || getComputedStyle(node).visibility !== 'visible') {
    return {status: 'retry', detail: '找不到可见元素'}
  }
  const expected = step.value ?? ''
  const editable = node instanceof HTMLTextAreaElement || node instanceof HTMLInputElement &&
    ['text', 'search', 'email', 'tel', 'url', 'number'].includes(node.type) &&
    !/password|one-time-code|cc-/.test(node.autocomplete)
  switch (step.action) {
    case 'click':
      if (!(node instanceof HTMLElement) || node.matches(':disabled,[aria-disabled="true"],input[type="file"]')) return {status: 'error', detail: '元素当前不可点击'}
      node.click()
      return {status: 'passed', detail: '已点击'}
    case 'fill':
      if (!editable || node.readOnly || node.matches(':disabled,[aria-disabled="true"]')) return {status: 'error', detail: '元素当前不可填写'}
      node.focus()
      const prototype = node instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
      Object.getOwnPropertyDescriptor(prototype, 'value').set.call(node, expected)
      node.dispatchEvent(new Event('input', {bubbles: true}))
      node.dispatchEvent(new Event('change', {bubbles: true}))
      return node.value === expected ? {status: 'passed', detail: '已填写'} : {status: 'error', detail: '输入框未接受指定值'}
    case 'assert_text': {
      const actual = node.innerText ?? node.textContent ?? ''
      return {status: actual.includes(expected) ? 'passed' : 'failed', detail: actual.slice(0, 240)}
    }
    case 'assert_value':
      if (!editable) return {status: 'error', detail: '目标不是受支持的文本输入框'}
      return {status: node.value === expected ? 'passed' : 'failed', detail: node.value.slice(0, 240)}
    default:
      return {status: 'error', detail: '不支持此验收步骤'}
  }
}
