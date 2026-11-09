import { ArrowRight } from "lucide-react";
import { Modal } from "../../shared/ui/Modal";
import type { Page } from "../../shared/types/navigation";

type Props = {
  addNotice: (title: string, body: string, target: Page) => void;
  toast: (message: string) => void;
  onClose: () => void;
};

export default function FeedbackDialog({ addNotice, toast, onClose }: Props) {
  return (
    <Modal
      title="你的建议，让济事通更好"
      subtitle="反馈会保存在你的服务器工作空间中。"
      onClose={() => onClose()}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          const data = new FormData(event.currentTarget);
          addNotice(
            "你的反馈已记录",
            String(data.get("content")),
            "notifications",
          );
          onClose();
          toast("反馈已保存");
        }}
      >
        <label className="field">
          反馈内容
          <textarea
            name="content"
            required
            minLength={5}
            placeholder="遇到了什么问题，或希望增加什么能力？"
            rows={5}
          />
        </label>
        <div className="modal-footer">
          <button className="button primary" type="submit">
            记录反馈
            <ArrowRight size={15} />
          </button>
        </div>
      </form>
    </Modal>
  );
}
