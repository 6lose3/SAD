import { useState } from "react";
import { saveUsageThreshold } from "./api";
import { ApiError } from "../../shared/api/errors";
import { Activity, Cpu } from "lucide-react";
import { Empty } from "../../shared/ui/Empty";
import { SaveButton } from "../../shared/ui/SaveButton";

export default function Models({
  section,
  usageThreshold,
  setUsageThreshold,
  toast,
}: {
  section: "configuration" | "usage";
  usageThreshold: number;
  setUsageThreshold: (value: number) => void;
  toast: (message: string) => void;
}) {
  const [threshold, setThreshold] = useState(usageThreshold);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  if (section === "configuration") {
    return (
      <div className="settings-models">
        <div className="section-heading settings-model-heading">
          <div>
            <h3>模型配置</h3>
            <p>模型名称、服务地址和 API Key 由 BE 环境变量统一配置。</p>
          </div>
          <Cpu size={20} className="muted" />
        </div>
        <Empty
          title="前端不保存模型凭证"
          description="请在 BE 配置 MODEL_BASE_URL、MODEL_API_KEY 和 MODEL_NAME，重启服务后生效。"
        />
      </div>
    );
  }

  return (
    <div className="settings-models">
      <div className="section-heading settings-model-heading">
        <div>
          <h3>用量统计</h3>
          <p>BE 尚未记录模型调用用量。</p>
        </div>
        <Activity size={20} className="muted" />
      </div>
      <Empty
        title="暂无用量数据"
        description="接入服务端用量记录后，这里会展示真实调用次数和 Token 用量。"
      />
      <form
        className="panel quota-panel"
        onSubmit={(event) => {
          event.preventDefault();
          setBusy(true);
          setError("");
          void saveUsageThreshold(threshold)
            .then((result) => {
              setUsageThreshold(result.usageThreshold);
              toast("额度预警阈值已保存");
            })
            .catch((reason: unknown) => {
              setError(
                reason instanceof ApiError
                  ? reason.fault.message
                  : "阈值保存失败，请稍后重试。",
              );
            })
            .finally(() => setBusy(false));
        }}
      >
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        <fieldset disabled={busy} className="settings-fields">
          <label className="field">
            使用量达到
            <span className="inline-input">
              <input
                type="number"
                aria-label="额度预警百分比"
                min="1"
                max="100"
                value={threshold}
                onChange={(event) => setThreshold(Number(event.target.value))}
                required
              />
              % 时提醒
            </span>
          </label>
          <SaveButton>{busy ? "保存中…" : "保存"}</SaveButton>
        </fieldset>
      </form>
    </div>
  );
}
