import { MESSAGE_ROLES } from '../../constants'
import type { Message, MessageAttachment } from '../../types'
import {
  createLoadingAssistantMessage,
  createMessageVersion,
  createUserMessage,
  getCurrentVersion,
  getMessageContent,
  updateCurrentVersionContent,
} from './message-utils'
import {
  appendRegeneratedVersion,
  pruneUnansweredUserVersions,
  showUserVersion,
  switchMessageVersion,
} from './message-version-utils'

type ApplyMessageEditResult = {
  messages: Message[]
  shouldSend: boolean
}

type ChatMessageRenderState = {
  alwaysShowActions: boolean
  content: string
  isEditing: boolean
}

export function appendUserMessagePair(
  messages: Message[],
  content: string,
  attachments: MessageAttachment[] = []
): Message[] {
  const submittedAt = Date.now()
  const userMessage = createUserMessage(content, submittedAt, attachments)

  return [
    ...messages,
    userMessage,
    createLoadingAssistantMessage(
      submittedAt,
      getCurrentVersion(userMessage).id
    ),
  ]
}

/**
 * Id of the shown version of `messages[index]` when it is a user message.
 */
function getUserVersionIdAt(
  messages: Message[],
  index: number
): string | undefined {
  const message = messages[index]
  return message?.from === MESSAGE_ROLES.USER
    ? getCurrentVersion(message).id
    : undefined
}

/**
 * Regenerate an answer. The new answer is added as another version of the
 * assistant message so earlier answers stay available; later messages are
 * dropped because they were based on the old answer.
 */
export function createRegeneratedMessages(
  messages: Message[],
  messageKey: string
): Message[] | null {
  const messageIndex = messages.findIndex(
    (message) => message.key === messageKey
  )

  if (messageIndex === -1) {
    return null
  }

  const message = messages[messageIndex]

  if (message.from === MESSAGE_ROLES.USER) {
    const answer = messages[messageIndex + 1]
    const parentId = getCurrentVersion(message).id
    const nextAnswer =
      answer?.from === MESSAGE_ROLES.ASSISTANT
        ? appendRegeneratedVersion(answer, Date.now(), parentId)
        : createLoadingAssistantMessage(Date.now(), parentId)
    return [
      ...messages.slice(0, messageIndex),
      pruneUnansweredUserVersions(message, nextAnswer),
      nextAnswer,
    ]
  }

  if (message.from === MESSAGE_ROLES.ASSISTANT) {
    const nextAnswer = appendRegeneratedVersion(
      message,
      Date.now(),
      getUserVersionIdAt(messages, messageIndex - 1)
    )
    const before = messages.slice(0, messageIndex)
    const previousIndex = messageIndex - 1
    if (
      previousIndex >= 0 &&
      before[previousIndex].from === MESSAGE_ROLES.USER
    ) {
      before[previousIndex] = pruneUnansweredUserVersions(
        before[previousIndex],
        nextAnswer
      )
    }
    return [...before, nextAnswer]
  }

  return [...messages.slice(0, messageIndex), createLoadingAssistantMessage()]
}

/**
 * Show another version of an answer. When that answer replied to another
 * version of the question (edit and resend), the question switches with it.
 */
export function switchMessageVersionByKey(
  messages: Message[],
  messageKey: string,
  versionIndex: number
): Message[] {
  const messageIndex = messages.findIndex(
    (message) => message.key === messageKey
  )
  if (messageIndex === -1) return messages

  const switched = switchMessageVersion(messages[messageIndex], versionIndex)
  if (switched === messages[messageIndex]) return messages

  const parentId = switched.versions[versionIndex]?.parentId
  const previous = messages[messageIndex - 1]
  return messages.map((message, index) => {
    if (index === messageIndex) return switched
    if (
      index === messageIndex - 1 &&
      parentId !== undefined &&
      previous?.from === MESSAGE_ROLES.USER
    ) {
      return showUserVersion(message, parentId)
    }
    return message
  })
}

export function removeMessageByKey(
  messages: Message[],
  messageKey: string
): Message[] {
  return messages.filter((message) => message.key !== messageKey)
}

export function getPreviousUserMessage(
  messages: Message[],
  beforeIndex: number
): Message | null {
  for (let index = beforeIndex - 1; index >= 0; index--) {
    if (messages[index].from === MESSAGE_ROLES.USER) {
      return messages[index]
    }
  }

  return null
}

/**
 * Save an edit. Saving a user message and resending keeps the previous
 * question and its answers as a branch: the question gets a new version, the
 * answer gets a new version linked to it, and switching back to an old answer
 * version shows the question it answered (consistent with regenerate, which
 * also keeps old answers). Later messages are dropped as with regenerate.
 * Plain saves edit the shown version in place.
 */
export function applyMessageEdit(
  messages: Message[],
  messageKey: string,
  content: string,
  shouldSubmit: boolean
): ApplyMessageEditResult | null {
  const submittedAt = Date.now()
  const messageIndex = messages.findIndex(
    (message) => message.key === messageKey
  )

  if (messageIndex === -1) {
    return null
  }

  const message = messages[messageIndex]

  if (!shouldSubmit || message.from !== MESSAGE_ROLES.USER) {
    return {
      messages: messages.map((item) =>
        item.key === messageKey
          ? {
              ...updateCurrentVersionContent(item, content),
              createdAt: shouldSubmit ? submittedAt : item.createdAt,
            }
          : item
      ),
      shouldSend: false,
    }
  }

  const previousQuestionId = getCurrentVersion(message).id
  const question = createMessageVersion(content)
  const editedUser: Message = {
    ...message,
    versions: [...message.versions, question],
    activeVersion: message.versions.length,
    createdAt: submittedAt,
  }

  const answer = messages[messageIndex + 1]
  let nextAnswer: Message
  if (answer?.from === MESSAGE_ROLES.ASSISTANT) {
    // 旧数据里的回答版本没有关联：它们回答的都是编辑前的问题
    const linkedAnswer: Message = {
      ...answer,
      versions: answer.versions.map((version) =>
        version.parentId === undefined
          ? { ...version, parentId: previousQuestionId }
          : version
      ),
    }
    nextAnswer = appendRegeneratedVersion(
      linkedAnswer,
      submittedAt,
      question.id
    )
  } else {
    nextAnswer = createLoadingAssistantMessage(submittedAt, question.id)
  }

  return {
    messages: [
      ...messages.slice(0, messageIndex),
      pruneUnansweredUserVersions(editedUser, nextAnswer),
      nextAnswer,
    ],
    shouldSend: true,
  }
}

export function getEditingMessageContent(
  messages: Message[],
  editingKey?: string | null
): string {
  if (!editingKey) {
    return ''
  }

  const message = messages.find((item) => item.key === editingKey)
  return message ? getMessageContent(message) : ''
}

export function getChatMessageRenderState(
  messages: Message[],
  message: Message,
  messageIndex: number,
  editingKey?: string | null
): ChatMessageRenderState {
  return {
    alwaysShowActions:
      messageIndex === messages.length - 1 &&
      message.from === MESSAGE_ROLES.ASSISTANT,
    content: getMessageContent(message),
    isEditing: editingKey === message.key,
  }
}
