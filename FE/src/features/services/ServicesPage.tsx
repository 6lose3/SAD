import { useEffect, useState } from "react";
import { CheckCircle2, ExternalLink, LockKeyhole } from "lucide-react";
import { Empty } from "../../shared/ui/Empty";
import { Modal } from "../../shared/ui/Modal";
import { PageHeading } from "../../shared/ui/PageHeading";
import { SaveButton } from "../../shared/ui/SaveButton";
import { SearchBox } from "../../shared/ui/SearchBox";
import { ServiceIcon } from "./ServiceIcon";
import { Toggle } from "../../shared/ui/Toggle";
import { ApiError } from "../../shared/api/errors";
import { type Service } from "./types";

type Props = {
  services: Service[];
  setAgentService: (id: string, enabled: boolean) => Promise<void>;
  toast: (message: string, error?: boolean) => void;
  recordFeedback: (service: string, content: string) => void;
  selectedId: string | null;
  onCloseDetail: () => void;
};

export default function ServicesPage({
  services,
  setAgentService,
  toast,
  recordFeedback,
  selectedId,
  onCloseDetail,
}: Props) {
  const [search, setSearch] = useState("");
  const [detail, setDetail] = useState<string | null>(null);
  const [feedback, setFeedback] = useState(false);
  const [saving, setSaving] = useState(false);
  useEffect(() => {
    setDetail(selectedId);
  }, [selectedId]);
  const selected = services.find((service) => service.id === detail);
  const filtered = services.filter((service) =>
    (service.name + service.description)
      .toLowerCase()
      .includes(search.toLowerCase()),
  );

  function closeDetail() {
    setDetail(null);
    setFeedback(false);
    onCloseDetail();
  }

  async function toggleAgentService(service: Service, closeOnSuccess = false) {
    setSaving(true);
    try {
      await setAgentService(service.id, !service.agentEnabled);
      if (closeOnSuccess) closeDetail();
    } catch (reason) {
      toast(
        reason instanceof ApiError
          ? reason.fault.message
          : "无法保存聊天工具设置。",
        true,
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="page-container">
      <PageHeading
        title="MCP 服务"
        description="选择聊天助手可以使用的校园工具，设置对下一条消息生效。"
      />
      <div className="filter-row">
        <SearchBox
          value={search}
          onChange={setSearch}
          placeholder="搜索校园服务…"
        />
      </div>
      {filtered.length ? (
        <div className="service-grid">
          {filtered.map((service) => (
            <article className="service-card" key={service.id}>
              <div className="service-card-top">
                <ServiceIcon icon={service.icon} color={service.color} />
              </div>
              <button
                className="service-title"
                onClick={() => setDetail(service.id)}
              >
                <h3>{service.name}</h3>
              </button>
              <p>{service.description}</p>
              <div className="service-card-bottom">
                <Toggle
                  label={`允许聊天使用${service.name}`}
                  checked={service.agentEnabled}
                  disabled={saving}
                  onChange={() =>
                    service.agentEnabled
                      ? void toggleAgentService(service)
                      : setDetail(service.id)
                  }
                />
              </div>
            </article>
          ))}
        </div>
      ) : (
        <Empty title="未找到服务" description="试试其他关键词。" />
      )}
      {selected && (
        <Modal title={selected.name} onClose={closeDetail} wide>
          <div className="service-detail-intro">
            <ServiceIcon icon={selected.icon} color={selected.color} />
            <p>{selected.description}</p>
          </div>
          <h4>可用功能</h4>
          <div className="tool-list">
            {selected.tools.map((tool) => (
              <span key={tool}>
                <CheckCircle2 size={15} />
                {tool}
              </span>
            ))}
          </div>
          <div className="permission-box">
            <LockKeyhole size={19} />
            <div>
              <strong>访问范围</strong>
              <p>{selected.permission}</p>
            </div>
          </div>
          {feedback ? (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                recordFeedback(
                  selected.name,
                  String(new FormData(event.currentTarget).get("feedback")),
                );
                toast("反馈已记录");
                setFeedback(false);
              }}
            >
              <label className="field">
                问题描述
                <textarea
                  name="feedback"
                  required
                  minLength={5}
                  placeholder="请描述遇到的问题或过期的信息…"
                />
              </label>
              <SaveButton>提交反馈</SaveButton>
            </form>
          ) : (
            <button className="text-link" onClick={() => setFeedback(true)}>
              反馈服务问题
              <ExternalLink size={13} />
            </button>
          )}
          <div className="modal-footer">
            <button
              className="button primary"
              disabled={saving}
              onClick={() => void toggleAgentService(selected, true)}
            >
              {selected.agentEnabled ? "关闭聊天使用" : "允许聊天使用"}
            </button>
          </div>
        </Modal>
      )}
    </div>
  );
}
