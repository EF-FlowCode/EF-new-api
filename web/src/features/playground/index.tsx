import { useCallback, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'
import { useMediaQuery } from '@/hooks/use-media-query'
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { ConfirmDialog } from '@/components/confirm-dialog'
import {
  PlaygroundChat,
  type PlaygroundChatRevealTarget,
} from './components/chat/playground-chat'
import {
  PlaygroundSessionList,
  PlaygroundSessionSidebar,
} from './components/chat/playground-session-sidebar'
import {
  PlaygroundInput,
  type PlaygroundSuggestion,
} from './components/input/playground-input'
import {
  useChatHandler,
  usePlaygroundConversation,
  usePlaygroundOptions,
  usePlaygroundState,
  useUnsavedEditGuard,
} from './hooks'
import type { Message } from './types'

const SIDEBAR_COLLAPSED_KEY = 'playground_sidebar_collapsed'
const WIDE_LAYOUT_QUERY = '(min-width: 1280px)'

function readSidebarCollapsed(): boolean {
  try {
    return localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === '1'
  } catch {
    return false
  }
}

export function Playground() {
  const { t } = useTranslation()
  const {
    config,
    parameterEnabled,
    messages,
    isLoadingMessages,
    models,
    groups,
    sessions,
    activeSessionId,
    systemPrompt,
    updateMessages,
    setModels,
    setGroups,
    updateConfig,
    updateParameterEnabled,
    clearMessages,
    createSession,
    switchSession,
    deleteSession,
    renameSession,
    setSystemPrompt,
  } = usePlaygroundState()

  const { sendChat, stopGeneration, isGenerating } = useChatHandler({
    config,
    parameterEnabled,
    systemPrompt,
    onMessageUpdate: updateMessages,
  })

  const {
    editingMessageKey,
    handleSendMessage,
    handleRegenerateMessage,
    handleEditMessage,
    handleEditOpenChange,
    applyEdit,
    handleDeleteMessage,
    handleSwitchVersion,
  } = usePlaygroundConversation({
    messages,
    updateMessages,
    sendChat,
  })

  const { isLoadingModels, modelIssue, retryOptions } = usePlaygroundOptions({
    currentGroup: config.group,
    currentModel: config.model,
    setGroups,
    setModels,
    updateConfig,
  })

  // 点示例只填进输入框，由用户改完再发送
  const [suggestion, setSuggestion] = useState<PlaygroundSuggestion | null>(
    null
  )

  const [sidebarCollapsed, setSidebarCollapsed] = useState(readSidebarCollapsed)
  const [sessionsSheetOpen, setSessionsSheetOpen] = useState(false)
  // ≥1280px 才在页面里展开会话列表；更窄时用浮层，不挤占对话区宽度
  const isWide = useMediaQuery(WIDE_LAYOUT_QUERY)
  const [revealTarget, setRevealTarget] =
    useState<PlaygroundChatRevealTarget | null>(null)
  const revealCursorRef = useRef<{ sessionId: string; index: number } | null>(
    null
  )

  const handleSidebarCollapsedChange = (collapsed: boolean) => {
    setSidebarCollapsed(collapsed)
    try {
      localStorage.setItem(SIDEBAR_COLLAPSED_KEY, collapsed ? '1' : '0')
    } catch {
      /* ignore */
    }
  }

  const handleExpandSidebar = () => {
    if (isWide) {
      handleSidebarCollapsedChange(false)
    } else {
      setSessionsSheetOpen(true)
    }
  }

  const [hasUnsavedEdit, setHasUnsavedEdit] = useState(false)
  const closeEditor = useCallback(
    () => handleEditOpenChange(false),
    [handleEditOpenChange]
  )
  const editGuard = useUnsavedEditGuard({
    isEditing: editingMessageKey !== null,
    hasUnsavedChanges: hasUnsavedEdit,
    closeEditor,
  })

  const handleClearMessages = () => {
    editGuard.runGuarded(() => {
      clearMessages()
      toast.success(t('Conversation cleared'))
    })
  }

  // 裁剪会删掉正在编辑的那条消息时才需要关闭编辑器
  const handleTrimMessages = (nextMessages: Message[]) => {
    if (
      editingMessageKey &&
      !nextMessages.some((message) => message.key === editingMessageKey)
    ) {
      editGuard.runGuarded(() => updateMessages(nextMessages))
      return
    }
    updateMessages(nextMessages)
  }

  const handleCreateSession = () => {
    editGuard.runGuarded(() => {
      revealCursorRef.current = null
      setRevealTarget(null)
      createSession()
    })
  }

  // Opening the same search result again moves on to the next match.
  const revealMatch = (sessionId: string, messageKeys: string[]) => {
    if (messageKeys.length === 0) return
    const cursor = revealCursorRef.current
    const index =
      cursor?.sessionId === sessionId
        ? (cursor.index + 1) % messageKeys.length
        : 0
    revealCursorRef.current = { sessionId, index }
    setRevealTarget((previous) => ({
      messageKey: messageKeys[index],
      nonce: (previous?.nonce ?? 0) + 1,
    }))
  }

  const handleSwitchSession = (id: string, matchingMessageKeys: string[]) => {
    if (id === activeSessionId) {
      revealMatch(id, matchingMessageKeys)
      return
    }
    editGuard.runGuarded(() => {
      revealCursorRef.current = null
      setRevealTarget(null)
      switchSession(id)
      revealMatch(id, matchingMessageKeys)
    })
  }

  const handleDeleteSession = (id: string) => {
    if (id === activeSessionId) {
      editGuard.runGuarded(() => deleteSession(id))
      return
    }
    deleteSession(id)
  }

  const sessionListProps = {
    sessions,
    activeSessionId,
    disabled: isGenerating,
    onCreate: handleCreateSession,
    onSwitch: handleSwitchSession,
    onRename: renameSession,
    onDelete: handleDeleteSession,
  }

  return (
    <div className='relative flex size-full min-h-0 overflow-hidden'>
      <PlaygroundSessionSidebar
        {...sessionListProps}
        collapsed={sidebarCollapsed}
        onCollapse={() => handleSidebarCollapsedChange(true)}
        onExpand={handleExpandSidebar}
      />

      <Sheet onOpenChange={setSessionsSheetOpen} open={sessionsSheetOpen}>
        <SheetContent className='flex w-72 flex-col gap-0 p-0' side='left'>
          <SheetHeader className='border-border/60 border-b'>
            <SheetTitle>{t('Conversations')}</SheetTitle>
          </SheetHeader>
          <PlaygroundSessionList
            {...sessionListProps}
            onNavigate={() => setSessionsSheetOpen(false)}
          />
        </SheetContent>
      </Sheet>

      <div className='relative flex min-w-0 flex-1 flex-col overflow-hidden'>
        {/* Full-width scroll container: scrolling works even over side whitespace */}
        <div className='flex min-h-0 flex-1 flex-col overflow-hidden'>
          <PlaygroundChat
            key={activeSessionId}
            messages={messages}
            isLoadingMessages={isLoadingMessages}
            onRegenerateMessage={handleRegenerateMessage}
            onEditMessage={handleEditMessage}
            onDeleteMessage={handleDeleteMessage}
            onSwitchVersion={handleSwitchVersion}
            onSelectPrompt={(text) =>
              setSuggestion((previous) => ({
                text,
                id: (previous?.id ?? 0) + 1,
              }))
            }
            isGenerating={isGenerating}
            editingKey={editingMessageKey}
            onCancelEdit={handleEditOpenChange}
            onSaveEdit={(newContent) => applyEdit(newContent, false)}
            onSaveEditAndSubmit={(newContent) => applyEdit(newContent, true)}
            revealTarget={revealTarget}
            onUnsavedEditChange={setHasUnsavedEdit}
          />
        </div>

        {/* Input area: center content and constrain to the same container width */}
        <div className='mx-auto w-full max-w-4xl'>
          <PlaygroundInput
            config={config}
            disabled={isGenerating}
            groups={groups}
            groupValue={config.group}
            isGenerating={isGenerating}
            isModelLoading={isLoadingModels}
            modelIssue={modelIssue}
            onRetryModels={retryOptions}
            suggestion={suggestion}
            modelValue={config.model}
            models={models}
            onGroupChange={(value) => updateConfig('group', value)}
            onConfigChange={updateConfig}
            onClearMessages={handleClearMessages}
            onModelChange={(value) => updateConfig('model', value)}
            onOpenSessions={() => setSessionsSheetOpen(true)}
            onParameterEnabledChange={updateParameterEnabled}
            onStop={stopGeneration}
            onSubmit={handleSendMessage}
            onSystemPromptChange={setSystemPrompt}
            parameterEnabled={parameterEnabled}
            systemPrompt={systemPrompt}
            hasMessages={messages.length > 0}
            messages={messages}
            onTrimMessages={handleTrimMessages}
          />
        </div>
      </div>

      <ConfirmDialog
        cancelBtnText={t('Stay')}
        confirmText={t('Leave')}
        desc={t('You have unsaved changes. Are you sure you want to leave?')}
        destructive
        handleConfirm={editGuard.confirmLeave}
        onOpenChange={(open) => {
          if (!open) editGuard.stay()
        }}
        open={editGuard.isConfirmOpen}
        title={t('Unsaved changes')}
      />
    </div>
  )
}
