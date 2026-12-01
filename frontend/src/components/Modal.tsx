import { useLayoutEffect, useRef } from "react";
import type { ReactNode } from "react";
import { ArrowLeft, Binoculars, X } from "lucide-react";
export function Modal({
  title,
  onClose,
  children,
  full = false,
  drawer = false,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
  full?: boolean;
  drawer?: boolean;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const element = dialog.current;
    element?.showModal();
    element?.querySelector<HTMLElement>("[data-autofocus]")?.focus();
    return () => element?.close();
  }, []);
  return (
    <dialog
      ref={dialog}
      className={`modal ${full ? "full-modal" : ""} ${drawer ? "drawer-modal" : ""}`}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === dialog.current) onClose();
      }}
    >
      <div className="modal-inner">
        <header className="modal-header">
          <button className="icon-button" onClick={onClose} aria-label="Voltar">
            {full ? <ArrowLeft size={22} /> : <X size={22} />}
          </button>
          <h2>{title}</h2>
          <span className="brand-mark small">
            <Binoculars size={18} strokeWidth={2.2} />
          </span>
        </header>
        {children}
      </div>
    </dialog>
  );
}
