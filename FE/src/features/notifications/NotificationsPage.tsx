import { useState, type Dispatch, type SetStateAction } from "react";
import { ArrowUpRight, Bell, CheckCheck, Clock3 } from "lucide-react";
import { Badge } from "../../shared/ui/Badge";
import { Empty } from "../../shared/ui/Empty";
import { Modal } from "../../shared/ui/Modal";
import { PageHeading } from "../../shared/ui/PageHeading";
import { ServiceIcon } from "../services/ServiceIcon";
import { type Notice } from "./types";
import { type Page } from "../../shared/types/navigation";

export default function NotificationsPage({
  notices,
  setNotices,
  navigate,
}: {
  notices: Notice[];
  setNotices: Dispatch<SetStateAction<Notice[]>>;
  navigate: (p: Page, section?: string) => void;
}) {
  const [filter, setFilter] = useState("全部通知");
  const [onlyUnread, setOnlyUnread] = useState(false);
  const [detailId, setDetailId] = useState<string | null>(null);
  const detail = notices.find((n) => n.id === detailId);
  function markRead(id: string) {
    setNotices((v) => v.map((n) => (n.id === id ? { ...n, read: true } : n)));
  }
  function openTarget(n: Notice) {
    markRead(n.id);
    setDetailId(null);
    navigate(
      n.type === "模型用量" ? "settings" : n.target,
      n.type === "模型用量" ? "usage" : n.targetId,
    );
  }
  const filtered = notices.filter(
    (n) =>
      (filter === "全部通知" || n.type === filter) && (!onlyUnread || !n.read),
  );
  const unread = notices.filter((n) => !n.read).length;
  return (
    <div className="page-container">
      <PageHeading
        title="通知中心"
        description="查看任务结果、服务动态和用量提醒。"
        action={
          <button
            className="button"
            disabled={!unread}
            onClick={() =>
              setNotices((v) => v.map((n) => ({ ...n, read: true })))
            }
          >
            <CheckCheck size={17} />
            全部标为已读
          </button>
        }
      />
      <div className="panel notifications-panel">
        <div className="filter-row">
          <div className="filter-pills">
            {["全部通知", "任务通知", "服务动态", "模型用量"].map((f) => (
              <button
                key={f}
                className={filter === f ? "active" : ""}
                onClick={() => setFilter(f)}
              >
                {f}
                {f === "全部通知" && unread > 0 && (
                  <span className="count">{unread}</span>
                )}
              </button>
            ))}
          </div>
          <label className="checkbox-label">
            <input
              type="checkbox"
              checked={onlyUnread}
              onChange={(e) => setOnlyUnread(e.target.checked)}
            />
            只看未读
          </label>
        </div>
        {filtered.length ? (
          filtered.map((n) => (
            <article
              className={`notice-row ${!n.read ? "unread" : ""}`}
              key={n.id}
            >
              <ServiceIcon
                icon={
                  n.type === "任务通知"
                    ? "clock"
                    : n.type === "模型用量"
                      ? "zap"
                      : "shapes"
                }
                color={
                  n.type === "任务通知"
                    ? "orange"
                    : n.type === "模型用量"
                      ? "purple"
                      : "blue"
                }
              />
              <div className="notice-content">
                <h3>
                  {n.title}
                  {!n.read && <i aria-label="未读" />}
                </h3>
                <p>{n.body}</p>
                <div>
                  <Badge color="gray">{n.type}</Badge>
                  <span>
                    <Clock3 size={12} />
                    {n.time}
                  </span>
                </div>
              </div>
              <div className="notice-actions">
                <button
                  className="text-link"
                  onClick={() => {
                    markRead(n.id);
                    setDetailId(n.id);
                  }}
                >
                  查看详情
                </button>
                <button
                  className="text-link"
                  onClick={() => {
                    openTarget(n);
                  }}
                >
                  前往处理
                  <ArrowUpRight size={14} />
                </button>
                {!n.read && (
                  <button
                    className="subtle-button"
                    onClick={() =>
                      setNotices((v) =>
                        v.map((old) =>
                          old.id === n.id ? { ...old, read: true } : old,
                        ),
                      )
                    }
                  >
                    标记已读
                  </button>
                )}
              </div>
            </article>
          ))
        ) : (
          <Empty
            title={onlyUnread ? "未读已清空，轻松一下" : "暂无相关通知"}
            description="新的任务和服务动态会出现在这里。"
          >
            <Bell size={20} />
          </Empty>
        )}
      </div>
      {detail && (
        <Modal
          title={detail.title}
          subtitle={`${detail.type} · ${detail.time}`}
          onClose={() => setDetailId(null)}
        >
          <p className="notice-detail-text">{detail.detail || detail.body}</p>
          <div className="modal-footer">
            <button className="button" onClick={() => setDetailId(null)}>
              关闭
            </button>
            <button
              className="button primary"
              onClick={() => openTarget(detail)}
            >
              前往关联
              {detail.target === "tasks"
                ? "任务"
                : detail.target === "services"
                  ? "服务"
                  : "页面"}
              <ArrowUpRight size={14} />
            </button>
          </div>
        </Modal>
      )}
      <div className="gentle-tip">
        <Bell size={19} />
        <div>
          <strong>让提醒按照你的习惯到达</strong>
          <p>你可以在个人设置中管理通知偏好。</p>
        </div>
      </div>
    </div>
  );
}
