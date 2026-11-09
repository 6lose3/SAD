import { Modal } from "../../shared/ui/Modal";

type Props = {
  conversationId: string;
  deleting: boolean;
  removeConversation: (id: string, onSuccess: () => void) => void;
  toast: (message: string) => void;
  onClose: () => void;
};

export default function DeleteConversationDialog({
  conversationId,
  deleting,
  removeConversation,
  toast,
  onClose,
}: Props) {
  return (
    <Modal
      title="删除这段对话？"
      subtitle="删除后无法恢复，其他对话和任务不受影响。"
      onClose={() => onClose()}
    >
      <div className="modal-footer">
        <button className="button" onClick={() => onClose()}>
          保留对话
        </button>
        <button
          className="button danger solid"
          disabled={deleting}
          onClick={() => {
            removeConversation(conversationId, () => {
              onClose();
              toast("对话已删除");
            });
          }}
        >
          确认删除
        </button>
      </div>
    </Modal>
  );
}
