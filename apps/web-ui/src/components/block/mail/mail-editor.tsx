import {
  boldExtension,
  createEditorSystem,
  historyExtension,
  htmlExtension,
  italicExtension,
  listExtension,
  markdownExtension,
  RichText,
  strikethroughExtension,
  underlineExtension,
} from '@lexkit/editor'
import { cn } from '@montara-mail/shared/lib/utils'
import { Button } from '@montara-mail/shared/ui/button'
import { $createParagraphNode, $createTextNode, $getRoot } from 'lexical'
import {
  Bold,
  File as FileIcon,
  Italic,
  List,
  ListOrdered,
  Loader2,
  Paperclip,
  Send,
  Strikethrough,
  Underline,
  X,
} from 'lucide-react'
import React from 'react'
import { toast } from 'sonner'

import Hint from '@/components/block/common/hint'
import { attachmentProblem, formatBytes } from '@/lib/api/dtos/mail/attachments'

// Lexical and LexKit are large; the reply and compose views load this module only when opened.

const extensions = [
  boldExtension,
  italicExtension,
  underlineExtension,
  strikethroughExtension,
  listExtension,
  historyExtension,
  markdownExtension,
  htmlExtension,
] as const

const { Provider, useEditor } = createEditorSystem<typeof extensions>()

// Tailwind's preflight strips list and text styles, so Lexical's nodes get them back here.
const theme = {
  list: { ul: 'list-disc pl-5', ol: 'list-decimal pl-5' },
  text: {
    bold: 'font-semibold',
    italic: 'italic',
    underline: 'underline',
    strikethrough: 'line-through',
  },
}

/** A mail ready to send: Markdown for the text part, HTML for the formatted one. */
export type Reply = { text: string; html: string }

/** An unsent mail: the Lexical state, so formatting survives, its text for a one-line view, and the mail it would send. */
export type Draft = Reply & { state: string; preview: string }

type MailEditorProps = {
  /** A saved draft, or HTML or text to start from (a picked suggestion). A new object reloads it. */
  initial: { state?: string; html?: string; text?: string }
  onSend: (reply: Reply) => void
  /** Cancel or Escape, with what was written so far (null when empty). */
  onCancel: (draft: Draft | null) => void
  /** True while the mail is on its way; sending is off meanwhile. */
  sending?: boolean
  placeholder?: string
  cancelLabel?: string
  /** Above the text, e.g. the recipients. */
  header?: React.ReactNode
  /** First in the bottom bar, before the formatting buttons, e.g. the AI toggle. */
  leading?: React.ReactNode
  /** Between the text and the bottom bar, e.g. the AI panel; inside the editor, so it can read the text. */
  aside?: React.ReactNode
  /** Fill the parent's height, the text growing to meet the bottom bar (compose). */
  fill?: boolean
  /** Files to send along; with onAttachmentsChange, the bar gets an attach button. */
  attachments?: File[]
  onAttachmentsChange?: (files: File[]) => void
  /** Set to a function that reads what was written so far, for a parent that closes the editor itself. */
  snapshotRef?: React.RefObject<(() => Draft | null) | null>
}

/** The files picked so far, each removable. */
function AttachmentList({ files, onChange }: { files: File[]; onChange: (files: File[]) => void }) {
  return (
    <ul className="flex flex-wrap gap-2" aria-label="Attachments">
      {files.map((file, i) => (
        <li
          key={`${file.name}-${file.size}-${i}`}
          className="bg-muted flex h-7 max-w-64 items-center gap-2 rounded-lg border px-2.5 py-1.5"
        >
          <FileIcon className="text-accent-soft size-3.5 shrink-0" aria-hidden />
          <span className="text-muted-foreground min-w-0 truncate font-mono text-[0.71875rem]">
            {file.name}
          </span>
          <span className="text-ink-3 shrink-0 font-mono text-[0.71875rem]">
            {formatBytes(file.size)}
          </span>
          <Hint label="Remove">
            <button
              type="button"
              aria-label={`Remove ${file.name}`}
              className="text-muted-foreground hover:text-foreground ml-1 rounded p-1"
              onClick={() => onChange(files.filter((_, j) => j !== i))}
            >
              <X className="size-3.5" />
            </button>
          </Hint>
        </li>
      ))}
    </ul>
  )
}

