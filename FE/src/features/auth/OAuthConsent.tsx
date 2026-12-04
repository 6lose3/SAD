import { useEffect, useState } from "react";
import { api } from "../../shared/api/client";
import { ApiError } from "../../shared/api/errors";

const scopeLabels: Record<string, string> = {
  tongji_grades: "成绩、学分和绩点",
  tongji_training_scheme: "培养方案",
  tongji_training_plan: "培养计划",
  tongji_student_plans: "培养计划课程",
  tongji_current_term: "当前学期",
  tongji_calendars: "学期列表",
  tongji_timetable: "课程表",
  tongji_canvas_todos: "Canvas 作业和测验待办",
  tongji_news_before: "同济要闻",
  tongji_mail_unread: "未读邮件和摘要",
  tongji_mail_before: "按接收时间查询邮件和摘要",
  tongji_mail_send: "使用同济邮箱发送邮件",
  tongji_library_rooms: "图书馆研习室列表",
  tongji_library_available: "指定研习室的空闲时段",
  tongji_library_schedule: "指定研习室的多日预约时段",
  tongji_library_find: "按日期、时段和人数查找空闲研习室",
  tongji_library_detail: "研习室详情和可选预约标题",
  tongji_library_mine: "本人研习室预约",
  tongji_library_reserve: "为本人提交研习室预约",
};
type Request = { clientName: string; redirectUri: string; scope: string[] };
export default function OAuthConsent({ requestId }: { requestId: string }) {
  const [request, setRequest] = useState<Request>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    void api<Request>(
      `oauth/request?id=${encodeURIComponent(requestId)}`,
      undefined,
      controller.signal,
    )
      .then(setRequest)
      .catch((reason: unknown) => {
        if (reason instanceof Error && reason.name === "AbortError") return;
        setError(
          reason instanceof ApiError
            ? reason.fault.message
            : "无法加载授权请求。",
        );
      });
    return () => controller.abort();
  }, [requestId]);
  async function decide(approve: boolean) {
    setBusy(true);
    setError("");
    try {
      const result = await api<{ redirect: string }>("oauth/authorize", {
        requestId,
        approve,
      });
      window.location.assign(result.redirect);
    } catch (reason) {
      setError(
        reason instanceof ApiError ? reason.fault.message : "授权失败。",
      );
      setBusy(false);
    }
  }
  return (
    <main className="page-container">
      <section className="panel settings-panel">
        <h2>授权使用校园工具</h2>
        {request ? (
          <>
            <p>{request.clientName} 请求以当前账号执行以下操作。</p>
            <ul>
              {request.scope.map((scope) => (
                <li key={scope}>{scopeLabels[scope]}</li>
              ))}
            </ul>
            <p className="muted">授权后返回：{request.redirectUri}</p>
            <p>
              授权有效期为 8
              小时。请先在个人设置中保存同济认证密码，使用工具时系统会自动连接。
            </p>
            <button
              className="button primary"
              disabled={busy}
              onClick={() => void decide(true)}
            >
              同意授权
            </button>{" "}
            <button
              className="button"
              disabled={busy}
              onClick={() => void decide(false)}
            >
              拒绝
            </button>
          </>
        ) : (
          !error && <p role="status">正在加载授权请求…</p>
        )}
        {error && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
      </section>
    </main>
  );
}
