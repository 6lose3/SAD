import { Icon } from "../../shared/ui/Icon";

export function ServiceIcon({
  icon,
  color = "blue",
  small = false,
}: {
  icon: string;
  color?: string;
  small?: boolean;
}) {
  return (
    <span className={`service-icon ${color} ${small ? "small" : ""}`}>
      <Icon name={icon} size={small ? 18 : 24} />
    </span>
  );
}
