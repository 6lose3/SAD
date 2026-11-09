import type { ReactNode } from "react";
import { Check } from "lucide-react";

export function SaveButton({
  children = "保存设置",
}: {
  children?: ReactNode;
}) {
  return (
    <button className="button primary" type="submit">
      <Check size={16} />
      {children}
    </button>
  );
}
