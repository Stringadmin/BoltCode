<script setup lang="ts">
import { formatDate, t } from './i18n'
import { computed, ref } from 'vue'
import { ChevronDown, CircleCheck, FileJson, FileText, NotebookPen, Terminal, Trash2 } from '@lucide/vue'
import LessonHistory from './LessonHistory.vue'
import type { WorkspaceMemory } from './native'

const props = defineProps<{ memory: WorkspaceMemory; editable?: boolean; turn?: boolean }>()
const emit = defineEmits<{ delete: [id: string, name: string, projectWide: boolean] }>()
const groups = [
  { id: 'all', label: '全部' },
  { id: 'evidence', label: '依据与经验' },
  { id: 'notes', label: '对话笔记' },
] as const
type Group = typeof groups[number]['id']
const group = ref<Group>('all')
const body = ref<HTMLElement>()
const counts = computed(() => {
  const { facts, checks, toolLessons, notes, browserRecipes } = props.memory
  const evidence = (facts?.length ?? 0) + (checks?.length ?? 0) + (browserRecipes?.length ?? 0) + (toolLessons?.length ?? 0)
  return { all: evidence + (notes?.length ?? 0), evidence, notes: notes?.length ?? 0 }
})

const factLabels: Record<string, string> = {
  package_manager: '包管理器', build_command: '构建命令', test_command: '测试命令',
}
const checkLabels: Record<string, string> = {
  quick: '快速检查通过', build: '项目构建通过', test: '项目测试检查通过', typecheck: '项目类型检查通过',
}
const noteLabels: Record<string, string> = {
  language: '语言', framework: '框架', architecture: '架构', file: '文件', decision: '决定',
  preference: '偏好', build_cmd: '历史构建命令', test_cmd: '历史测试命令',
}

function selectGroup(id: Group) {
  group.value = id
  if (body.value) body.value.scrollTop = 0
}

function noteTitle(note: NonNullable<WorkspaceMemory['notes']>[number]) {
  if (note.kind === 'file' && note.label) return note.label.split(/[\\/]/).filter(Boolean).at(-1) || note.label
  return note.label || t(noteLabels[note.kind] || note.kind)
}

function describeLesson(lesson: NonNullable<WorkspaceMemory['toolLessons']>[number]) {
  switch (lesson.kind) {
    case 'json_object': return t('参数使用一个有效的 JSON 对象')
    case 'argument_type': return t('{0} 参数使用 {1} 类型', lesson.field || '', lesson.type || '')
    case 'required_field': return t('传入必填参数 {0}', lesson.field || '')
    case 'windows_shell': return t('Windows 默认使用 cmd.exe。PowerShell 命令需显式调用 PowerShell')
    default: return ''
  }
}
</script>

<template>
  <div class="memory-panel">
    <div v-if="counts.evidence && counts.notes" class="memory-filters" role="group" :aria-label="t('筛选记忆')">
      <button v-for="item in groups" :key="item.id" type="button" :aria-pressed="group === item.id" @click="selectGroup(item.id)">
        {{ t(item.label) }} <span>{{ counts[item.id] }}</span>
      </button>
    </div>
    <div ref="body" class="memory-body">
      <section v-if="counts.evidence && (group !== 'notes' || !counts.notes)" class="memory-section" :aria-label="t('依据与经验')">
        <h3>{{ t('依据与经验') }}</h3>
        <ul class="memory-evidence">
          <li v-for="fact in memory.facts" :key="fact.key">
            <FileJson aria-hidden="true" />
            <div>
              <strong>{{ t(factLabels[fact.key] || fact.key) }}</strong> <code>{{ fact.value }}</code>
              <small :title="t('版本 ') + fact.version">{{ t(fact.source) }}</small>
            </div>
          </li>
          <li v-for="check in memory.checks" :key="check.id">
            <CircleCheck class="success" aria-hidden="true" />
            <div>
              <strong>{{ t(checkLabels[check.id] || check.id) }}</strong>
              <small :title="formatDate(check.finishedAt)">{{ t('Git 快照 ·') }} {{ check.tree.slice(0, 12) }}</small>
            </div>
          </li>
          <li v-for="recipe in memory.browserRecipes" :key="recipe.id" class="memory-lesson">
            <CircleCheck class="success" aria-hidden="true" />
            <div><strong>{{ t('网页回归用例') }}</strong> <code>{{ recipe.route }}</code><small>{{ recipe.count }} {{ t('步 · 曾复现并验证修复') }}</small></div>
            <button v-if="editable" type="button" class="quiet-icon memory-delete" :title="t('忘记此用例')" :aria-label="t('忘记用例 ') + recipe.route"
              @click="emit('delete', 'recipe:' + recipe.id, recipe.route, true)"><Trash2 /></button>
          </li>
          <li v-for="(lesson, index) in memory.toolLessons" :key="[lesson.tool, lesson.kind, lesson.field, lesson.type].join(':')" class="memory-lesson">
            <CircleCheck class="success" aria-hidden="true" />
            <div><strong>{{ t(turn ? '本轮注入的工具经验' : '已验证的工具纠错') }}</strong> <code>{{ lesson.tool }}</code><small>{{ describeLesson(lesson) }}</small>
              <LessonHistory v-if="memory.lessonDetails && memory.toolLessonIds?.[index] && memory.lessonDetails[memory.toolLessonIds[index]]"
                :detail="memory.lessonDetails[memory.toolLessonIds[index]]" :shell="lesson.kind === 'windows_shell'" />
            </div>
            <button v-if="editable && memory.toolLessonIds?.[index]" type="button" class="quiet-icon memory-delete" :title="t('删除工具经验')"
              :aria-label="t('删除工具经验 ') + lesson.tool + ' ' + describeLesson(lesson)"
              @click="emit('delete', memory.toolLessonIds[index], lesson.tool + ' · ' + describeLesson(lesson), true)"><Trash2 /></button>
          </li>
        </ul>
      </section>
      <section v-if="counts.notes && (group !== 'evidence' || !counts.evidence)" class="memory-section" :aria-label="t('对话笔记，待核对')">
        <h3>{{ t('对话笔记') }} <span>{{ t('待核对') }}</span></h3>
        <ul class="memory-notes">
          <li v-for="note in memory.notes" :key="note.id || JSON.stringify(note)">
            <details class="memory-note">
              <summary :title="note.label || undefined">
                <FileText v-if="note.kind === 'file'" aria-hidden="true" />
                <Terminal v-else-if="note.kind === 'build_cmd' || note.kind === 'test_cmd'" aria-hidden="true" />
                <NotebookPen v-else aria-hidden="true" />
                <span class="memory-note-summary">
                  <strong :class="{ 'memory-file-name': note.kind === 'file' }">{{ noteTitle(note) }}</strong>
                  <span class="memory-note-preview">{{ note.value }}</span>
                </span>
                <ChevronDown class="memory-note-chevron" aria-hidden="true" />
              </summary>
              <div class="memory-note-detail">
                <code v-if="note.kind === 'file' && note.label">{{ note.label }}</code>
                <p>{{ note.value }}</p>
                <button v-if="note.id" type="button" class="quiet-icon memory-delete" :title="t('删除笔记')"
                  :aria-label="t('删除笔记 ') + noteTitle(note)"
                  @click="emit('delete', note.id, note.label ? noteTitle(note) : note.value.slice(0, 90), false)"><Trash2 /></button>
              </div>
            </details>
          </li>
        </ul>
      </section>
    </div>
  </div>
</template>
