import {
  ArrowRight,
  Clock3,
  GraduationCap,
  MessageSquare,
  ShieldCheck,
} from "lucide-react";
import { Modal } from "../shared/ui/Modal";

export default function AboutDialog({ onClose }: { onClose: () => void }) {
  return (
    <Modal
      title="济事通 · 和你的校园，聊一聊"
      subtitle="面向同济学生的对话式校园智能助手"
      onClose={() => onClose()}
    >
      <p className="detail-description">
        用自然语言连接课表、Canvas、图书馆和校园信息，把分散的校园服务，变成一次自然的对话。
      </p>
      <div className="about-features">
        <span>
          <MessageSquare size={18} />
          统一对话入口
        </span>
        <span>
          <ShieldCheck size={18} />
          权限透明可控
        </span>
        <span>
          <Clock3 size={18} />
          定时提醒与订阅
        </span>
        <span>
          <GraduationCap size={18} />
          校园 MCP 共建
        </span>
      </div>
      <div className="modal-footer">
        <button className="button primary" onClick={() => onClose()}>
          开始探索
          <ArrowRight size={15} />
        </button>
      </div>
    </Modal>
  );
}
