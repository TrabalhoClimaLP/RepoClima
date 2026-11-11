import { useEffect, useRef } from "react";
import type { ReactNode } from "react";
import { ArrowLeft, X } from "lucide-react";
export function Modal({
  title,
  onClose,
  children,
  full = false,
}: {
  title: string;
  onClose: () => void;
  children: ReactNode;
  full?: boolean;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    dialog.current?.showModal();
    return () => dialog.current?.close();
  }, []);
  return (
    <dialog
      ref={dialog}
      className={`modal ${full ? "full-modal" : ""}`}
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
            r<span>c</span>
          </span>
        </header>
        {children}
      </div>
    </dialog>
  );
}
