import React from 'react';
import { Modal as HeroModal } from '@heroui/react';

interface ModalProps {
  isOpen: boolean;
  onClose: () => void;
  title: string;
  subtitle?: string;
  children: React.ReactNode;
  footer?: React.ReactNode;
  maxWidth?: string;
}

/** Shared modal — same props contract as the previous MUI implementation
 *  (consumed by 9 pages), rebuilt on HeroUI's controlled Modal. */
const Modal: React.FC<ModalProps> = ({
  isOpen,
  onClose,
  title,
  subtitle,
  children,
  footer,
  maxWidth = '42rem'
}) => (
  <HeroModal.Backdrop
    isOpen={isOpen}
    onOpenChange={(open: boolean) => {
      if (!open) onClose();
    }}
  >
    <HeroModal.Container placement="center" scroll="inside">
      <HeroModal.Dialog className="w-full" style={{ maxWidth, maxHeight: '85vh' }}>
        <HeroModal.CloseTrigger />
        {title ? (
          <HeroModal.Header>
            <HeroModal.Heading>{title}</HeroModal.Heading>
            {subtitle && <p className="text-sm font-medium text-muted">{subtitle}</p>}
          </HeroModal.Header>
        ) : null}
        <HeroModal.Body className="min-w-0">{children}</HeroModal.Body>
        {footer ? (
          <HeroModal.Footer className="justify-end gap-2 border-t border-separator">
            {footer}
          </HeroModal.Footer>
        ) : null}
      </HeroModal.Dialog>
    </HeroModal.Container>
  </HeroModal.Backdrop>
);

export default Modal;
