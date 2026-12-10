import { CircleHelp, Menu } from "lucide-react";
import type { Page } from "../../shared/types/navigation";
import { pageNames } from "../navigation";

type Props = {
  page: Page;
  openMobileNavigation: () => void;
  openAbout: () => void;
};

export default function TopBar({
  page,
  openMobileNavigation,
  openAbout,
}: Props) {
  return (
    <header className="topbar">
      <div className="breadcrumb">
        <button
          className="mobile-menu icon-button"
          aria-label="打开导航菜单"
          onClick={openMobileNavigation}
        >
          <Menu size={21} />
        </button>
        <strong>{page === "chat" ? "济事通" : pageNames[page]}</strong>
      </div>
      {page !== "services" && (
        <div className="topbar-right">
          <button
            className="icon-button help-button"
            aria-label="关于济事通"
            onClick={openAbout}
          >
            <CircleHelp size={20} />
          </button>
        </div>
      )}
    </header>
  );
}
