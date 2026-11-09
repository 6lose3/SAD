import { useState, type ReactElement } from "react";
import { createPortal } from "react-dom";
import { Check, Code, Copy } from "lucide-react";
import Markdown, { type Components } from "react-markdown";
import { PrismLight as SyntaxHighlighter } from "react-syntax-highlighter";
import bash from "react-syntax-highlighter/dist/esm/languages/prism/bash";
import css from "react-syntax-highlighter/dist/esm/languages/prism/css";
import go from "react-syntax-highlighter/dist/esm/languages/prism/go";
import java from "react-syntax-highlighter/dist/esm/languages/prism/java";
import javascript from "react-syntax-highlighter/dist/esm/languages/prism/javascript";
import json from "react-syntax-highlighter/dist/esm/languages/prism/json";
import markdown from "react-syntax-highlighter/dist/esm/languages/prism/markdown";
import python from "react-syntax-highlighter/dist/esm/languages/prism/python";
import sql from "react-syntax-highlighter/dist/esm/languages/prism/sql";
import { oneLight } from "react-syntax-highlighter/dist/esm/styles/prism";
import tsx from "react-syntax-highlighter/dist/esm/languages/prism/tsx";
import typescript from "react-syntax-highlighter/dist/esm/languages/prism/typescript";
import yaml from "react-syntax-highlighter/dist/esm/languages/prism/yaml";
import rehypeKatex from "rehype-katex";
import remarkBreaks from "remark-breaks";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";
import "katex/dist/katex.min.css";
import { Modal } from "../../shared/ui/Modal";

SyntaxHighlighter.registerLanguage("bash", bash);
SyntaxHighlighter.registerLanguage("css", css);
SyntaxHighlighter.registerLanguage("go", go);
SyntaxHighlighter.registerLanguage("java", java);
SyntaxHighlighter.registerLanguage("javascript", javascript);
SyntaxHighlighter.registerLanguage("js", javascript);
SyntaxHighlighter.registerLanguage("json", json);
SyntaxHighlighter.registerLanguage("markdown", markdown);
SyntaxHighlighter.registerLanguage("md", markdown);
SyntaxHighlighter.registerLanguage("python", python);
SyntaxHighlighter.registerLanguage("py", python);
SyntaxHighlighter.registerLanguage("sql", sql);
SyntaxHighlighter.registerLanguage("tsx", tsx);
SyntaxHighlighter.registerLanguage("typescript", typescript);
SyntaxHighlighter.registerLanguage("ts", typescript);
SyntaxHighlighter.registerLanguage("yaml", yaml);
SyntaxHighlighter.registerLanguage("yml", yaml);

const remarkPlugins = [remarkGfm, remarkBreaks, remarkMath];
const rehypePlugins = [rehypeKatex];
const components: Components = {
  a: ({ children, node: _node, ...props }) => (
    <a {...props} target="_blank" rel="noopener noreferrer">
      {children}
    </a>
  ),
  pre: ({ children }) => {
    const code = children as ReactElement<{
      children: string;
      className?: string;
    }>;
    const language = /language-([\w-]+)/.exec(code.props.className ?? "")?.[1];
    return (
      <MarkdownCodeBlock
        code={String(code.props.children).replace(/\n$/, "")}
        language={language}
      />
    );
  },
  table: ({ children }) => (
    <div className="message-table">
      <table>{children}</table>
    </div>
  ),
  img: ({ alt = "", src, title }) => (
    <MarkdownImage alt={alt} src={src} title={title} />
  ),
};

function MarkdownCodeBlock({
  code,
  language,
}: {
  code: string;
  language?: string;
}) {
  const [copied, setCopied] = useState(false);
  const [copyError, setCopyError] = useState(false);
  const labels: Record<string, string> = {
    bash: "Bash",
    css: "CSS",
    go: "Go",
    java: "Java",
    javascript: "JavaScript",
    js: "JavaScript",
    json: "JSON",
    markdown: "Markdown",
    md: "Markdown",
    python: "Python",
    py: "Python",
    sql: "SQL",
    tsx: "TSX",
    typescript: "TypeScript",
    ts: "TypeScript",
    yaml: "YAML",
    yml: "YAML",
  };

  async function copyCode() {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
      setCopyError(false);
    } catch {
      setCopyError(true);
    }
  }

  return (
    <div className="markdown-code-wrapper">
      <div className="markdown-code-header">
        <span>
          <Code size={15} />
          {language ? (labels[language] ?? language) : "Text"}
        </span>
        <button
          className="icon-button"
          aria-label={copied ? "已复制代码" : "复制代码"}
          onClick={copyCode}
        >
          {copied ? <Check size={15} /> : <Copy size={15} />}
        </button>
      </div>
      {copyError && <small role="status">浏览器未允许剪贴板访问</small>}
      <SyntaxHighlighter
        className="markdown-code-block"
        customStyle={{ background: "transparent", margin: 0, padding: "16px" }}
        language={language ?? "text"}
        style={oneLight}
      >
        {code}
      </SyntaxHighlighter>
    </div>
  );
}

function MarkdownImage({
  alt,
  src,
  title,
}: {
  alt: string;
  src?: string;
  title?: string;
}) {
  const [preview, setPreview] = useState(false);
  return (
    <>
      <button
        className="markdown-image"
        aria-label={`放大图片：${alt || "图片"}`}
        onClick={() => setPreview(true)}
      >
        <img src={src} alt={alt} title={title} />
      </button>
      {preview &&
        createPortal(
          <Modal
            title={alt || "图片预览"}
            wide
            onClose={() => setPreview(false)}
          >
            <img src={src} alt={alt} />
          </Modal>,
          document.body,
        )}
    </>
  );
}

export function MarkdownReply({ content }: { content: string }) {
  return (
    <div className="message-text message-markdown">
      <Markdown
        remarkPlugins={remarkPlugins}
        rehypePlugins={rehypePlugins}
        components={components}
      >
        {content}
      </Markdown>
    </div>
  );
}
