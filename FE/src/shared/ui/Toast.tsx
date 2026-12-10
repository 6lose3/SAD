import { Check, CircleAlert, X } from "lucide-react";

export function Toast({
  text,
  error,
  onDismiss,
}: {
  text: string;
  error: boolean;
  onDismiss: () => void;
}) {
  return (
    <div
      className={error ? "toast toast-error" : "toast"}
      role={error ? "alert" : "status"}
    >
      {error ? <CircleAlert size={17} /> : <Check size={17} />}
      {text}
      <button className="icon-button" aria-label="关闭提示" onClick={onDismiss}>
        <X size={15} />
      </button>
    </div>
  );
}
