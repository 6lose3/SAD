import { useEffect, useState, type Dispatch, type SetStateAction } from "react";
import {
  ArrowRight,
  Check,
  CheckCircle2,
  ExternalLink,
  LockKeyhole,
  Plus,
  ShieldCheck,
  SlidersHorizontal,
} from "lucide-react";
import { Badge } from "../../shared/ui/Badge";
import { Empty } from "../../shared/ui/Empty";
import { Modal } from "../../shared/ui/Modal";
import { PageHeading } from "../../shared/ui/PageHeading";
import { SaveButton } from "../../shared/ui/SaveButton";
import { SearchBox } from "../../shared/ui/SearchBox";
import { Select } from "../../shared/ui/Select";
import { ServiceIcon } from "./ServiceIcon";
import { Toggle } from "../../shared/ui/Toggle";
import { type Service } from "./types";

type Props = {
  services: Service[];
  setServices: Dispatch<SetStateAction<Service[]>>;
  toggleService: (id: string) => void;
  toast: (s: string) => void;
  admin: boolean;
  recordFeedback: (service: string, content: string) => void;
  selectedId: string | null;
  onCloseDetail: () => void;
};
export default function ServicesPage({
  services,
  setServices,
  toggleService,
  toast,
  admin,
  recordFeedback,
  selectedId,
  onCloseDetail,
}: Props) {
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("全部服务");
  const [tab, setTab] = useState("服务广场");
  const [detail, setDetail] = useState<string | null>(null);
  useEffect(() => {
    setDetail(selectedId);
  }, [selectedId]);
  const [add, setAdd] = useState(false);
  const [editing, setEditing] = useState<Service | null>(null);
  const [tested, setTested] = useState(false);
  const [feedback, setFeedback] = useState(false);
  const selected = services.find((s) => s.id === detail);
  const filtered = services.filter(
    (s) =>
      (tab !== "我的服务" || s.owned || s.enabled) &&
      (tab !== "目录管理" || s.owned) &&
      (category === "全部服务" || s.category === category) &&
      (s.name + s.description + s.author)
        .toLowerCase()
        .includes(search.toLowerCase()) &&
      (tab !== "服务广场" || !s.owned || s.review === "已公开"),
  );
  function openAdd(s?: Service) {
    setEditing(s || null);
    setTested(false);
    setAdd(true);
  }
  return (
    <div className="page-container">
      <PageHeading
        title="MCP 服务"
        description="发现和管理你的校园工具。"
        action={
          <button className="button primary" onClick={() => openAdd()}>
            <Plus size={17} />
            接入 MCP 服务
          </button>
        }
      />
      <div className="tabs">
        <button
          className={tab === "服务广场" ? "active" : ""}
          onClick={() => setTab("服务广场")}
        >
          服务广场{" "}
          <span>
            {services.filter((s) => !s.owned || s.review === "已公开").length}
          </span>
        </button>
        <button
          className={tab === "我的服务" ? "active" : ""}
          onClick={() => setTab("我的服务")}
        >
          我的服务{" "}
          <span>{services.filter((s) => s.enabled || s.owned).length}</span>
        </button>
        {admin && (
          <button
            className={tab === "目录管理" ? "active" : ""}
            onClick={() => setTab("目录管理")}
          >
            目录管理
          </button>
        )}
      </div>
      <div className="filter-row">
        <div className="filter-pills">
          {["全部服务", "学习教务", "校园生活", "校园资讯", "效率工具"].map(
            (c) => (
              <button
                key={c}
                className={category === c ? "active" : ""}
                onClick={() => setCategory(c)}
              >
                {c}
              </button>
            ),
          )}
        </div>
        <SearchBox
          value={search}
          onChange={setSearch}
          placeholder="搜索校园服务…"
        />
      </div>
      <div className="results-caption">
        <span>共 {filtered.length} 项服务</span>
        <span>
          <SlidersHorizontal size={13} /> 按推荐排序
        </span>
      </div>
      {filtered.length ? (
        <div className="service-grid">
          {filtered.map((s) => (
            <article className="service-card" key={s.id}>
              <div className="service-card-top">
                <ServiceIcon icon={s.icon} color={s.color} />
                <Badge color={s.health === "正常" ? "green" : "orange"}>
                  <span className="status-dot" />
                  {s.health === "正常" ? "运行正常" : s.health}
                </Badge>
              </div>
              <button className="service-title" onClick={() => setDetail(s.id)}>
                <h3>{s.name}</h3>
                {s.author === "济事通官方" && <ShieldCheck size={15} />}
              </button>
              <p>{s.description}</p>
              <div className="service-tags">
                <span>{s.category}</span>
                <span>{s.tools.length} 个工具</span>
                {s.owned && <Badge color="purple">{s.review}</Badge>}
              </div>
              <div className="service-card-bottom">
                <span>
                  {s.author}
                  <small>v{s.version}</small>
                </span>
                {tab === "目录管理" ? (
                  <button className="text-link" onClick={() => setDetail(s.id)}>
                    审核与管理
                    <ArrowRight size={14} />
                  </button>
                ) : (
                  <Toggle
                    label={`启用${s.name}`}
                    checked={s.enabled}
                    onChange={() =>
                      s.enabled ? toggleService(s.id) : setDetail(s.id)
                    }
                    disabled={s.health !== "正常" || s.review === "已下架"}
                  />
                )}
              </div>
            </article>
          ))}
        </div>
      ) : (
        <Empty
          title="还没有找到合适的服务"
          description="试试其他关键词，或接入你自己的 MCP 工具。"
        />
      )}
      {selected && (
        <Modal
          title={selected.name}
          subtitle={selected.subtitle}
          onClose={() => {
            setDetail(null);
            setFeedback(false);
            onCloseDetail();
          }}
          wide
        >
          <div className="service-detail-intro">
            <ServiceIcon icon={selected.icon} color={selected.color} />
            <div>
              <strong>{selected.author}</strong>
              <p>
                v{selected.version} · {selected.category}
              </p>
            </div>
            <Badge color={selected.health === "正常" ? "green" : "orange"}>
              {selected.health}
            </Badge>
          </div>
          <p className="detail-description">{selected.description}</p>
          <h4>可用工具</h4>
          <div className="tool-list">
            {selected.tools.map((t) => (
              <span key={t}>
                <CheckCircle2 size={15} />
                {t}
              </span>
            ))}
          </div>
          <div className="permission-box">
            <LockKeyhole size={19} />
            <div>
              <strong>使用前，请了解访问范围</strong>
              <p>{selected.permission}</p>
              <small>
                配置保存在服务器工作空间；启用前仍需完成对应服务授权。
              </small>
            </div>
          </div>
          {selected.owned && (
            <>
              <h4>公开分享状态</h4>
              <Badge color="purple">{selected.review}</Badge>
              <p className="muted">
                {selected.review === "待审核"
                  ? "公开申请状态已保存在工作空间。"
                  : selected.review === "私有"
                    ? "仅你自己可用，可申请分享给其他同学。"
                    : "公开目录发布流程尚未接入。"}
              </p>
            </>
          )}
          {feedback ? (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                recordFeedback(
                  selected.name,
                  String(new FormData(e.currentTarget).get("feedback")),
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
            {selected.owned && (
              <>
                <button
                  className="button"
                  onClick={() => {
                    setDetail(null);
                    openAdd(selected);
                  }}
                >
                  编辑服务
                </button>
                {selected.review === "私有" && (
                  <button
                    className="button"
                    onClick={() => {
                      setServices((v) =>
                        v.map((s) =>
                          s.id === selected.id ? { ...s, review: "待审核" } : s,
                        ),
                      );
                      toast("公开申请状态已保存");
                    }}
                  >
                    申请公开
                  </button>
                )}
              </>
            )}
            {admin && selected.owned && selected.review === "待审核" && (
              <button
                className="button"
                onClick={() => {
                  setServices((v) =>
                    v.map((s) =>
                      s.id === selected.id ? { ...s, review: "已公开" } : s,
                    ),
                  );
                  toast("审核状态已更新");
                }}
              >
                审核通过
              </button>
            )}
            {selected.owned && selected.review === "已公开" && (
              <button
                className="button danger"
                onClick={() => {
                  if (selected.enabled) toggleService(selected.id);
                  setServices((v) =>
                    v.map((s) =>
                      s.id === selected.id
                        ? { ...s, review: "已下架", enabled: false }
                        : s,
                    ),
                  );
                  toast("已停止分享");
                }}
              >
                停止分享
              </button>
            )}
            <button
              className="button primary"
              disabled={
                selected.health !== "正常" || selected.review === "已下架"
              }
              onClick={() => {
                toggleService(selected.id);
                setDetail(null);
              }}
            >
              {selected.enabled ? (
                "停用服务"
              ) : (
                <>
                  <Check size={16} />
                  了解权限并启用
                </>
              )}
            </button>
          </div>
        </Modal>
      )}
      {add && (
        <Modal
          title={editing ? "编辑 MCP 服务" : "接入你的 MCP 服务"}
          subtitle="分享一个小工具，为校园多带来一种可能。"
          onClose={() => setAdd(false)}
        >
          <form
            onChange={() => setTested(false)}
            onSubmit={(e) => {
              e.preventDefault();
              const data = new FormData(e.currentTarget);
              const s: Service = {
                id: editing?.id || crypto.randomUUID(),
                name: String(data.get("name")).trim(),
                subtitle: "来自同济同学的校园工具",
                description: String(data.get("description")).trim(),
                category: String(data.get("category")),
                icon: "shapes",
                color: "purple",
                enabled: editing?.enabled ?? false,
                author: "我贡献的服务",
                version: String(data.get("version")),
                tools: String(data.get("tools"))
                  .split(/[,，\n]/)
                  .map((t) => t.trim())
                  .filter(Boolean),
                permission: String(data.get("permission")),
                url: String(data.get("url")),
                health: "正常",
                owned: true,
                review: data.get("public") ? "待审核" : "私有",
              };
              if (!tested) {
                toast("请先校验服务配置");
                return;
              }
              setServices((v) =>
                editing
                  ? v.map((old) => (old.id === s.id ? s : old))
                  : [...v, s],
              );
              setAdd(false);
              setTab("我的服务");
              toast("服务已保存到服务器工作空间");
            }}
          >
            <label className="field">
              服务名称
              <input
                name="name"
                defaultValue={editing?.name}
                required
                maxLength={30}
                placeholder="例如：同济校车助手"
              />
            </label>
            <div className="form-row">
              <label className="field">
                分类
                <Select
                  name="category"
                  aria-label="分类"
                  defaultValue={editing?.category}
                >
                  {["校园生活", "学习教务", "校园资讯", "效率工具"].map((c) => (
                    <option key={c}>{c}</option>
                  ))}
                </Select>
              </label>
              <label className="field">
                版本
                <input
                  name="version"
                  defaultValue={editing?.version || "1.0.0"}
                  required
                  pattern="[0-9]+\.[0-9]+\.[0-9]+"
                />
              </label>
            </div>
            <label className="field">
              服务地址
              <input
                type="url"
                name="url"
                defaultValue={editing?.url}
                required
                placeholder="https://your-service.example/mcp"
              />
            </label>
            <label className="field">
              功能说明
              <textarea
                name="description"
                defaultValue={editing?.description}
                required
                placeholder="介绍你的工具可以帮同学做什么"
              />
            </label>
            <label className="field">
              工具列表
              <input
                name="tools"
                defaultValue={editing?.tools.join("，")}
                required
                placeholder="多个工具用逗号分隔"
              />
            </label>
            <label className="field">
              访问权限
              <input
                name="permission"
                defaultValue={editing?.permission}
                required
                placeholder="说明需要访问哪些信息"
              />
            </label>
            <label className="checkbox-label">
              <input
                type="checkbox"
                name="public"
                defaultChecked={
                  editing?.review === "已公开" || editing?.review === "待审核"
                }
              />
              申请公开分享（需模拟审核）
            </label>
            <p className="muted">校验仅检查表单格式，不测试远程 MCP 连接。</p>
            <div className="modal-footer">
              <button
                type="button"
                className="button"
                onClick={(e) => {
                  const form = e.currentTarget.form;
                  if (form?.reportValidity()) {
                    setTested(true);
                    toast("配置格式校验通过，未测试远程连接");
                  }
                }}
              >
                {tested ? <Check size={16} /> : <ShieldCheck size={16} />}
                {tested ? "配置已校验" : "校验配置"}
              </button>
              <SaveButton>保存服务</SaveButton>
            </div>
          </form>
        </Modal>
      )}
    </div>
  );
}
