import {
  Bell,
  BookOpen,
  CalendarDays,
  Clock3,
  GraduationCap,
  LibraryBig,
  Mail,
  Megaphone,
  MessageSquare,
  Settings2,
  Shapes,
  School,
  Sparkles,
  Zap,
  type LucideIcon,
} from "lucide-react";

const icons: Record<string, LucideIcon> = {
  book: BookOpen,
  calendar: CalendarDays,
  clock: Clock3,
  graduation: GraduationCap,
  library: LibraryBig,
  mail: Mail,
  megaphone: Megaphone,
  school: School,
  sparkles: Sparkles,
  shapes: Shapes,
  bell: Bell,
  settings: Settings2,
  chat: MessageSquare,
  zap: Zap,
};
export function Icon({
  name,
  size = 20,
  ...props
}: {
  name: string;
  size?: number;
  className?: string;
}) {
  const Component = icons[name] || Shapes;
  return <Component size={size} strokeWidth={1.7} {...props} />;
}
