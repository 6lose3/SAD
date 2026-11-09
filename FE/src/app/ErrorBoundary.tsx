import { Component, type ReactNode } from "react";

export default class ErrorBoundary extends Component<
  { children: ReactNode },
  { failed: boolean }
> {
  state = { failed: false };
  static getDerivedStateFromError() {
    return { failed: true };
  }
  render() {
    if (this.state.failed)
      return (
        <main style={{ padding: "3rem", maxWidth: "40rem", margin: "auto" }}>
          <h1>页面暂时无法显示</h1>
          <p>发生了页面错误，请刷新后重试。</p>
          <button onClick={() => location.reload()}>刷新页面</button>
        </main>
      );
    return this.props.children;
  }
}