function EditorBody({
  initial,
  onSend,
  onCancel,
  sending,
  placeholder = 'Write your message...',
  cancelLabel = 'Cancel',
  header,
  leading,
  aside,
  fill,
  attachments = [],
  onAttachmentsChange,
  snapshotRef,
}: MailEditorProps) {
  const fileInput = React.useRef<HTMLInputElement>(null)
  const attach = (picked: FileList | null) => {
    if (!picked?.length || !onAttachmentsChange) return
    const next = [...attachments, ...Array.from(picked)]
    const problem = attachmentProblem(next)
    if (problem) toast.error(problem)
    else onAttachmentsChange(next)
  }
  const { commands, activeStates, lexical: editor } = useEditor()
  const [empty, setEmpty] = React.useState(!(initial.state || initial.html || initial.text))

  // Load the draft or the starting text, then put the caret at the end.
  React.useEffect(() => {
    if (!editor) return
    if (initial.state) {
      editor.setEditorState(editor.parseEditorState(initial.state))
    } else if (initial.html) {
      void commands.importFromHTML(initial.html, { preventFocus: true })
    } else if (initial.text) {
      const text = initial.text
      editor.update(() => {
        $getRoot()
          .clear()
          .append($createParagraphNode().append($createTextNode(text)))
      })
    }
    editor.focus(undefined, { defaultSelection: 'rootEnd' })
    return editor.registerUpdateListener(({ editorState }) =>
      editorState.read(() => setEmpty($getRoot().getTextContent().trim() === ''))
    )
    // The editor's commands are a new object on every render.
    // oxlint-disable-next-line react-hooks/exhaustive-deps
  }, [editor, initial])

  const exportMail = (): Reply => ({
    text: commands.exportToMarkdown(),
    html: commands.exportToHTML(),
  })
  const snapshot = (): Draft | null => {
    if (!editor) return null
    const state = editor.getEditorState()
    const preview = state.read(() => $getRoot().getTextContent().trim())
    return preview ? { ...exportMail(), state: JSON.stringify(state.toJSON()), preview } : null
  }
  React.useImperativeHandle(snapshotRef, () => snapshot)

  const cancel = () => onCancel(snapshot())

  const send = () => {
    if (!empty && !sending) onSend(exportMail())
  }

  const format = [
    { label: 'Bold', icon: Bold, active: activeStates.bold, run: commands.toggleBold },
    { label: 'Italic', icon: Italic, active: activeStates.italic, run: commands.toggleItalic },
    {
      label: 'Underline',
      icon: Underline,
      active: activeStates.underline,
      run: commands.toggleUnderline,
    },
    {
      label: 'Strikethrough',
      icon: Strikethrough,
      active: activeStates.strikethrough,
      run: commands.toggleStrikethrough,
    },
    {
      label: 'Bullet list',
      icon: List,
      active: activeStates.unorderedList,
      run: commands.toggleUnorderedList,
    },
    {
      label: 'Numbered list',
      icon: ListOrdered,
      active: activeStates.orderedList,
      run: commands.toggleOrderedList,
    },
  ]

  return (
    // Catches Cmd/Ctrl+Enter and Escape as they bubble up from the editor and fields.
    // oxlint-disable-next-line jsx-a11y/no-static-element-interactions
    <div
      className={cn('flex flex-col gap-3', fill && 'h-full')}
      onKeyDown={(event) => {
        if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) send()
        if (event.key === 'Escape') cancel()
      }}
    >
      {header}
      {/* Placed by hand: richTextExtension would render it after the footer. */}
      <RichText
        placeholder={placeholder}
        classNames={{
          container: cn('relative', fill && 'min-h-0 flex-1'),
          contentEditable: cn(
            'overflow-y-auto py-1 text-sm leading-relaxed outline-none',
            fill ? 'h-full' : 'max-h-80 min-h-32'
          ),
          // Same padding, size and line height as the text, so the hint sits
          // exactly where the first typed line and the caret appear.
          placeholder:
            'text-muted-foreground pointer-events-none absolute inset-x-0 top-0 truncate py-1 text-sm leading-relaxed select-none',
        }}
        // LexKit sets top, left and color inline, which would beat the
        // classes above; undefined drops them.
        styles={{ placeholder: { top: undefined, left: undefined, color: undefined } }}
      />
      {attachments.length > 0 && onAttachmentsChange && (
        <AttachmentList files={attachments} onChange={onAttachmentsChange} />
      )}
      {aside}
      {/* The tools stay on one line and scroll sideways when the pane is
          narrow; Cancel and Send wrap below them instead of a lone icon. */}
      <div className="flex flex-wrap items-center gap-x-1 gap-y-2">
        <div className="-m-[0.1875rem] flex max-w-[calc(100%+0.375rem)] min-w-0 items-center gap-1 overflow-x-auto p-[0.1875rem] *:shrink-0 [scrollbar-width:none]">
          {leading && <div className="mr-2 shrink-0">{leading}</div>}
          {onAttachmentsChange && (
            <>
              <Hint label="Attach files">
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  className="text-muted-foreground bg-muted hover:bg-accent size-[1.625rem] rounded-[0.4375rem] shadow-none [&_svg]:size-3"
                  aria-label="Attach files"
                  onClick={() => fileInput.current?.click()}
                >
                  <Paperclip />
                </Button>
              </Hint>
              <input
                ref={fileInput}
                type="file"
                multiple
                hidden
                onChange={(e) => {
                  attach(e.target.files)
                  // Picking the same file again must fire change again.
                  e.target.value = ''
                }}
              />
            </>
          )}
          {format.map((item) => (
            <Hint key={item.label} label={item.label}>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                className={cn(
                  'text-muted-foreground bg-muted hover:bg-accent size-[1.625rem] rounded-[0.4375rem] shadow-none [&_svg]:size-3',
                  item.active && 'bg-accent text-foreground'
                )}
                aria-label={item.label}
                aria-pressed={item.active}
                onClick={() => item.run()}
              >
                <item.icon />
              </Button>
            </Hint>
          ))}
        </div>
        <div className="ml-auto flex shrink-0 items-center gap-2">
          <Button
            type="button"
            variant="outline"
            className="text-muted-foreground hover:text-foreground h-[1.875rem] rounded-lg border-border bg-transparent px-3 text-[0.78125rem] font-semibold shadow-none"
            onClick={cancel}
            title="Esc"
          >
            {cancelLabel}
          </Button>
          <Button
            type="button"
            title="Send (Ctrl+Enter)"
            aria-busy={sending}
            disabled={empty || sending}
            className="h-[1.875rem] gap-1.5 rounded-lg px-3.5 text-[0.78125rem] font-semibold"
            onClick={send}
          >
            {sending ? (
              <Loader2 className="animate-spin motion-reduce:animate-none" />
            ) : (
              <Send className="size-3" aria-hidden />
            )}
            Send
          </Button>
        </div>
      </div>
    </div>
  )
}

/** The rich-text mail editor: LexKit's provider around the optional header, the text and the bottom bar. */
export default function MailEditor(props: MailEditorProps) {
  return (
    <Provider extensions={extensions} config={{ theme }}>
      <EditorBody {...props} />
    </Provider>
  )
}
