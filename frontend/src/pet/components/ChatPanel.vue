<script setup>
import { nextTick, ref, watch } from 'vue'

// ChatPanel 只负责对话面板的展示与输入交互；消息内容、发送与显示状态由父组件管理。
const props = defineProps({
  messages: { type: Array, default: () => [] },
  sending: { type: Boolean, default: false },
})
const emit = defineEmits(['send', 'close'])

const SUGGESTIONS = ['转个圈', '跳一下', '挥挥手', '开心', '难过', '比心']

const input = ref('')
const inputEl = ref(null)
const listEl = ref(null)

function scrollToBottom() {
  nextTick(() => {
    const element = listEl.value
    if (element) element.scrollTop = element.scrollHeight
  })
}

watch(() => props.messages.length, scrollToBottom)
watch(() => props.sending, scrollToBottom)

function send(value = input.value) {
  const text = String(value || '').trim()
  if (!text || props.sending) return
  input.value = ''
  emit('send', text)
}

function sendSuggestion(text) {
  if (props.sending) return
  input.value = text
  send()
}

function onKeydown(event) {
  if (event.key === 'Escape' && !event.isComposing) {
    event.preventDefault()
    emit('close')
    return
  }
  if (event.key !== 'Enter' || event.shiftKey) return
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  send()
}

/** focus 把焦点放到输入框（由父组件在打开面板后调用）。 */
function focus() {
  nextTick(() => inputEl.value?.focus())
}

defineExpose({ focus })
</script>

<template>
  <div id="chatCard" class="quiz-card chat-card" @keydown="onKeydown">
    <div class="chat-card__head">
      <span class="chat-card__title">和团子聊聊</span>
      <span class="chat-card__subtitle">说出想看的动作</span>
      <button type="button" class="chat-card__close" aria-label="关闭对话" title="关闭" @click="emit('close')">×</button>
    </div>
    <div ref="listEl" class="chat-card__list">
      <div v-for="(message, index) in messages" :key="index" class="chat-msg" :class="`chat-msg--${message.role}`">
        <span class="chat-msg__bubble">{{ message.text }}</span>
      </div>
      <div v-if="sending" class="chat-msg chat-msg--pet">
        <span class="chat-msg__bubble chat-msg__bubble--thinking">团子正在想…</span>
      </div>
    </div>
    <div class="chat-card__suggest">
      <button
        v-for="item in SUGGESTIONS"
        :key="item"
        type="button"
        class="chat-chip"
        :disabled="sending"
        @click="sendSuggestion(item)"
      >{{ item }}</button>
    </div>
    <div class="chat-card__input-row">
      <input
        id="chatInput"
        ref="inputEl"
        v-model="input"
        class="quiz-card__input chat-card__input"
        type="text"
        placeholder="想让我做什么动作？"
        autocomplete="off"
        :disabled="sending"
      />
      <button id="btnChatSend" class="btn btn--primary chat-card__send" type="button" :disabled="sending" @click="send()">发送</button>
    </div>
  </div>
</template>
