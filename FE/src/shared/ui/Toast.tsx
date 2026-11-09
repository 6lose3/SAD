import { Check, X } from "lucide-react";

export function Toast({
  text,
  onDismiss,
}: {
  text: string;
  onDismiss: () => void;
}) {
  return (
    <div className="toast" role="status">
      <Check size={17} />
      {text}
      <button className="icon-button" aria-label="关闭提示" onClick={onDismiss}>
        <X size={15} />
      </button>
    </div>
  );
}
