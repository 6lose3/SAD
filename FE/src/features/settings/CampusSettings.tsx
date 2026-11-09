import { useEffect, useState, type FormEvent } from "react";
import { ApiError } from "../../shared/api/errors";
import {
  connectCampus,
  getCampusStatus,
  saveCampusPassword,
  type CampusStatus,
} from "./campusApi";

export default function CampusSettings() {
  const [status, setStatus] = useState<CampusStatus>();
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    void getCampusStatus(controller.signal)
      .then(setStatus)
      .catch((reason: unknown) => {
        if (reason instanceof Error && reason.name === "AbortError") return;
        setError(
          reason instanceof ApiError
            ? reason.fault.message
            : "无法加载同济认证设置。",
        );
      });
    return () => controller.abort();
  }, []);
  async function save(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    try {
      setStatus(await saveCampusPassword(password));
      setPassword("");
      setMessage("同济认证密码已保存，请点击连接教务。");
    } catch (reason) {
      setError(
        reason instanceof ApiError ? reason.fault.message : "密码保存失败。",
      );
    } finally {
      setBusy(false);
    }
  }
  async function connect(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const result = await connectCampus();
      setStatus((current) => ({
        ...current!,
        connected: result.connected,
        expiresAt: result.expiresAt,
      }));
      setMessage("教务已连接，可以查询课程与成绩。");
    } catch (reason) {
      setError(
        reason instanceof ApiError
          ? reason.fault.message
          : "连接教务失败，请重新连接。",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="campus-settings" aria-labelledby="campus-title">
      <h4 id="campus-title">同济统一身份认证</h4>
      <p className="muted">
        用于查询教务信息，与本站登录密码分别管理。更新密码后需要重新连接；触发验证码时连接会失败。
      </p>
      {status && (
        <>
          <p className="muted">
            学号：{status.studentId} ·{" "}
            {status.connected
              ? "教务已连接"
              : status.configured
                ? "密码已保存，教务未连接"
                : "尚未设置同济认证密码"}
          </p>
          <form onSubmit={(event) => void save(event)}>
            <label className="field">
              同济认证密码
              <input
                type="password"
                autoComplete="off"
                value={password}
                onChange={(event) => setPassword(event.target.value)}
                maxLength={4096}
                disabled={busy}
                placeholder={
                  status.configured
                    ? "输入新密码以更新"
                    : "输入同济统一身份认证密码"
                }
                required
              />
            </label>
            <button className="button" disabled={busy}>
              保存同济认证密码
            </button>
          </form>
          <form
            className="campus-connect"
            onSubmit={(event) => void connect(event)}
          >
            <button
              className="button primary"
              disabled={busy || !status.configured}
            >
              {busy
                ? "处理中…"
                : status.connected
                  ? "重新连接教务"
                  : "连接教务"}
            </button>
          </form>
        </>
      )}
      {!status && !error && <p role="status">正在加载认证设置…</p>}
      {message && (
        <p className="muted" role="status">
          {message}
        </p>
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
    </section>
  );
}
