import { useEffect, useState } from "react";
import {
  CheckCircle2,
  ExternalLink,
  LockKeyhole,
  ShieldCheck,
} from "lucide-react";
import { Empty } from "../../shared/ui/Empty";
import { Modal } from "../../shared/ui/Modal";
import { PageHeading } from "../../shared/ui/PageHeading";
import { SaveButton } from "../../shared/ui/SaveButton";
import { SearchBox } from "../../shared/ui/SearchBox";
import { ServiceIcon } from "./ServiceIcon";
import { Toggle } from "../../shared/ui/Toggle";
import { type Service } from "./types";

type Props = {
  services: Service[];
  toggleService: (id: string) => void;
  toast: (s: string) => void;
  recordFeedback: (service: string, content: string) => void;
  selectedId: string | null;
  onCloseDetail: () => void;
};

export default function ServicesPage({
  services,
  toggleService,
  toast,
  recordFeedback,
  selectedId,
  onCloseDetail,
}: Props) {
  const [search, setSearch] = useState("");
  const [tab, setTab] = useState("服务广场");
  const [detail, setDetail] = useState<string | null>(null);
  const [feedback, setFeedback] = useState(false);
  useEffect(() => {
    setDetail(selectedId);
  }, [selectedId]);
  const selected = services.find((service) => service.id === detail);
  const enabled = services.filter((service) => service.enabled);
  const filtered = (tab === "我的服务" ? enabled : services).filter((service) =>
    (service.name + service.description + service.author)
      .toLowerCase()
      .includes(search.toLowerCase()),
  );
  const noEnabledServices = tab === "我的服务" && !enabled.length;

  function closeDetail() {
    setDetail(null);
    setFeedback(false);
    onCloseDetail();
  }

  return (
    <div className="page-container">
      <PageHeading title="MCP 服务" description="浏览济事通提供的校园工具。" />
      <div className="tabs">
        <button
          className={tab === "服务广场" ? "active" : ""}
          onClick={() => setTab("服务广场")}
        >
          服务广场 <span>{services.length}</span>
        </button>
        <button
          className={tab === "我的服务" ? "active" : ""}
          onClick={() => setTab("我的服务")}
        >
          我的服务 <span>{enabled.length}</span>
        </button>
      </div>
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
                <ShieldCheck size={15} />
              </button>
              <p>{service.description}</p>
              <div className="service-tags">
                <span>{service.category}</span>
              </div>
              <div className="service-card-bottom">
                <span>{service.author}</span>
                <Toggle
                  label={`启用${service.name}`}
                  checked={service.enabled}
                  onChange={() =>
                    service.enabled
                      ? toggleService(service.id)
                      : setDetail(service.id)
                  }
                />
              </div>
            </article>
          ))}
        </div>
      ) : (
        <Empty
          title={noEnabledServices ? "还没有启用服务" : "未找到服务"}
          description={
            noEnabledServices
              ? "可以在服务广场查看并启用服务。"
              : "试试其他关键词。"
          }
        />
      )}
      {selected && (
        <Modal title={selected.name} onClose={closeDetail} wide>
          <div className="service-detail-intro">
            <ServiceIcon icon={selected.icon} color={selected.color} />
            <div>
              <strong>{selected.author}</strong>
              <p>{selected.category}</p>
            </div>
          </div>
          <p className="detail-description">{selected.description}</p>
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
              onClick={() => {
                toggleService(selected.id);
                closeDetail();
              }}
            >
              {selected.enabled ? "停用服务" : "启用服务"}
            </button>
          </div>
        </Modal>
      )}
    </div>
  );
}
