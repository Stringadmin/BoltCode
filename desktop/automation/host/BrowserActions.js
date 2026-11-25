(mode, args) => {
  const trim = (value, size = 160) => String(value || '').replace(/\s+/g, ' ').trim().slice(0, size)
  const visible = element => !!element.getClientRects().length && getComputedStyle(element).visibility === 'visible'
  const query = 'a[href],button,input,textarea,[role="button"],[role="link"]'
  const inputTypes = new Set(['text', 'search', 'email', 'tel', 'url', 'number'])
  const list = []
  const nodes = document.querySelectorAll(query)
  for (let i = 0; i < Math.min(nodes.length, 2500) && list.length < 50; i++) {
    const node = nodes[i]
    if (!visible(node) || node.matches(':disabled,[aria-disabled="true"],[type="password"],[type="file"],[type="hidden"]')) continue
    const tag = node.tagName.toLowerCase()
    const type = String(node.type || '').toLowerCase()
    const editable = (tag === 'textarea' || (tag === 'input' && inputTypes.has(type))) && !node.readOnly &&
      !/password|one-time-code|cc-/.test(node.autocomplete || '')
    const clickable = tag === 'a' || tag === 'button' || (tag === 'input' && ['button', 'submit', 'checkbox', 'radio'].includes(type)) ||
      node.matches('[role="button"],[role="link"]')
    if (!editable && !clickable) continue
    const label = trim(node.getAttribute('aria-label') || Array.from(node.labels || [], label => label.innerText).join(' ') ||
      node.innerText || node.placeholder || (clickable && tag === 'input' ? node.value : '') || node.getAttribute('title')) || tag
    const action = editable ? 'type' : 'click'
    const bounds = node.getBoundingClientRect()
    const signature = JSON.stringify([i, tag, type, node.id, node.name, node.getAttribute('href'), label,
      Math.round(bounds.left + scrollX), Math.round(bounds.top + scrollY)])
    list.push({node, public: {id: 'b' + (list.length + 1), label, kind: tag, action}, signature})
  }
  if (mode === 'read') {
    return {title: trim(document.title), text: trim(document.body?.innerText, 4600),
      items: list.map(item => ({element: item.public, signature: item.signature}))}
  }
  const item = list.find(item => item.public.id === args.element)
  if (!item || item.signature !== args.signature || item.public.action !== mode || location.href !== args.url) {
    return {error: '页面或元素已改变，请重新读取页面'}
  }
  if (mode === 'click') item.node.click()
  if (mode === 'type') {
    item.node.focus()
    const prototype = item.node instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
    Object.getOwnPropertyDescriptor(prototype, 'value').set.call(item.node, args.value)
    item.node.dispatchEvent(new Event('input', {bubbles: true}))
    item.node.dispatchEvent(new Event('change', {bubbles: true}))
  }
  return {applied: true}
}
