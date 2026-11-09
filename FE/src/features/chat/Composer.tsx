import {
  useRef,
  type Dispatch,
  type RefObject,
  type SetStateAction,
} from "react";
import {
  ArrowUp,
  ChevronDown,
  FileText,
  Plus,
  Settings2,
  Square,
  X,
} from "lucide-react";

type Props = {
  input: string;
  setInput: (value: string) => void;
  send: () => void;
  busy: boolean;
  disabled: boolean;
  stop: () => void;
  activeModel: string;
  openServices: () => void;
  attachments: string[];
  setAttachments: Dispatch<SetStateAction<string[]>>;
  textareaRef: RefObject<HTMLTextAreaElement | null>;
};

export default function Composer({
  input,
  setInput,
  send,
  busy,
  disabled,
  stop,
  activeModel,
  openServices,
  attachments,
  setAttachments,
  textareaRef,
}: Props) {
  const attachmentRef = useRef<HTMLInputElement>(null);

  return (
    <div className="composer">
      <textarea
        ref={textareaRef}
        aria-label="输入校园问题"
        placeholder="向济事通提问"
        maxLength={4000}
        value={input}
        onChange={(event) => setInput(event.target.value)}
        onKeyDown={(event) => {
          if (
            event.key === "Enter" &&
            !event.shiftKey &&
            !event.nativeEvent.isComposing
          ) {
            event.preventDefault();
            if (!disabled) send();
          }
        }}
      />
      <div className="attachment-chips">
        {attachments.map((name, index) => (
          <span key={`${name}-${index}`}>
            <FileText size={13} />
            {name}
            <button
              aria-label={`移除附件${name}`}
              onClick={() =>
                setAttachments((current) =>
                  current.filter((_, itemIndex) => index !== itemIndex),
                )
              }
            >
              <X size={12} />
            </button>
          </span>
        ))}
      </div>
      <div className="composer-toolbar">
        <div className="composer-tools">
          <input
            ref={attachmentRef}
            hidden
            type="file"
            multiple
            onChange={(event) => {
              if (event.target.files) {
                setAttachments((current) =>
                  [
                    ...current,
                    ...Array.from(event.target.files!).map((file) => file.name),
                  ].slice(0, 5),
                );
              }
              event.target.value = "";
            }}
          />
          <button
            className="icon-button"
            title="添加附件名称预览（不读取内容）"
            aria-label="添加附件名称预览"
            onClick={() => attachmentRef.current?.click()}
          >
            <Plus size={21} />
          </button>
          <button className="tools-button" onClick={openServices}>
            <Settings2 size={18} />
            <span>工具</span>
            <ChevronDown size={12} />
          </button>
        </div>
        <div className="composer-actions">
          <span className="muted" aria-label="当前模型">
            {activeModel}
          </span>
          {busy ? (
            <button
              className="send-button"
              aria-label="停止生成"
              onClick={stop}
              disabled={disabled}
            >
              <Square size={15} fill="currentColor" />
            </button>
          ) : (
            <button
              className="send-button"
              aria-label="发送问题"
              disabled={disabled || !input.trim()}
              onClick={send}
            >
              <ArrowUp size={20} />
            </button>
          )}
        </div>
      </div>
    </div>
  );
}
