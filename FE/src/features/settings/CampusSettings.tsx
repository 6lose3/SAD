import { useEffect, useState, type FormEvent } from "react";
import { ApiError } from "../../shared/api/errors";
import {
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
      setMessage("同济认证密码已保存，查询时将自动连接。");
    } catch (reason) {
      setError(
        reason instanceof ApiError ? reason.fault.message : "密码保存失败。",
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <section className="campus-settings" aria-labelledby="campus-title">
      <h4 id="campus-title">同济统一身份认证</h4>
      <p className="muted">
        用于查询教务信息，与本站登录密码分别管理。保存后，系统会在查询时自动连接；认证失败会在查询时提示。
      </p>
      {status && (
        <>
          <p className="muted">
            学号：{status.studentId} ·{" "}
            {status.configured ? "同济认证密码已保存" : "尚未设置同济认证密码"}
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
