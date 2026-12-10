import { useCallback, useEffect, useRef, useState } from "react";

export function useToast() {
  const [notice, setNotice] = useState({ text: "", error: false });
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );

  const show = useCallback((message: string, error = false) => {
    setNotice({ text: message, error });
    if (timer.current) clearTimeout(timer.current);
    timer.current = setTimeout(
      () => setNotice({ text: "", error: false }),
      4000,
    );
  }, []);

  return {
    ...notice,
    show,
    dismiss: () => setNotice({ text: "", error: false }),
  };
}
