import { useEffect, useState, type Dispatch, type SetStateAction } from "react";
import {
  CheckCircle2,
  Clock3,
  Edit3,
  History,
  Pause,
  Play,
  Plus,
  Repeat2,
  Trash2,
} from "lucide-react";
import { Badge } from "../../shared/ui/Badge";
import { Empty } from "../../shared/ui/Empty";
import { Modal } from "../../shared/ui/Modal";
import { PageHeading } from "../../shared/ui/PageHeading";
import { SaveButton } from "../../shared/ui/SaveButton";
import { SearchBox } from "../../shared/ui/SearchBox";
import { Select } from "../../shared/ui/Select";
import { Toggle } from "../../shared/ui/Toggle";
import { ServiceIcon } from "../services/ServiceIcon";
import { isTaskServiceEnabled, legacyCampusServiceId } from "./service";
import { type Task } from "./types";
import { type Service } from "../services/types";
import { type Model } from "../settings/types";

export default function TasksPage({
  tasks,
  setTasks,
  services,
  toggleService,
  models,
  toast,
  selectedId,
  onCloseDetail,
}: {
  tasks: Task[];
  setTasks: Dispatch<SetStateAction<Task[]>>;
  services: Service[];
  toggleService: (id: string) => void;
  models: Model[];
  toast: (s: string) => void;
  selectedId: string | null;
  onCloseDetail: () => void;
}) {
  const [filter, setFilter] = useState("全部任务");
  const [search, setSearch] = useState("");
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Task | null>(null);
  const [detailId, setDetailId] = useState<string | null>(null);
  useEffect(() => {
    setDetailId(selectedId);
  }, [selectedId]);
  const [deleteId, setDeleteId] = useState<string | null>(null);
  const detail = tasks.find((t) => t.id === detailId);
  const filtered = tasks.filter(
    (t) =>
      (filter === "全部任务" || t.status === filter) &&
      (t.title + t.description).includes(search),
  );
  function toggle(task: Task) {
    if (
      task.status !== "运行中" &&
      !isTaskServiceEnabled(services, task.service)
    ) {
      if (task.service === legacyCampusServiceId) {
        toast("请启用全部 MCP 服务，或编辑任务改为关联单项服务");
      } else if (services.some((service) => service.id === task.service)) {
        toast("请先启用任务关联的 MCP 服务");
      } else {
        toast("请编辑任务并重新选择关联服务");
      }
      return;
    }
    setTasks((v) =>
      v.map((t) =>
        t.id === task.id
          ? { ...t, status: t.status === "运行中" ? "已暂停" : "运行中" }
          : t,
      ),
    );
    toast(task.status === "运行中" ? "任务已暂停" : "任务已恢复");
  }
  return (
    <div className="page-container">
      <PageHeading
        title="定时任务"
        description="管理提醒、订阅和执行计划。"
        action={
          <button
            className="button primary"
            onClick={() => {
              setEditing(null);
              setFormOpen(true);
            }}
          >
            <Plus size={17} />
            新建任务
          </button>
        }
      />
      <div className="stat-grid three">
        {[
          {
            label: "正在运行",
            value: tasks.filter((t) => t.status === "运行中").length,
            icon: <Play size={20} />,
            color: "blue",
            note: "陪你照看校园日常",
          },
          {
            label: "已暂停",
            value: tasks.filter((t) => t.status === "已暂停").length,
            icon: <Pause size={20} />,
            color: "orange",
            note: "随时可以继续",
          },
          {
            label: "执行次数",
            value: tasks.reduce((a, t) => a + t.runs, 0),
            icon: <CheckCircle2 size={20} />,
            color: "green",
            note: "服务器记录汇总",
          },
        ].map((s) => (
          <div className="stat-card" key={s.label}>
            <span className={`service-icon ${s.color}`}>{s.icon}</span>
            <div>
              <p>{s.label}</p>
              <strong>
                {s.value}
                <small> {s.label === "执行次数" ? "次" : "项"}</small>
              </strong>
            </div>
            <span>{s.note}</span>
          </div>
        ))}
      </div>
      <details className="panel task-service-settings">
        <summary>管理任务关联服务</summary>
        <div className="task-service-options">
          {services.map((service) => (
            <div className="task-service-option" key={service.id}>
              <span>{service.name}</span>
              <Toggle
                label={`允许任务使用${service.name}`}
                checked={service.enabled}
                onChange={() => toggleService(service.id)}
              />
            </div>
          ))}
        </div>
      </details>
      <div className="panel task-panel">
        <div className="filter-row">
          <div className="filter-pills">
            {["全部任务", "运行中", "已暂停", "已完成"].map((f) => (
              <button
                className={filter === f ? "active" : ""}
                key={f}
                onClick={() => setFilter(f)}
              >
                {f}
              </button>
            ))}
          </div>
          <SearchBox
            value={search}
            onChange={setSearch}
            placeholder="搜索我的任务…"
          />
        </div>
        <div className="task-table">
          <div className="task-table-head">
            <span>任务名称</span>
            <span>执行计划</span>
            <span>状态</span>
            <span>操作</span>
          </div>
          {filtered.map((task) => {
            const service = services.find((s) => s.id === task.service);
            return (
              <div className="task-table-row" key={task.id}>
                <button
                  className="task-name"
                  onClick={() => setDetailId(task.id)}
                >
                  <ServiceIcon
                    icon={service?.icon || "clock"}
                    color={service?.color}
                  />
                  <div>
                    <strong>{task.title}</strong>
                    <p>{task.description}</p>
                    <small>
                      {task.type} · {task.model}
                    </small>
                  </div>
                </button>
                <span className="schedule">
                  <Clock3 size={14} />
                  {task.schedule}
                  {task.nextRun && task.status === "运行中" && (
                    <small>下次：{task.nextRun}</small>
                  )}
                </span>
                <Badge
                  color={
                    task.status === "运行中"
                      ? "green"
                      : task.status === "已暂停"
                        ? "orange"
                        : "gray"
                  }
                >
                  <span className="status-dot" />
                  {task.status}
                </Badge>
                <div className="row-actions">
                  {task.status !== "已完成" && (
                    <button
                      className="icon-button"
                      aria-label={`${task.status === "运行中" ? "暂停" : "恢复"}${task.title}`}
                      onClick={() => toggle(task)}
                    >
                      {task.status === "运行中" ? (
                        <Pause size={16} />
                      ) : (
                        <Play size={16} />
                      )}
                    </button>
                  )}
                  <button
                    className="icon-button"
                    aria-label={`编辑${task.title}`}
                    onClick={() => {
                      setEditing(task);
                      setFormOpen(true);
                    }}
                  >
                    <Edit3 size={16} />
                  </button>
                  <button
                    className="icon-button danger"
                    aria-label={`删除${task.title}`}
                    onClick={() => setDeleteId(task.id)}
                  >
                    <Trash2 size={16} />
                  </button>
                </div>
              </div>
            );
          })}
        </div>
        {!filtered.length && (
          <Empty
            title="这里暂时没有任务"
            description="创建一项提醒，把需要记住的事交给助手。"
          />
        )}
      </div>
      <div className="gentle-tip">
        <Repeat2 size={19} />
        <div>
          <strong>也可以在对话中开始</strong>
          <p>
            试着说「每天早上 8
            点，提醒我今天的课程和作业」，再到这里管理你的计划。
          </p>
        </div>
      </div>
      <p className="muted">
        任务配置保存在服务器工作空间；后台调度执行器尚未接入。
      </p>
      {detail && (
        <Modal
          title={detail.title}
          subtitle="任务详情与执行记录"
          onClose={() => {
            setDetailId(null);
            onCloseDetail();
          }}
          wide
        >
          <div className="detail-pairs">
            <span>任务状态</span>
            <Badge color={detail.status === "运行中" ? "green" : "orange"}>
              {detail.status}
            </Badge>
            <span>执行内容</span>
            <strong>{detail.description}</strong>
            <span>执行计划</span>
            <strong>{detail.schedule}</strong>
            <span>使用模型</span>
            <strong>{detail.model}</strong>
            <span>下次执行</span>
            <strong>
              {detail.status === "运行中"
                ? detail.nextRun || "按执行计划"
                : detail.status === "已完成"
                  ? "已完成"
                  : "已暂停，暂无执行安排"}
            </strong>
            <span>通知方式</span>
            <strong>站内通知{detail.notify ? "、邮件推送" : ""}</strong>
          </div>
          <h4>
            <History size={16} /> 执行记录
          </h4>
          {detail.runs ? (
            <div className="execution-log">
              <CheckCircle2 size={19} />
              <div>
                <strong>最近一次执行完成</strong>
                <p>{detail.lastResult}</p>
                <small>共 {detail.runs} 次执行</small>
              </div>
              <Badge color="green">成功</Badge>
            </div>
          ) : (
            <Empty
              title="尚无执行记录"
              description="任务尚未执行。此原型不运行后台调度。"
            />
          )}
          <div className="modal-footer">
            <button
              className="button"
              onClick={() => {
                setEditing(detail);
                setDetailId(null);
                setFormOpen(true);
              }}
            >
              <Edit3 size={15} />
              编辑任务
            </button>
            {detail.status !== "已完成" && (
              <button className="button primary" onClick={() => toggle(detail)}>
                {detail.status === "运行中" ? "暂停任务" : "恢复任务"}
              </button>
            )}
          </div>
        </Modal>
      )}
      {formOpen && (
        <Modal
          title={editing ? "编辑任务" : "新建定时任务"}
          subtitle="设好规则，重要的事就有了着落。"
          onClose={() => setFormOpen(false)}
        >
          <form
            onSubmit={(e) => {
              e.preventDefault();
              const data = new FormData(e.currentTarget);
              const service = String(data.get("service"));
              const task: Task = {
                id: editing?.id || crypto.randomUUID(),
                title: String(data.get("title")).trim(),
                description: String(data.get("description")).trim(),
                schedule: String(data.get("schedule")),
                type: String(data.get("type")),
                service,
                model: String(data.get("model")),
                notify: data.get("notify") === "on",
                status: isTaskServiceEnabled(services, service)
                  ? "运行中"
                  : "已暂停",
                runs: editing?.runs || 0,
                lastResult: editing?.lastResult,
                nextRun:
                  editing?.schedule === String(data.get("schedule"))
                    ? editing.nextRun
                    : undefined,
              };
              setTasks((v) =>
                editing
                  ? v.map((t) => (t.id === task.id ? task : t))
                  : [task, ...v],
              );
              setFormOpen(false);
              toast(
                task.status === "已暂停"
                  ? "已保存为暂停状态，请启用关联服务后恢复"
                  : "任务已保存",
              );
            }}
          >
            <label className="field">
              任务名称
              <input
                name="title"
                required
                maxLength={50}
                defaultValue={editing?.title}
                placeholder="例如：每周作业截止提醒"
              />
            </label>
            <div className="form-row">
              <label className="field">
                任务类型
                <Select
                  name="type"
                  aria-label="任务类型"
                  defaultValue={editing?.type}
                >
                  {[
                    "DDL 提醒",
                    "邮件订阅",
                    "座位预约",
                    "循环任务",
                    "定时任务",
                  ].map((t) => (
                    <option key={t}>{t}</option>
                  ))}
                </Select>
              </label>
              <label className="field">
                关联服务
                <Select
                  name="service"
                  aria-label="关联服务"
                  defaultValue={editing ? editing.service : services[0]?.id}
                >
                  <option value="">
                    {services.length ? "请选择关联服务" : "暂无可用服务"}
                  </option>
                  {editing?.service === legacyCampusServiceId && (
                    <option value={legacyCampusServiceId}>
                      原校园服务（全部）
                    </option>
                  )}
                  {services.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                      {!s.enabled ? "（未启用）" : ""}
                    </option>
                  ))}
                </Select>
              </label>
            </div>
            <label className="field">
              执行内容
              <textarea
                name="description"
                required
                defaultValue={editing?.description}
                placeholder="描述需要检查或执行的内容，包含时间范围、结束条件等"
              />
            </label>
            <label className="field">
              执行计划
              <input
                name="schedule"
                required
                maxLength={80}
                defaultValue={editing?.schedule || "每天 08:00"}
                placeholder="例如：每天 08:00 / 每 30 分钟检查，最多 10 次"
              />
            </label>
            <label className="field">
              使用模型
              <Select
                name="model"
                aria-label="使用模型"
                defaultValue={editing?.model || "系统模型"}
              >
                {!models.some((model) => model.enabled) && (
                  <option>系统模型</option>
                )}
                {models
                  .filter((m) => m.enabled)
                  .map((m) => (
                    <option key={m.id}>{m.name}</option>
                  ))}
              </Select>
            </label>
            <label className="checkbox-label">
              <input
                type="checkbox"
                name="notify"
                defaultChecked={editing?.notify ?? true}
              />
              同时推送到绑定邮箱
            </label>
            <div className="modal-footer">
              <button
                type="button"
                className="button"
                onClick={() => setFormOpen(false)}
              >
                取消
              </button>
              <SaveButton>{editing ? "保存修改" : "创建任务"}</SaveButton>
            </div>
          </form>
        </Modal>
      )}
      {deleteId && (
        <Modal
          title="删除这项任务？"
          subtitle="任务及其执行记录将从服务器工作空间删除。"
          onClose={() => setDeleteId(null)}
        >
          <div className="modal-footer">
            <button className="button" onClick={() => setDeleteId(null)}>
              保留任务
            </button>
            <button
              className="button danger solid"
              onClick={() => {
                setTasks((v) => v.filter((t) => t.id !== deleteId));
                setDeleteId(null);
                toast("任务已删除");
              }}
            >
              确认删除
            </button>
          </div>
        </Modal>
      )}
    </div>
  );
}
