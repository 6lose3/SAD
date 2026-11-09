import { useEffect, useState, type FormEvent } from "react";
import { ApiError } from "../../shared/api/errors";
import { login, register, sendRegistrationCode } from "./api";
import { notifyAuthChanged } from "./session";

export default function LoginPage() {
  const [mode, setMode] = useState<"login" | "register">("login");
  const [studentId, setStudentId] = useState("");
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [sending, setSending] = useState(false);
  const [retryAt, setRetryAt] = useState(0);
  const [remaining, setRemaining] = useState(0);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const registering = mode === "register";

  useEffect(() => {
    document.title = `${registering ? "注册" : "登录"} · 济事通`;
  }, [registering]);
  useEffect(() => {
    const update = () =>
      setRemaining(Math.max(0, Math.ceil((retryAt - Date.now()) / 1000)));
    update();
    const timer = window.setInterval(update, 1000);
    return () => window.clearInterval(timer);
  }, [retryAt]);

  function switchMode(next: "login" | "register") {
    setMode(next);
    setPassword("");
    setConfirmation("");
    setCode("");
    setMessage("");
    setError("");
  }
  async function sendCode() {
    setSending(true);
    setError("");
    setMessage("");
    try {
      const result = await sendRegistrationCode(studentId.trim());
      setRetryAt(Date.now() + result.retryAfter * 1000);
      setMessage(`验证码已发送至 ${result.email}，10 分钟内有效。`);
    } catch (reason) {
      setError(
        reason instanceof ApiError
          ? reason.fault.message
          : "验证码发送失败，请重试。",
      );
    } finally {
      setSending(false);
    }
  }
  async function submit(event: FormEvent) {
    event.preventDefault();
    setError("");
    if (registering && password !== confirmation) {
      setError("两次输入的本站密码不一致。");
      return;
    }
    setBusy(true);
    try {
      const credentials = { studentId: studentId.trim(), password };
      if (registering) {
        await register({ ...credentials, code });
      } else {
        await login(credentials);
      }
      setPassword("");
      setConfirmation("");
      setCode("");
      location.hash = registering ? "#/settings/security" : "#/chat";
      notifyAuthChanged();
    } catch (reason) {
      setPassword("");
      setConfirmation("");
      setError(
        reason instanceof ApiError
          ? reason.fault.message
          : "操作失败，请重试。",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="login-page">
      <section className="login-card" aria-labelledby="login-title">
        <div className="auth-brand">
          <img src="/jishitong.svg" alt="" />
          <span>济事通</span>
        </div>
        <nav className="auth-switch" aria-label="账号操作">
          <button
            type="button"
            aria-pressed={!registering}
            disabled={busy || sending}
            onClick={() => switchMode("login")}
          >
            登录
          </button>
          <button
            type="button"
            aria-pressed={registering}
            disabled={busy || sending}
            onClick={() => switchMode("register")}
          >
            注册
          </button>
        </nav>
        <h1 id="login-title">
          {registering ? "注册济事通账号" : "登录济事通"}
        </h1>
        <p className="muted">
          {registering
            ? "使用学号邮箱验证身份，设置你的本站密码。"
            : "使用学号和本站密码登录。同济认证在设置中管理。"}
        </p>
        <form onSubmit={(event) => void submit(event)}>
          <label className="field">
            学号
            <input
              autoComplete="username"
              inputMode="numeric"
              pattern="[0-9]{1,32}"
              value={studentId}
              onChange={(event) => {
                setStudentId(event.target.value);
                setCode("");
                setMessage("");
              }}
              maxLength={32}
              disabled={busy || sending}
              required
              autoFocus
            />
          </label>
          {registering && (
            <>
              <p className="auth-email">
                验证邮箱：{studentId.trim() || "学号"}@tongji.edu.cn
              </p>
              <div className="code-field">
                <label className="field">
                  邮箱验证码
                  <input
                    value={code}
                    onChange={(event) => setCode(event.target.value)}
                    inputMode="numeric"
                    autoComplete="one-time-code"
                    pattern="[0-9]{6}"
                    maxLength={6}
                    disabled={busy || sending}
                    required
                  />
                </label>
                <button
                  type="button"
                  className="button"
                  disabled={
                    busy ||
                    sending ||
                    remaining > 0 ||
                    !/^[0-9]{1,32}$/.test(studentId.trim())
                  }
                  onClick={() => void sendCode()}
                >
                  {sending
                    ? "发送中…"
                    : remaining > 0
                      ? `${remaining} 秒后重发`
                      : "获取验证码"}
                </button>
              </div>
            </>
          )}
          <label className="field">
            本站密码
            <input
              type="password"
              autoComplete={registering ? "new-password" : "current-password"}
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              minLength={8}
              maxLength={72}
              disabled={busy || sending}
              placeholder={
                registering ? "设置至少 8 位的本站密码" : "输入本站密码"
              }
              required
            />
          </label>
          {registering && (
            <label className="field">
              确认本站密码
              <input
                type="password"
                autoComplete="new-password"
                value={confirmation}
                onChange={(event) => setConfirmation(event.target.value)}
                minLength={8}
                maxLength={72}
                disabled={busy || sending}
                required
              />
            </label>
          )}
          {message && (
            <p className="auth-message" role="status">
              {message}
            </p>
          )}
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          <button
            className="button primary login-submit"
            disabled={busy || sending}
          >
            {busy ? "提交中…" : registering ? "验证并注册" : "登录"}
          </button>
        </form>
      </section>
    </main>
  );
}
