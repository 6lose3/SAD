import type { SettingsSection } from "./types";
import { useRef, useState, type Dispatch, type SetStateAction } from "react";
import {
  Activity,
  Bell,
  Camera,
  ChevronRight,
  Cpu,
  ShieldCheck,
  UserRound,
} from "lucide-react";
import { PageHeading } from "../../shared/ui/PageHeading";
import { SaveButton } from "../../shared/ui/SaveButton";
import { Select } from "../../shared/ui/Select";
import { Toggle } from "../../shared/ui/Toggle";
import { type Preferences, type Profile } from "./types";
import { ApiError } from "../../shared/api/errors";
import { logout } from "../auth/api";
import { notifyAuthChanged } from "../auth/session";
import Models from "./Models";
import { saveProfile, uploadAvatar, savePreferences } from "./api";
import CampusSettings from "./CampusSettings";

export default function SettingsPage({
  profile,
  setProfile,
  section,
  onSectionChange,
  preferences,
  setPreferences,
  usageThreshold,
  setUsageThreshold,
  toast,
}: {
  profile: Profile;
  setProfile: Dispatch<SetStateAction<Profile>>;
  section: SettingsSection;
  onSectionChange: (section: SettingsSection) => void;
  preferences: Preferences;
  setPreferences: Dispatch<SetStateAction<Preferences>>;
  usageThreshold: number;
  setUsageThreshold: Dispatch<SetStateAction<number>>;
  toast: (message: string) => void;
}) {
  const fileRef = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function save(action: () => Promise<void>, message: string) {
    setBusy(true);
    setError("");
    try {
      await action();
      toast(message);
    } catch (reason) {
      setError(
        reason instanceof ApiError
          ? reason.fault.message
          : "保存失败，请稍后重试。",
      );
    } finally {
      setBusy(false);
    }
  }
  const sections = [
    { id: "profile", title: "个人资料", icon: <UserRound size={17} /> },
    { id: "security", title: "账号安全", icon: <ShieldCheck size={17} /> },
    { id: "notifications", title: "通知偏好", icon: <Bell size={17} /> },
    { id: "models", title: "模型配置", icon: <Cpu size={17} /> },
    { id: "usage", title: "用量统计", icon: <Activity size={17} /> },
  ] as const;

  return (
    <div className="page-container">
      <PageHeading
        title="个人设置"
        description="管理个人资料和工作空间配置。"
      />
      <div className="settings-layout">
        <nav className="settings-nav">
          {sections.map((item) => (
            <button
              className={section === item.id ? "active" : ""}
              aria-current={section === item.id ? "page" : undefined}
              key={item.id}
              onClick={() => onSectionChange(item.id)}
            >
              {item.icon}
              {item.title}
              <ChevronRight size={14} />
            </button>
          ))}
        </nav>
        <div className="panel settings-panel" aria-busy={busy}>
          {error && (
            <p className="form-error" role="alert">
              {error}
            </p>
          )}
          {section === "profile" ? (
            <>
              <h3>个人资料</h3>
              <p className="muted">资料保存在当前学号下。</p>
              <div className="avatar-editor">
                <div className="large-avatar">
                  {profile.avatar ? (
                    <img src={profile.avatar} alt="个人头像" />
                  ) : (
                    profile.name.slice(0, 1) || "我"
                  )}
                </div>
                <div>
                  <button
                    className="button"
                    disabled={busy}
                    onClick={() => fileRef.current?.click()}
                  >
                    <Camera size={15} />
                    更换头像
                  </button>
                  <p>JPG、PNG 或 WebP，最大 2 MB，宽高不超过 4096 像素</p>
                </div>
                <input
                  ref={fileRef}
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  hidden
                  onChange={(event) => {
                    const file = event.target.files?.[0];
                    if (!file) return;
                    if (
                      !["image/jpeg", "image/png", "image/webp"].includes(
                        file.type,
                      ) ||
                      file.size > 2 * 1024 * 1024
                    ) {
                      toast("请选择 2 MB 以内的 JPG、PNG 或 WebP 图片");
                      return;
                    }
                    event.target.value = "";
                    void save(async () => {
                      const result = await uploadAvatar(file);
                      setProfile((current) => ({
                        ...current,
                        avatar: result.avatar,
                      }));
                    }, "头像已保存");
                  }}
                />
              </div>
              <form
                onSubmit={(event) => {
                  event.preventDefault();
                  const data = new FormData(event.currentTarget);
                  void save(async () => {
                    const result = await saveProfile({
                      name: String(data.get("name")).trim(),
                      department: String(data.get("department")).trim(),
                      grade: String(data.get("grade")),
                    });
                    setProfile((current) => ({ ...current, ...result }));
                  }, "个人资料已保存");
                }}
              >
                <fieldset disabled={busy} className="settings-fields">
                  <label className="field">
                    昵称
                    <input
                      name="name"
                      required
                      maxLength={20}
                      defaultValue={profile.name}
                    />
                  </label>
                  <div className="form-row">
                    <label className="field">
                      院系
                      <input
                        name="department"
                        defaultValue={profile.department}
                        placeholder="填写所在院系"
                        maxLength={50}
                      />
                    </label>
                    <label className="field">
                      年级
                      <Select
                        name="grade"
                        aria-label="年级"
                        defaultValue={profile.grade}
                      >
                        <option value="">未设置</option>
                        {[
                          "2026 级",
                          "2025 级",
                          "2024 级",
                          "2023 级",
                          "研究生",
                          "其他",
                        ].map((grade) => (
                          <option key={grade}>{grade}</option>
                        ))}
                      </Select>
                    </label>
                  </div>
                  <div className="modal-footer">
                    <SaveButton>{busy ? "保存中…" : "保存设置"}</SaveButton>
                  </div>
                </fieldset>
              </form>
            </>
          ) : section === "security" ? (
            <>
              <h3>账号安全</h3>
              <p className="muted">
                本站使用学号和本站密码登录，注册邮箱为 {profile.email}。
              </p>
              <CampusSettings />
              <button
                className="button danger"
                onClick={() =>
                  void logout()
                    .then(() => {
                      notifyAuthChanged();
                    })
                    .catch((reason: unknown) => {
                      toast(
                        reason instanceof ApiError
                          ? reason.fault.message
                          : "退出登录失败。",
                      );
                    })
                }
              >
                退出登录
              </button>
            </>
          ) : section === "notifications" ? (
            <>
              <h3>通知偏好</h3>
              <p className="muted">选择你希望关注的内容。</p>
              {[
                {
                  key: "tasks" as const,
                  title: "任务与执行提醒",
                  text: "作业截止、订阅动态、预约与执行结果",
                },
                {
                  key: "services" as const,
                  title: "MCP 服务动态",
                  text: "服务故障、审核进度与权限变化",
                },
                {
                  key: "quota" as const,
                  title: "模型额度预警",
                  text: "接近额度或余额阈值时提醒",
                },
                {
                  key: "mail" as const,
                  title: "同步推送到校园邮箱",
                  text: "服务接入邮件能力后发送",
                },
              ].map((item) => (
                <div className="preference-row" key={item.key}>
                  <div>
                    <strong>{item.title}</strong>
                    <p>{item.text}</p>
                  </div>
                  <Toggle
                    label={item.title}
                    checked={preferences[item.key]}
                    disabled={busy}
                    onChange={() => {
                      void save(async () => {
                        const result = await savePreferences({
                          ...preferences,
                          [item.key]: !preferences[item.key],
                        });
                        setPreferences(result);
                      }, "通知偏好已保存");
                    }}
                  />
                </div>
              ))}
            </>
          ) : (
            <Models
              section={section === "usage" ? "usage" : "configuration"}
              usageThreshold={usageThreshold}
              setUsageThreshold={setUsageThreshold}
              toast={toast}
            />
          )}
        </div>
      </div>
    </div>
  );
}
